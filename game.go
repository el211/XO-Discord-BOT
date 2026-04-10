package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	symbolX = "X"
	symbolY = "Y"

	inviteTimeout   = 3 * time.Minute
	idleTimeout     = 10 * time.Minute
	cleanupInterval = 30 * time.Second
)

type GameStatus string

const (
	StatusMenu           GameStatus = "menu"
	StatusSelectOpponent            = "select_opponent"
	StatusWaitingInvite             = "waiting_invite"
	StatusActive                    = "active"
	StatusFinished                  = "finished"
	StatusCancelled                 = "cancelled"
)

type Game struct {
	ID              string
	ChannelID       string
	MessageID       string
	PlayerXID       string
	PlayerYID       string
	CurrentTurn     string
	Board           [9]string
	Status          GameStatus
	VsBot           bool
	InviteExpiresAt time.Time
	LastActivityAt  time.Time
	ResultText      string
	StatusText      string
	CreatedAt       time.Time
}

func newMenuGame(gameID, channelID, hostID string) *Game {
	now := time.Now()
	return &Game{
		ID:             gameID,
		ChannelID:      channelID,
		PlayerXID:      hostID,
		Status:         StatusMenu,
		StatusText:     "Choose a mode to start a new XO match.",
		CreatedAt:      now,
		LastActivityAt: now,
	}
}

func (g *Game) Touch() {
	g.LastActivityAt = time.Now()
}

func (g *Game) ResetBoard() {
	g.Board = [9]string{}
	g.CurrentTurn = g.PlayerXID
	g.Status = StatusActive
	g.ResultText = ""
	g.StatusText = fmt.Sprintf("It is %s's turn.", mentionUser(g.PlayerXID))
	g.InviteExpiresAt = time.Time{}
	g.Touch()
}

func (g *Game) markCancelled(reason string) {
	g.Status = StatusCancelled
	g.ResultText = reason
	g.StatusText = reason
	g.InviteExpiresAt = time.Time{}
	g.Touch()
}

func (g *Game) activePlayerIDs() []string {
	ids := []string{g.PlayerXID}
	if g.PlayerYID != "" && !g.VsBot {
		ids = append(ids, g.PlayerYID)
	}
	return ids
}

func (g *Game) symbolFor(userID string) string {
	switch userID {
	case g.PlayerXID:
		return symbolX
	case g.PlayerYID:
		return symbolY
	default:
		return ""
	}
}

func (g *Game) playerForSymbol(symbol string) string {
	switch symbol {
	case symbolX:
		return g.PlayerXID
	case symbolY:
		return g.PlayerYID
	default:
		return ""
	}
}

func (g *Game) nextTurn() {
	if g.CurrentTurn == g.PlayerXID {
		g.CurrentTurn = g.PlayerYID
		g.StatusText = fmt.Sprintf("It is %s's turn.", g.playerDisplay(g.PlayerYID))
	} else {
		g.CurrentTurn = g.PlayerXID
		g.StatusText = fmt.Sprintf("It is %s's turn.", mentionUser(g.PlayerXID))
	}
}

func (g *Game) playerDisplay(userID string) string {
	if g.VsBot && userID == g.PlayerYID {
		return "the bot"
	}
	return mentionUser(userID)
}

func (g *Game) winnerSymbol() string {
	combos := [][3]int{
		{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
		{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
		{0, 4, 8}, {2, 4, 6},
	}

	for _, combo := range combos {
		a, b, c := combo[0], combo[1], combo[2]
		if g.Board[a] != "" && g.Board[a] == g.Board[b] && g.Board[b] == g.Board[c] {
			return g.Board[a]
		}
	}

	return ""
}

func (g *Game) isDraw() bool {
	for _, cell := range g.Board {
		if cell == "" {
			return false
		}
	}
	return g.winnerSymbol() == ""
}

func (g *Game) applyMove(userID string, cell int) error {
	if g.Status != StatusActive {
		return fmt.Errorf("the game is not active")
	}
	if cell < 0 || cell >= len(g.Board) {
		return fmt.Errorf("invalid cell")
	}
	if g.CurrentTurn != userID {
		return fmt.Errorf("it is not your turn")
	}
	if g.Board[cell] != "" {
		return fmt.Errorf("that cell is already used")
	}

	g.Board[cell] = g.symbolFor(userID)
	g.Touch()

	if winner := g.winnerSymbol(); winner != "" {
		g.Status = StatusFinished
		g.ResultText = fmt.Sprintf("%s wins!", winner)
		g.StatusText = fmt.Sprintf("%s wins the match.", g.playerDisplay(g.playerForSymbol(winner)))
		return nil
	}

	if g.isDraw() {
		g.Status = StatusFinished
		g.ResultText = "Draw!"
		g.StatusText = "The board is full. Nobody wins."
		return nil
	}

	g.nextTurn()
	return nil
}

func mentionUser(userID string) string {
	if userID == "" {
		return "Unknown"
	}
	return "<@" + userID + ">"
}

func parseCustomID(customID string) []string {
	return strings.Split(customID, ":")
}

func isPlayer(game *Game, userID string) bool {
	return slices.Contains(game.activePlayerIDs(), userID)
}
