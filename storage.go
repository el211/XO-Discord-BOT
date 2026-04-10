package main

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type GameManager struct {
	mu         sync.Mutex
	games      map[string]*Game
	userToGame map[string]string
	counter    atomic.Uint64
}

func NewGameManager() *GameManager {
	return &GameManager{
		games:      make(map[string]*Game),
		userToGame: make(map[string]string),
	}
}

func (m *GameManager) nextID() string {
	id := m.counter.Add(1)
	return fmt.Sprintf("xo-%06d", id)
}

func (m *GameManager) CreateMenu(channelID, hostID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, busy := m.userToGame[hostID]; busy {
		return nil, errors.New("you already have an active XO session")
	}

	game := newMenuGame(m.nextID(), channelID, hostID)
	m.games[game.ID] = game
	m.userToGame[hostID] = game.ID
	return cloneGame(game), nil
}

func (m *GameManager) Get(gameID string) (*Game, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, false
	}
	return cloneGame(game), true
}

func (m *GameManager) SetMessageID(gameID, messageID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	game.MessageID = messageID
	game.Touch()
	return cloneGame(game), nil
}

func (m *GameManager) Delete(gameID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return
	}
	m.releaseUsers(game)
	delete(m.games, gameID)
}

func (m *GameManager) ReturnToMenu(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.PlayerXID != actorID {
		return nil, errors.New("only the host can change this menu")
	}
	if game.PlayerYID != "" && !game.VsBot {
		delete(m.userToGame, game.PlayerYID)
	}

	game.PlayerYID = ""
	game.VsBot = false
	game.Status = StatusMenu
	game.ResultText = ""
	game.StatusText = "Choose a mode to start a new XO match."
	game.InviteExpiresAt = time.Time{}
	game.Touch()
	return cloneGame(game), nil
}

func (m *GameManager) OpenOpponentPicker(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.PlayerXID != actorID {
		return nil, errors.New("only the host can pick an opponent")
	}
	if game.Status != StatusMenu && game.Status != StatusSelectOpponent {
		return nil, errors.New("this game cannot select an opponent right now")
	}

	game.Status = StatusSelectOpponent
	game.StatusText = "Pick one user to invite."
	game.Touch()
	return cloneGame(game), nil
}

func (m *GameManager) CreateInvite(gameID, actorID, opponentID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.PlayerXID != actorID {
		return nil, errors.New("only the host can send the invite")
	}
	if opponentID == "" || opponentID == actorID {
		return nil, errors.New("pick a different player")
	}
	if existing, busy := m.userToGame[opponentID]; busy && existing != gameID {
		return nil, errors.New("that user is already in another XO session")
	}
	if game.PlayerYID != "" && !game.VsBot && game.PlayerYID != opponentID {
		delete(m.userToGame, game.PlayerYID)
	}

	game.PlayerYID = opponentID
	game.VsBot = false
	game.Status = StatusWaitingInvite
	game.InviteExpiresAt = time.Now().Add(inviteTimeout)
	game.ResultText = ""
	game.StatusText = fmt.Sprintf("%s invited %s to an XO match.", mentionUser(game.PlayerXID), mentionUser(opponentID))
	game.Touch()
	m.userToGame[opponentID] = gameID
	return cloneGame(game), nil
}

func (m *GameManager) StartBotGame(gameID, actorID, botID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.PlayerXID != actorID {
		return nil, errors.New("only the host can start bot mode")
	}

	game.PlayerYID = botID
	game.VsBot = true
	game.ResetBoard()
	return cloneGame(game), nil
}

func (m *GameManager) AcceptInvite(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.Status != StatusWaitingInvite {
		return nil, errors.New("this invite is no longer pending")
	}
	if game.PlayerYID != actorID {
		return nil, errors.New("only the invited player can accept")
	}
	if time.Now().After(game.InviteExpiresAt) {
		game.markCancelled("The invitation expired before it was accepted.")
		m.releaseUsers(game)
		return cloneGame(game), errors.New("this invite has expired")
	}

	game.ResetBoard()
	return cloneGame(game), nil
}

