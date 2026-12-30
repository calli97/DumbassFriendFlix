package room

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
)

// Saved games: copies of a match that someone made on purpose. Everyone sees
// them; whoever played or saved one can continue, overwrite and delete it.
// Continuing one starts a new match and leaves the copy as it was.

var (
	ErrNoSave      = errors.New("That saved game no longer exists")
	ErrNotYourSave = errors.New("Only those who played that saved game can use it")
	ErrOldSave     = errors.New("The rules of that game changed since it was saved, so it can't go on")
	ErrBadSaveName = fmt.Errorf("The name of the saved game must have 1 to %d characters", MaxNameLen)
)

// The Hub methods in this file take no locks, so a Room can call them.

// saved is the part of a save that says who plays.
func saved(s *db.Save) (players []game.Player, userIDs map[string]string) {
	_ = json.Unmarshal([]byte(s.Players), &players)
	_ = json.Unmarshal([]byte(s.UserIDs), &userIDs)
	return
}

func canUse(s *db.Save, u User) bool {
	if u.Admin || s.SavedByID == u.ID {
		return true
	}
	players, userIDs := saved(s)
	for _, p := range players {
		if !p.Left && userIDs[p.ID] == u.ID {
			return true
		}
	}
	return false
}

// Saves returns every saved game, the latest first.
func (h *Hub) Saves(ctx context.Context, u User) ([]SaveInfo, error) {
	var rows []db.Save
	err := h.DB.WithContext(ctx).Omit("state", "status", "rng_state", "seed").Order("updated_at DESC, id DESC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]SaveInfo, 0, len(rows))
	for _, s := range rows {
		info := SaveInfo{ID: s.ID, Name: s.Name, GameID: s.GameID, GameName: s.GameID, Players: []string{},
			SavedBy: s.SavedByName, Moves: s.Seq, UpdatedAt: s.UpdatedAt, Mine: canUse(&s, u)}
		if pkg := h.Catalog.Get(s.GameID); pkg != nil {
			info.GameName, info.Available = pkg.Manifest.Name, catalog.CanContinue(s.GameVersion, pkg.Manifest.Version)
		}
		players, _ := saved(&s)
		for _, p := range players {
			if !p.Left {
				info.Players = append(info.Players, p.Name)
			}
		}
		out = append(out, info)
	}
	return out, nil
}

func (h *Hub) getSave(ctx context.Context, u User, id int64) (*db.Save, error) {
	var s db.Save
	err := h.DB.WithContext(ctx).First(&s, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoSave
	}
	if err == nil && !canUse(&s, u) {
		err = ErrNotYourSave
	}
	return &s, err
}

// findSave returns a save and its game, if the game can go on with it.
func (h *Hub) findSave(ctx context.Context, id int64) (*db.Save, *game.Package, error) {
	return h.usableSave(ctx, User{Admin: true}, id)
}

func (h *Hub) usableSave(ctx context.Context, u User, id int64) (*db.Save, *game.Package, error) {
	s, err := h.getSave(ctx, u, id)
	if err != nil {
		return nil, nil, err
	}
	pkg := h.Catalog.Get(s.GameID)
	if pkg == nil {
		return nil, nil, ErrBadGame
	}
	if !catalog.CanContinue(s.GameVersion, pkg.Manifest.Version) {
		return nil, nil, ErrOldSave
	}
	return s, pkg, nil
}

// DeleteSave deletes a saved game. A room that already loaded it can go on.
func (h *Hub) DeleteSave(ctx context.Context, u User, id int64) error {
	if _, err := h.getSave(ctx, u, id); err != nil {
		return err
	}
	return h.DB.WithContext(ctx).Delete(&db.Save{}, "id = ?", id).Error
}

// -- in a room -------------------------------------------------------------

// sendSaveErr shows the errors meant for people and logs the rest.
func (r *Room) sendSaveErr(c *Client, err error) {
	for _, known := range []error{ErrNoSave, ErrNotYourSave, ErrOldSave, ErrBadGame, ErrBadSaveName} {
		if errors.Is(err, known) {
			r.sendErr(c, "bad_save", err.Error())
			return
		}
	}
	r.log().Error("saved game", "err", err)
	r.sendErr(c, "save_failed", "The saved game could not be read or written")
}

// saveMatch copies the match to a new save, or over saveID.
func (r *Room) saveMatch(ctx context.Context, c *Client, name string, saveID *int64) {
	if r.phase != PhasePlaying {
		r.sendErr(c, "no_match", "There is no match being played")
		return
	}
	if _, plays := r.players[c.User.ID]; !plays && c.User.ID != r.hostID {
		r.sendErr(c, "spectator", "Only the players and the host can save the game")
		return
	}
	now := r.hub.now()
	s := &db.Save{CreatedAt: now}
	if saveID != nil {
		var err error
		if s, err = r.hub.getSave(ctx, c.User, *saveID); err != nil {
			r.sendSaveErr(c, err)
			return
		}
		if s.GameID != r.gameID {
			r.sendErr(c, "bad_save", "That saved game is of another game")
			return
		}
		if name == "" {
			name = s.Name
		}
	}
	name, ok := cleanName(name)
	if !ok {
		r.sendSaveErr(c, ErrBadSaveName)
		return
	}
	s.Name, s.SavedByID, s.SavedByName, s.Snapshot, s.UpdatedAt = name, c.User.ID, c.User.Name, r.match.Snapshot(), now
	if err := r.hub.DB.WithContext(context.WithoutCancel(ctx)).Save(s).Error; err != nil {
		r.sendSaveErr(c, err)
		return
	}
	r.saveID = &s.ID
	r.changed(ctx)
	r.broadcast(savedMsg{T: "match.saved", Name: name, By: c.User.Name})
}

func (r *Room) loadSave(ctx context.Context, c *Client, id *int64) {
	if r.phase == PhasePlaying {
		r.sendErr(c, "wrong_phase", "End the current match first")
		return
	}
	if id == nil {
		r.sendSaveErr(c, ErrNoSave)
		return
	}
	save, pkg, err := r.hub.usableSave(ctx, c.User, *id)
	if err != nil {
		r.sendSaveErr(c, err)
		return
	}
	if r.phase == PhaseUnavailable && !r.dropMatch(ctx, c) {
		return
	}
	r.toConfiguring()
	r.setLoaded(save, pkg)
	r.dropAway()
	r.changed(ctx)
}

// setLoaded puts a saved game on the table, each seat kept for who played it.
func (r *Room) setLoaded(save *db.Save, pkg *game.Package) {
	r.gameID, r.pkg, r.phase = save.GameID, pkg, PhaseConfiguring
	r.loaded, r.saveID = save, &save.ID
	r.options = game.OptionValues{}
	_ = json.Unmarshal([]byte(save.Options), &r.options)
	r.seats = map[int]Seat{}
	players, userIDs := saved(save)
	for _, p := range players {
		s := Seat{Player: p}
		if !p.Left {
			s.UserID = userIDs[p.ID]
		}
		r.seats[p.Seat] = s
	}
}

// vacate frees a seat of the loaded game, back with the name it was saved with.
func (r *Room) vacate(n int) {
	players, _ := saved(r.loaded)
	for _, p := range players {
		if p.Seat == n {
			r.seats[n] = Seat{Player: p}
		}
	}
}

func (r *Room) occupy(n int, userID, name string) {
	s := r.seats[n]
	s.UserID, s.Name = userID, name
	r.seats[n] = s
}

func (r *Room) takeSavedSeat(ctx context.Context, c *Client, seat *int) {
	if seat == nil {
		r.sendErr(c, "bad_seat", "That seat doesn't exist")
		return
	}
	s, ok := r.seats[*seat]
	if !ok || s.Left {
		r.sendErr(c, "bad_seat", "Nobody plays from that seat in this saved game")
		return
	}
	if s.UserID == c.User.ID {
		return
	}
	if s.UserID != "" {
		r.sendErr(c, "seat_taken", "That seat is already taken")
		return
	}
	if old := r.seatOf(c.User.ID); old >= 0 {
		r.vacate(old)
	}
	r.occupy(*seat, c.User.ID, c.User.Name)
	r.changed(ctx)
}

// resume starts a match from the loaded game.
func (r *Room) resume(ctx context.Context, c *Client) {
	players := make([]game.Player, 0, len(r.seats))
	byUser, userIDs := map[string]string{}, map[string]string{}
	for _, s := range r.sortedSeats() {
		if !s.Left {
			if s.UserID == "" {
				r.sendErr(c, "bad_players", "Someone has to take the seat of "+s.Name)
				return
			}
			byUser[s.UserID], userIDs[s.ID] = s.ID, s.UserID
		}
		players = append(players, s.Player)
	}
	m, err := r.hub.Engine.Resume(ctx, r.pkg, r.loaded.Snapshot, players, userIDs)
	if err != nil {
		r.log().Error("resume match", "game", r.gameID, "save", r.loaded.ID, "err", err)
		r.sendErr(c, "start_failed", "The game failed to start")
		return
	}
	id := m.ID()
	r.players, r.match, r.matchID, r.loaded, r.phase = byUser, m, &id, nil, PhasePlaying
	r.afterMatchChange(ctx)
}
