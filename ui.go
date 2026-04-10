package main

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
)

func buildGameResponse(game *Game) *discordgo.InteractionResponseData {
	return &discordgo.InteractionResponseData{
		Embeds:     []*discordgo.MessageEmbed{buildEmbed(game)},
		Components: buildComponents(game),
	}
}

func buildWebhookEdit(game *Game) *discordgo.WebhookEdit {
	embeds := []*discordgo.MessageEmbed{buildEmbed(game)}
	components := buildComponents(game)
	return &discordgo.WebhookEdit{
		Embeds:     &embeds,
		Components: &components,
	}
}

func buildMessageEdit(game *Game) *discordgo.MessageEdit {
	embeds := []*discordgo.MessageEmbed{buildEmbed(game)}
	components := buildComponents(game)
	return &discordgo.MessageEdit{
		ID:         game.MessageID,
		Channel:    game.ChannelID,
		Embeds:     &embeds,
		Components: &components,
	}
}

func buildEmbed(game *Game) *discordgo.MessageEmbed {
	color := 0x5865F2
	title := "XO Game"
	description := "Start a polished XO match right here in Discord."

	switch game.Status {
	case StatusMenu:
		description = "Choose a mode below to begin.\n\n`Play with a friend` opens an opponent picker.\n`Play vs Bot` starts instantly."
	case StatusSelectOpponent:
		description = "Pick one player from the selector below to send an invite."
	case StatusWaitingInvite:
		description = fmt.Sprintf("%s\n\nWaiting for %s to respond.", game.StatusText, mentionUser(game.PlayerYID))
		color = 0xFAA61A
	case StatusActive:
		description = game.StatusText
		color = 0x57F287
	case StatusFinished:
		description = game.StatusText
		color = 0xEB459E
	case StatusCancelled:
		description = game.StatusText
		color = 0xED4245
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: description,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Player X", Value: mentionUser(game.PlayerXID), Inline: true},
			{Name: "Player Y", Value: playerYDisplay(game), Inline: true},
			{Name: "Status", Value: statusLabel(game), Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: footerText(game),
		},
		Timestamp: time.Now().Format(time.RFC3339),
	}

	if game.Status == StatusActive || game.Status == StatusFinished {
		embed.Fields = append(embed.Fields,
			&discordgo.MessageEmbedField{Name: "Turn", Value: turnLabel(game), Inline: true},
			&discordgo.MessageEmbedField{Name: "Board", Value: boardLegend(), Inline: true},
			&discordgo.MessageEmbedField{Name: "Result", Value: finalLabel(game), Inline: true},
		)
	}

	if game.Status == StatusWaitingInvite {
		embed.Fields = append(embed.Fields,
			&discordgo.MessageEmbedField{Name: "Expires", Value: discordRelativeTime(game.InviteExpiresAt), Inline: true},
		)
	}

	return embed
}

func buildComponents(game *Game) []discordgo.MessageComponent {
	switch game.Status {
	case StatusMenu:
		return []discordgo.MessageComponent{
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Play with a friend", Style: discordgo.PrimaryButton, CustomID: customID("friend", game.ID)},
				discordgo.Button{Label: "Play vs Bot", Style: discordgo.SuccessButton, CustomID: customID("bot", game.ID)},
				discordgo.Button{Label: "Cancel", Style: discordgo.DangerButton, CustomID: customID("cancel", game.ID)},
			}},
		}
	case StatusSelectOpponent:
		min := 1
		return []discordgo.MessageComponent{
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.UserSelectMenu,
					CustomID:    customID("pick", game.ID),
					Placeholder: "Choose your opponent",
					MinValues:   &min,
					MaxValues:   1,
				},
			}},
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Back", Style: discordgo.SecondaryButton, CustomID: customID("menu", game.ID)},
				discordgo.Button{Label: "Cancel", Style: discordgo.DangerButton, CustomID: customID("cancel", game.ID)},
			}},
		}
	case StatusWaitingInvite:
		return []discordgo.MessageComponent{
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Accept", Style: discordgo.SuccessButton, CustomID: customID("accept", game.ID)},
				discordgo.Button{Label: "Decline", Style: discordgo.DangerButton, CustomID: customID("decline", game.ID)},
				discordgo.Button{Label: "Cancel", Style: discordgo.SecondaryButton, CustomID: customID("cancel", game.ID)},
			}},
		}
	case StatusActive, StatusFinished, StatusCancelled:
		return append(boardRows(game), controlRow(game))
	default:
		return []discordgo.MessageComponent{}
	}
}