func (m *GameManager) DeclineInvite(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if game.Status != StatusWaitingInvite {
		return nil, errors.New("this invite is no longer pending")
	}
	if actorID != game.PlayerYID {
		return nil, errors.New("only the invited player can decline")
	}

	reason := fmt.Sprintf("%s declined the XO invitation.", mentionUser(game.PlayerYID))
	game.markCancelled(reason)
	m.releaseUsers(game)
	return cloneGame(game), nil
}

func (m *GameManager) CancelGame(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if actorID != game.PlayerXID && actorID != game.PlayerYID {
		return nil, errors.New("only players in this match can cancel it")
	}

	game.markCancelled(fmt.Sprintf("The match was closed by %s.", mentionUser(actorID)))
	m.releaseUsers(game)
	return cloneGame(game), nil
}

func (m *GameManager) MakeMove(gameID, actorID string, cell int) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if !isPlayer(game, actorID) {
		return nil, errors.New("you are not part of this match")
	}
	if err := game.applyMove(actorID, cell); err != nil {
		return nil, err
	}
	if game.Status == StatusFinished {
		m.releaseUsers(game)
	}
	return cloneGame(game), nil
}

func (m *GameManager) MakeBotMove(gameID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if !game.VsBot || game.Status != StatusActive || game.CurrentTurn != game.PlayerYID {
		return cloneGame(game), nil
	}

	move := chooseBotMove(game)
	if move < 0 {
		return nil, errors.New("bot found no available move")
	}
	if err := game.applyMove(game.PlayerYID, move); err != nil {
		return nil, err
	}
	if game.Status == StatusFinished {
		m.releaseUsers(game)
	}
	return cloneGame(game), nil
}

func (m *GameManager) Restart(gameID, actorID string) (*Game, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	game, ok := m.games[gameID]
	if !ok {
		return nil, errors.New("game not found")
	}
	if actorID != game.PlayerXID && actorID != game.PlayerYID {
		return nil, errors.New("only the original players can restart")
	}
	if game.Status != StatusFinished {
		return nil, errors.New("the match is not finished")
	}

	if !game.VsBot {
		if existing, busy := m.userToGame[game.PlayerXID]; busy && existing != gameID {
			return nil, errors.New("player X is already in another active XO session")
		}
		if existing, busy := m.userToGame[game.PlayerYID]; busy && existing != gameID {
			return nil, errors.New("player Y is already in another active XO session")
		}
		m.userToGame[game.PlayerXID] = gameID
		m.userToGame[game.PlayerYID] = gameID
	} else {
		m.userToGame[game.PlayerXID] = gameID
	}

	game.ResetBoard()
	return cloneGame(game), nil
}

func (m *GameManager) ExpireStaleGames() []*Game {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	expired := make([]*Game, 0)

	for _, game := range m.games {
		switch game.Status {
		case StatusWaitingInvite:
			if now.After(game.InviteExpiresAt) {
				game.markCancelled("The invitation expired.")
				m.releaseUsers(game)
				expired = append(expired, cloneGame(game))
			}
		case StatusMenu, StatusSelectOpponent, StatusActive:
			if now.Sub(game.LastActivityAt) >= idleTimeout {
				game.markCancelled("The match closed because of inactivity.")
				m.releaseUsers(game)
				expired = append(expired, cloneGame(game))
			}
		}
	}

	return expired
}

func (m *GameManager) releaseUsers(game *Game) {
	delete(m.userToGame, game.PlayerXID)
	if game.PlayerYID != "" && !game.VsBot {
		delete(m.userToGame, game.PlayerYID)
	}
}

func cloneGame(game *Game) *Game {
	if game == nil {
		return nil
	}
	copy := *game
	return &copy
}
