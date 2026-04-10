package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/bwmarrin/discordgo"
)

type App struct {
	session *discordgo.Session
	games   *GameManager
	appID   string
	botID   string
}

func NewApp(session *discordgo.Session, appID string) *App {
	return &App{
		session: session,
		games:   NewGameManager(),
		appID:   appID,
	}
}

func (a *App) onReady(_ *discordgo.Session, event *discordgo.Ready) {
	a.botID = event.User.ID
	log.Printf("Bot connected as %s", event.User.String())
}

func (a *App) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		a.handleSlashCommand(s, i)
	case discordgo.InteractionMessageComponent:
		a.handleComponent(s, i)
	}
}

func (a *App) handleSlashCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	if data.Name != "xo" {
		return
	}

	game, err := a.games.CreateMenu(i.ChannelID, i.Member.User.ID)
	if err != nil {
		a.respondEphemeral(s, i, err.Error())
		return
	}

	if option := data.GetOption("user"); option != nil {
		opponentID := option.StringValue()
		game, err = a.games.CreateInvite(game.ID, i.Member.User.ID, opponentID)
		if err != nil {
			a.games.Delete(game.ID)
			a.respondEphemeral(s, i, err.Error())
			return
		}
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: buildGameResponse(game),
	}); err != nil {
		a.games.Delete(game.ID)
		log.Printf("slash respond failed: %v", err)
		return
	}

	msg, err := s.InteractionResponse(i.Interaction)
	if err != nil {
		log.Printf("fetch interaction response failed: %v", err)
		return
	}
	if _, err := a.games.SetMessageID(game.ID, msg.ID); err != nil {
		log.Printf("store message id failed: %v", err)
	}
}

func (a *App) handleComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.MessageComponentData()
	parts := parseCustomID(data.CustomID)
	if len(parts) < 3 || parts[0] != "xo" {
		return
	}

	action := parts[1]
	gameID := parts[2]
	userID := i.Member.User.ID

	switch action {
	case "friend":
		a.handleFriendChoice(s, i, gameID, userID)
	case "bot":
		a.handleBotChoice(s, i, gameID, userID)
	case "pick":
		a.handleOpponentPick(s, i, gameID, userID)
	case "accept":
		a.handleInviteAccept(s, i, gameID, userID)
	case "decline":
		a.handleInviteDecline(s, i, gameID, userID)
	case "cell":
		a.handleBoardMove(s, i, gameID, userID, parts)
	case "restart":
		a.handleRestart(s, i, gameID, userID)
	case "menu":
		a.handleMenuReturn(s, i, gameID, userID)
	case "cancel":
		a.handleCancel(s, i, gameID, userID)
	default:
		a.respondComponentEphemeral(s, i, "Unknown XO action.")
	}
}

func (a *App) handleFriendChoice(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.OpenOpponentPicker(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleBotChoice(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.StartBotGame(gameID, userID, a.botID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleOpponentPick(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	data := i.MessageComponentData()
	if len(data.Values) == 0 {
		a.respondComponentEphemeral(s, i, "Select one user to invite.")
		return
	}

	game, err := a.games.CreateInvite(gameID, userID, data.Values[0])
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleInviteAccept(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.AcceptInvite(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		if latest, ok := a.games.Get(gameID); ok {
			a.editStoredMessage(latest)
		}
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleInviteDecline(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.DeclineInvite(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleBoardMove(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string, parts []string) {
	if len(parts) < 4 {
		a.respondComponentEphemeral(s, i, "Invalid cell action.")
		return
	}

	cell, err := strconv.Atoi(parts[3])
	if err != nil {
		a.respondComponentEphemeral(s, i, "Invalid cell action.")
		return
	}

	game, ok := a.games.Get(gameID)
	if !ok {
		a.respondComponentEphemeral(s, i, "That XO game no longer exists.")
		return
	}
	if !isPlayer(game, userID) {
		a.respondComponentEphemeral(s, i, "You are not part of this match.")
		return
	}

	game, err = a.games.MakeMove(gameID, userID, cell)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}

	if err := a.deferComponentUpdate(s, i); err != nil {
		log.Printf("defer update failed: %v", err)
		return
	}

	if game.VsBot && game.Status == StatusActive && game.CurrentTurn == game.PlayerYID {
		game, err = a.games.MakeBotMove(game.ID)
		if err != nil {
			log.Printf("bot move failed: %v", err)
		}
	}

	if err := a.editOriginalInteraction(s, i, game); err != nil {
		log.Printf("edit move response failed: %v", err)
		a.editStoredMessage(game)
	}
}

func (a *App) handleRestart(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.Restart(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleMenuReturn(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.ReturnToMenu(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) handleCancel(s *discordgo.Session, i *discordgo.InteractionCreate, gameID, userID string) {
	game, err := a.games.CancelGame(gameID, userID)
	if err != nil {
		a.respondComponentEphemeral(s, i, err.Error())
		return
	}
	a.updateComponentMessage(s, i, game)
}

func (a *App) updateComponentMessage(s *discordgo.Session, i *discordgo.InteractionCreate, game *Game) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: buildGameResponse(game),
	}); err != nil {
		log.Printf("component update failed: %v", err)
		a.respondComponentEphemeral(s, i, "I could not update the XO message.")
		return
	}
}

func (a *App) deferComponentUpdate(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredMessageUpdate,
	})
}

func (a *App) editOriginalInteraction(s *discordgo.Session, i *discordgo.InteractionCreate, game *Game) error {
	_, err := s.InteractionResponseEdit(i.Interaction, buildWebhookEdit(game))
	return err
}

func (a *App) editStoredMessage(game *Game) {
	if game == nil || game.ChannelID == "" || game.MessageID == "" {
		return
	}
	if _, err := a.session.ChannelMessageEditComplex(buildMessageEdit(game)); err != nil {
		log.Printf("stored message edit failed for %s: %v", game.ID, err)
	}
}

func (a *App) respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		log.Printf("ephemeral respond failed: %v", err)
	}
}

func (a *App) respondComponentEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		log.Printf("component ephemeral respond failed: %v", err)
	}
}

func (a *App) runCleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			expired := a.games.ExpireStaleGames()
			for _, game := range expired {
				log.Printf("Expiring game %s with status %s", game.ID, game.Status)
				a.editStoredMessage(game)
			}
		}
	}
}

func registerCommands(session *discordgo.Session, appID, guildID string) ([]*discordgo.ApplicationCommand, error) {
	commands := xoCommands()
	created := make([]*discordgo.ApplicationCommand, 0, len(commands))

	for _, command := range commands {
		registered, err := session.ApplicationCommandCreate(appID, guildID, command)
		if err != nil {
			return created, fmt.Errorf("register %s: %w", command.Name, err)
		}
		created = append(created, registered)
	}

	return created, nil
}

func unregisterCommands(session *discordgo.Session, appID, guildID string, commands []*discordgo.ApplicationCommand) {
	for _, command := range commands {
		if err := session.ApplicationCommandDelete(appID, guildID, command.ID); err != nil {
			log.Printf("delete command %s failed: %v", command.Name, err)
		}
	}
}

func validateEnv(token, appID string) error {
	switch {
	case token == "":
		return errors.New("DISCORD_TOKEN is required")
	case appID == "":
		return errors.New("APP_ID is required")
	default:
		return nil
	}
}
