package room

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
)

const (
	MaxNameLen      = 60
	MaxRoomsPerHost = 5
	// IdleRoom is how long an empty room without a match in progress is kept.
	IdleRoom = 24 * time.Hour
)

var (
	ErrNotFound  = errors.New("That room no longer exists")
	ErrForbidden = errors.New("Only the host of the room can close it")
	ErrBadGame   = errors.New("That game is not available")
	ErrBadName   = fmt.Errorf("The name of the room must have 1 to %d characters", MaxNameLen)
	ErrTooMany   = fmt.Errorf("You already have %d open rooms: close one first", MaxRoomsPerHost)
)

// Hub holds every open room. Lock order: Hub.mu, then Room.mu.
type Hub struct {
	DB      *gorm.DB
	Engine  *gameengine.Engine
	Catalog *catalog.Catalog
	Logger  *slog.Logger
	Now     func() time.Time // nil = time.Now

	mu    sync.Mutex
	rooms map[string]*Room
}

func (h *Hub) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Hub) newRoom(id string) *Room {
	return &Room{id: id, hub: h, seats: map[int]Seat{}, clients: map[*Client]struct{}{}, members: map[string]*memberState{}}
}

// Restore loads the rooms that were open when the service stopped.
func (h *Hub) Restore(ctx context.Context) error {
	var rows []db.Room
	if err := h.DB.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.rooms = map[string]*Room{}
	for _, row := range rows {
		h.rooms[row.ID] = h.restore(ctx, row)
	}
	return nil
}

func (h *Hub) restore(ctx context.Context, row db.Room) *Room {
	r := h.newRoom(row.ID)
	r.name, r.hostID, r.hostName, r.gameID, r.matchID = row.Name, row.HostID, row.HostName, row.GameID, row.MatchID
	r.createdAt, r.updatedAt, r.hostSince = row.CreatedAt, row.UpdatedAt, h.now()
	var s setup
	if err := json.Unmarshal([]byte(row.Setup), &s); err != nil {
		r.log().Error("damaged room setup", "err", err)
	}
	for _, x := range s.Seats {
		r.seats[x.Seat] = x
	}
	r.options, r.saveID, r.phase = s.Options, s.SaveID, PhaseUnavailable
	r.pkg = h.Catalog.Get(r.gameID)
	if r.pkg == nil {
		return r
	}
	if r.matchID == nil && r.saveID != nil {
		id, seated := *r.saveID, r.seats
		r.toConfiguring()
		save, pkg, err := h.findSave(ctx, id)
		if err != nil {
			r.log().Warn("saved game can't go on", "save", id, "err", err)
			r.seats, r.options = map[int]Seat{}, r.pkg.Manifest.DefaultOptions()
			return r
		}
		r.setLoaded(save, pkg)
		for n, s := range r.seats {
			if old, ok := seated[n]; ok && old.ID == s.ID && !s.Left {
				r.vacate(n)
				if old.UserID != "" {
					r.occupy(n, old.UserID, old.Name)
				}
			}
		}
		return r
	}
	if r.matchID == nil {
		// The options may have changed with the game: keep those still valid.
		r.options = r.pkg.Manifest.DefaultOptions()
		for k, v := range s.Options {
			if m, err := r.pkg.Manifest.MergeOptions(r.options, map[string]any{k: v}); err == nil {
				r.options = m
			}
		}
		for n := range r.seats {
			if n >= r.pkg.Manifest.Players.Max {
				delete(r.seats, n)
			}
		}
		r.phase = PhaseConfiguring
		return r
	}
	m, userIDs, err := h.loadMatch(ctx, r)
	if err != nil {
		r.log().Warn("match can't go on", "match", *r.matchID, "err", err)
		r.pkg = nil
		return r
	}
	// The match knows better who plays: the room is saved right after it.
	r.match, r.players, r.phase = m, map[string]string{}, PhasePlaying
	r.seats = map[int]Seat{}
	for _, p := range m.Players() {
		seat := Seat{Player: p}
		if !p.Left {
			seat.UserID = userIDs[p.ID]
			r.players[seat.UserID] = p.ID
		}
		r.seats[p.Seat] = seat
	}
	if m.Status().Phase == "over" {
		r.phase = PhaseResults
	}
	return r
}

