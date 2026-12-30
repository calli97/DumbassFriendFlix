// Package room holds the rooms: members, chat, seats and the way from
// configuring to playing to results. There can be any number of them at once,
// each with its own host (whoever created it) and its own match.
//
// The messages are mirrored in client/src/types/game.types.ts.
package room

import (
	"encoding/json"
	"time"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
)

// Phase of a room.
type Phase string

const (
	PhaseConfiguring Phase = "configuring"
	PhasePlaying     Phase = "playing"
	PhaseResults     Phase = "results"
	// PhaseUnavailable: its game left the catalog, or changed too much to go on
	// with the match that was being played.
	PhaseUnavailable Phase = "unavailable"
)

// User is who is behind a connection. The platform vouches for it.
type User struct {
	ID    string
	Name  string
	Admin bool // platform admin: can close any room
}

// Member is a user in the room.
type Member struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

// GameInfo is what the front needs from the manifest.
type GameInfo struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	Description string           `json:"description,omitempty"`
	Players     game.PlayerRange `json:"players"`
	Colors      []string         `json:"colors,omitempty"`
	OptionDefs  []game.OptionDef `json:"optionDefs,omitempty"`
	// ClientPath is the game page for the iframe, relative to the games API.
	ClientPath string `json:"clientPath"`
}

// InfoOf builds the GameInfo of a package.
func InfoOf(p *game.Package) GameInfo {
	m := p.Manifest
	return GameInfo{ID: m.ID, Name: m.Name, Version: m.Version, Description: m.Description,
		Players: m.Players, Colors: m.Colors, OptionDefs: m.Options, ClientPath: p.ClientPath()}
}

// Seat is a player and the user sitting there ("" if they were removed).
type Seat struct {
	game.Player
	UserID string `json:"userId"`
}

// State is everything about the room but the match itself.
type State struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Phase     Phase             `json:"phase"`
	HostID    string            `json:"hostId"`
	HostName  string            `json:"hostName"`
	Members   []Member          `json:"members"`
	Game      *GameInfo         `json:"game,omitempty"`
	Seats     []Seat            `json:"seats"`
	Options   game.OptionValues `json:"options"`
	CanRemove bool              `json:"canRemove"`
	// SaveID is the saved game this match comes from or was last saved to.
	SaveID *int64 `json:"saveId,omitempty"`
	// Loaded is the name of the saved game waiting to go on. Its seats can only
	// change hands (one without userId is free) and its options are fixed.
	Loaded string `json:"loaded,omitempty"`
}

// Summary is a row in the list of rooms.
type Summary struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Phase      Phase     `json:"phase"`
	HostID     string    `json:"hostId"`
	HostName   string    `json:"hostName"`
	GameName   string    `json:"gameName"`
	Players    []string  `json:"players"`
	MaxPlayers int       `json:"maxPlayers"`
	Online     int       `json:"online"`
	Seated     bool      `json:"seated"`   // the one asking has a seat
	YourTurn   bool      `json:"yourTurn"` // and has to move
	UpdatedAt  time.Time `json:"updatedAt"`
}

// SaveInfo is a row in the list of saved games.
type SaveInfo struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	GameID    string    `json:"gameId"`
	GameName  string    `json:"gameName"`
	Players   []string  `json:"players"`
	SavedBy   string    `json:"savedBy"`
	Moves     int       `json:"moves"`
	UpdatedAt time.Time `json:"updatedAt"`
	Available bool      `json:"available"` // the current version of its game can go on with it
	Mine      bool      `json:"mine"`      // the one asking can continue, overwrite and delete it
}

type clientMsg struct {
	T        string            `json:"t"`
	Text     string            `json:"text"`
	Seat     *int              `json:"seat"`
	Color    string            `json:"color"`
	Game     string            `json:"game"`
	Options  game.OptionValues `json:"options"`
	UserID   string            `json:"userId"`
	PlayerID string            `json:"playerId"`
	MoveID   string            `json:"moveId"`
	Move     json.RawMessage   `json:"move"`
	Name     string            `json:"name"`
	SaveID   *int64            `json:"saveId"`
}

type welcomeMsg struct {
	T   string `json:"t"` // welcome
	You Member `json:"you"`
}

type roomMsg struct {
	T    string `json:"t"` // room
	Room State  `json:"room"`
}

type chatMsg struct {
	T    string `json:"t"` // chat
	From string `json:"from"`
	Text string `json:"text"`
	At   string `json:"at"`
}

type matchStateMsg struct {
	T string `json:"t"` // match.state
	// Match tells one match of the room from the next.
	Match  int64           `json:"match"`
	Me     *string         `json:"me"`
	View   json.RawMessage `json:"view"`
	Status game.Status     `json:"status"`
	Seq    int             `json:"seq"`
}

type moveResultMsg struct {
	T      string          `json:"t"` // match.moveResult
	MoveID string          `json:"moveId"`
	OK     bool            `json:"ok"`
	Error  *game.MoveError `json:"error,omitempty"`
}

type savedMsg struct {
	T    string `json:"t"` // match.saved
	Name string `json:"name"`
	By   string `json:"by"`
}

type errorMsg struct {
	T       string `json:"t"` // error
	Code    string `json:"code"`
	Message string `json:"message"`
}

type plainMsg struct {
	T string `json:"t"` // pong | closed
}