func boardRows(game *Game) []discordgo.MessageComponent {
	rows := make([]discordgo.MessageComponent, 0, 4)
	disabledBoard := game.Status != StatusActive

	for row := 0; row < 3; row++ {
		components := make([]discordgo.MessageComponent, 0, 3)
		for col := 0; col < 3; col++ {
			index := row*3 + col
			label, style, disabled := boardButton(game, index, disabledBoard)
			components = append(components, discordgo.Button{
				Label:    label,
				Style:    style,
				Disabled: disabled,
				CustomID: customID("cell", game.ID, fmt.Sprintf("%d", index)),
			})
		}
		rows = append(rows, discordgo.ActionsRow{Components: components})
	}

	return rows
}

func controlRow(game *Game) discordgo.MessageComponent {
	switch game.Status {
	case StatusActive:
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Cancel", Style: discordgo.DangerButton, CustomID: customID("cancel", game.ID)},
		}}
	case StatusFinished:
		label := "Restart"
		if !game.VsBot {
			label = "Rematch"
		}
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: label, Style: discordgo.SuccessButton, CustomID: customID("restart", game.ID)},
			discordgo.Button{Label: "Close", Style: discordgo.SecondaryButton, CustomID: customID("cancel", game.ID)},
		}}
	default:
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Close", Style: discordgo.SecondaryButton, CustomID: customID("cancel", game.ID), Disabled: true},
		}}
	}
}

func boardButton(game *Game, index int, boardDisabled bool) (label string, style discordgo.ButtonStyle, disabled bool) {
	switch game.Board[index] {
	case symbolX:
		return "X", discordgo.DangerButton, true
	case symbolY:
		return "Y", discordgo.SuccessButton, true
	default:
		return "·", discordgo.SecondaryButton, boardDisabled
	}
}

func playerYDisplay(game *Game) string {
	if game.PlayerYID == "" {
		return "Waiting..."
	}
	if game.VsBot {
		return "Bot"
	}
	return mentionUser(game.PlayerYID)
}

func statusLabel(game *Game) string {
	switch game.Status {
	case StatusMenu:
		return "Home menu"
	case StatusSelectOpponent:
		return "Selecting opponent"
	case StatusWaitingInvite:
		return "Waiting for opponent"
	case StatusActive:
		return "In progress"
	case StatusFinished:
		return "Finished"
	case StatusCancelled:
		return "Cancelled"
	default:
		return "Unknown"
	}
}

func turnLabel(game *Game) string {
	if game.Status == StatusFinished {
		return "Game over"
	}
	return game.playerDisplay(game.CurrentTurn)
}

func finalLabel(game *Game) string {
	if game.ResultText == "" {
		return "Playing"
	}
	return game.ResultText
}

func boardLegend() string {
	return "`X` = player one\n`Y` = player two"
}

func footerText(game *Game) string {
	parts := []string{"Game ID: " + game.ID}
	switch game.Status {
	case StatusWaitingInvite:
		parts = append(parts, "Invite timeout "+game.InviteExpiresAt.Format("15:04:05"))
	case StatusActive, StatusMenu, StatusSelectOpponent:
		parts = append(parts, "Idle timeout "+idleTimeout.String())
	}
	return joinParts(parts)
}

func joinParts(parts []string) string {
	result := ""
	for i, part := range parts {
		if i > 0 {
			result += " • "
		}
		result += part
	}
	return result
}

func discordRelativeTime(t time.Time) string {
	if t.IsZero() {
		return "n/a"
	}
	return fmt.Sprintf("<t:%d:R>", t.Unix())
}

func customID(action, gameID string, extras ...string) string {
	id := "xo:" + action + ":" + gameID
	for _, extra := range extras {
		id += ":" + extra
	}
	return id
}