func (h *Hub) loadMatch(ctx context.Context, r *Room) (*gameengine.Match, map[string]string, error) {
	var row db.Match
	if err := h.DB.WithContext(ctx).Select("id", "game_version").First(&row, *r.matchID).Error; err != nil {
		return nil, nil, err
	}
	if now := r.pkg.Manifest.Version; !catalog.CanContinue(row.GameVersion, now) {
		return nil, nil, fmt.Errorf("it was played with version %s and now there is %s", row.GameVersion, now)
	}
	return h.Engine.Load(ctx, row.ID, r.pkg)
}

// Create opens a room hosted by u.
func (h *Hub) Create(ctx context.Context, u User, name, gameID string) (*Room, error) {
	pkg := h.Catalog.Get(gameID)
	if pkg == nil {
		return nil, ErrBadGame
	}
	return h.create(ctx, u, name, pkg, nil)
}

// CreateFromSave opens a room hosted by u to go on with a saved game.
func (h *Hub) CreateFromSave(ctx context.Context, u User, name string, saveID int64) (*Room, error) {
	save, pkg, err := h.usableSave(ctx, u, saveID)
	if err != nil {
		return nil, err
	}
	return h.create(ctx, u, name, pkg, save)
}

func (h *Hub) create(ctx context.Context, u User, name string, pkg *game.Package, save *db.Save) (*Room, error) {
	name, ok := cleanName(name)
	if !ok {
		return nil, ErrBadName
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, r := range h.rooms {
		r.mu.Lock()
		if r.hostID == u.ID {
			n++
		}
		r.mu.Unlock()
	}
	if n >= MaxRoomsPerHost {
		return nil, ErrTooMany
	}
	r := h.newRoom(strings.ToLower(rand.Text()[:12]))
	r.name, r.hostID, r.hostName, r.gameID, r.pkg = name, u.ID, u.Name, pkg.Manifest.ID, pkg
	r.options, r.phase = pkg.Manifest.DefaultOptions(), PhaseConfiguring
	r.createdAt, r.hostSince = h.now(), h.now()
	if save != nil {
		r.setLoaded(save, pkg)
	}
	r.save(ctx)
	if h.rooms == nil {
		h.rooms = map[string]*Room{}
	}
	h.rooms[r.id] = r
	return r, nil
}

func cleanName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n > 0 && n <= MaxNameLen && !messyText(s)
}

// Get returns an open room, or nil.
func (h *Hub) Get(id string) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[id]
}

// List returns the rooms as userID sees them: theirs first, then the latest.
func (h *Hub) List(userID string) []Summary {
	h.mu.Lock()
	out := make([]Summary, 0, len(h.rooms))
	for _, r := range h.rooms {
		out = append(out, r.summary(userID))
	}
	h.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seated != out[j].Seated {
			return out[i].Seated
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// Close deletes a room. Only its host or a platform admin can.
func (h *Hub) Close(ctx context.Context, id string, u User) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[id]
	if r == nil {
		return ErrNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hostID != u.ID && !u.Admin {
		return ErrForbidden
	}
	return h.drop(ctx, r)
}

// drop needs both locks.
func (h *Hub) drop(ctx context.Context, r *Room) error {
	if err := r.close(ctx); err != nil {
		return err
	}
	delete(h.rooms, r.id)
	return h.DB.WithContext(ctx).Delete(&db.Room{ID: r.id}).Error
}

// Sweep deletes the rooms nobody uses. Matches in progress are never deleted.
func (h *Hub) Sweep(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		r.mu.Lock()
		if r.phase != PhasePlaying && len(r.clients) == 0 && h.now().Sub(r.updatedAt) > IdleRoom {
			if err := h.drop(ctx, r); err != nil {
				r.log().Error("delete idle room", "err", err)
			}
		}
		r.mu.Unlock()
	}
}
