package room

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
)

const (
	MaxChatLen    = 500
	ChatBurst     = 5
	ChatRefill    = time.Second
	ChatHistory   = 50
	clientBufSize = 128

	// HostAway is how long the host has to be gone before someone else can take over.
	HostAway = time.Minute
)

// Client is a connection (a tab). A user can have several.
type Client struct {
	User User

	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

// NewClient creates a client with its send queue.
func NewClient(u User) *Client {
	return &Client{User: u, send: make(chan []byte, clientBufSize), done: make(chan struct{})}
}

// Outbox is the queue of messages to send.
func (c *Client) Outbox() <-chan []byte { return c.send }

// Done is closed when the room drops the client.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close marks the client as finished.
func (c *Client) Close() { c.closeOnce.Do(func() { close(c.done) }) }

type memberState struct {
	Member
	conns      int
	chatTokens float64
	chatLast   time.Time
}

// Room is one room. mu guards everything below it. It never calls the Hub.
type Room struct {
	id     string
	hub    *Hub // only its engine, catalog, database, logger and clock
	mu     sync.Mutex
	closed bool

	name      string
	hostID    string
	hostName  string
	hostSince time.Time // when the host was last seen, if not online
	gameID    string
	pkg       *game.Package // nil only in PhaseUnavailable
	phase     Phase
	seats     map[int]Seat
	options   game.OptionValues
	match     *gameengine.Match
	matchID   *int64
	players   map[string]string // userID -> playerID during the match
	saveID    *int64            // saved game this match comes from or was last saved to
	loaded    *db.Save          // saved game to go on with, while configuring

	clients   map[*Client]struct{}
	members   map[string]*memberState // by userID
	order     []string                // members by arrival
	history   []chatMsg
	createdAt time.Time
	updatedAt time.Time
}

// setup is the JSON kept in rooms.setup.
type setup struct {
	Seats   []Seat            `json:"seats"`
	Options game.OptionValues `json:"options"`
	SaveID  *int64            `json:"saveId,omitempty"`
}

// save writes the room down. A failure is logged: the match itself is saved by
// the engine on every move, and that one does reject the move.
func (r *Room) save(ctx context.Context) {
	r.updatedAt = r.hub.now()
	s, _ := json.Marshal(setup{Seats: r.sortedSeats(), Options: r.options, SaveID: r.saveID})
	row := db.Room{ID: r.id, Name: r.name, HostID: r.hostID, HostName: r.hostName, GameID: r.gameID,
		Setup: string(s), MatchID: r.matchID, CreatedAt: r.createdAt, UpdatedAt: r.updatedAt}
	if err := r.hub.DB.WithContext(context.WithoutCancel(ctx)).Save(&row).Error; err != nil {
		r.log().Error("save room", "err", err)
	}
}

func (r *Room) log() *slog.Logger { return r.hub.Logger.With("room", r.id) }

// -- sending ---------------------------------------------------------------

func (r *Room) sendRaw(c *Client, b []byte) {
	select {
	case <-c.done:
	case c.send <- b:
	default:
		// The client can't keep up: drop it instead of holding the room back.
		r.log().Warn("slow client dropped", "user", c.User.ID)
		c.Close()
	}
}

func (r *Room) send(c *Client, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		r.log().Error("marshal", "err", err)
		return
	}
	r.sendRaw(c, b)
}

func (r *Room) broadcast(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		r.log().Error("marshal", "err", err)
		return
	}
	for c := range r.clients {
		r.sendRaw(c, b)
	}
}

func (r *Room) sendErr(c *Client, code, msg string) {
	r.send(c, errorMsg{T: "error", Code: code, Message: msg})
}

func (r *Room) state() State {
	st := State{ID: r.id, Name: r.name, Phase: r.phase, HostID: r.hostID, HostName: r.hostName,
		Members: []Member{}, Seats: r.sortedSeats(), Options: r.options, SaveID: r.saveID}
	if r.loaded != nil {
		st.Loaded = r.loaded.Name
	}
	for _, id := range r.order {
		st.Members = append(st.Members, r.members[id].Member)
	}
	if r.pkg != nil {
		g := InfoOf(r.pkg)
		st.Game = &g
	}
	st.CanRemove = r.phase == PhasePlaying && r.match.CanRemove()
	return st
}

func (r *Room) sortedSeats() []Seat {
	out := make([]Seat, 0, len(r.seats))
	for _, s := range r.seats {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seat < out[j].Seat })
	return out
}

func (r *Room) broadcastRoom() { r.broadcast(roomMsg{T: "room", Room: r.state()}) }

// changed saves the room and tells everyone.
func (r *Room) changed(ctx context.Context) {
	r.save(ctx)
	r.broadcastRoom()
}

// State returns the current state.
func (r *Room) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state()
}

func (r *Room) summary(userID string) Summary {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Summary{ID: r.id, Name: r.name, Phase: r.phase, HostID: r.hostID, HostName: r.hostName,
		GameName: r.gameID, Players: []string{}, UpdatedAt: r.updatedAt}
	if r.pkg != nil {
		s.GameName, s.MaxPlayers = r.pkg.Manifest.Name, r.pkg.Manifest.Players.Max
	}
	for _, x := range r.sortedSeats() {
		if !x.Left {
			s.Players = append(s.Players, x.Name)
		}
	}
	for _, m := range r.members {
		if m.Online {
			s.Online++
		}
	}
	s.Seated = r.seatOf(userID) >= 0
	s.YourTurn = r.phase == PhasePlaying && s.Seated && r.match.Status().IsActive(r.players[userID])
	return s
}

// -- connections -----------------------------------------------------------

// Join registers a connection and sends it the state. False if the room closed.
func (r *Room) Join(c *Client) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.clients[c] = struct{}{}
	id := c.User.ID
	m, ok := r.members[id]
	if !ok {
		m = &memberState{Member: Member{UserID: id}, chatTokens: ChatBurst}
		r.members[id] = m
		r.order = append(r.order, id)
	}
	m.Name, m.Online = c.User.Name, true
	m.conns++
	if id == r.hostID {
		r.hostName = c.User.Name
	}
	r.send(c, welcomeMsg{T: "welcome", You: m.Member})
	for _, h := range r.history {
		r.send(c, h)
	}
	r.broadcastRoom()
	if r.match != nil {
		r.sendMatchState(context.Background(), c)
	}
	return true
}

// Leave drops a connection. A user with none left goes offline and, without a
// seat, off the list.
func (r *Room) Leave(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	c.Close()
	m := r.members[c.User.ID]
	if m.conns--; m.conns > 0 {
		return
	}
	m.Online = false
	if c.User.ID == r.hostID {
		r.hostSince = r.hub.now()
	}
	r.dropAway()
	r.broadcastRoom()
}

// dropAway takes offline members without a seat off the list.
func (r *Room) dropAway() {
	r.order = slices.DeleteFunc(r.order, func(id string) bool {
		if r.members[id].Online || r.seatOf(id) >= 0 {
			return false
		}
		delete(r.members, id)
		return true
	})
}

func (r *Room) online(userID string) bool {
	m := r.members[userID]
	return m != nil && m.Online
}

func (r *Room) seatOf(userID string) int {
	for n, s := range r.seats {
		if s.UserID == userID {
			return n
		}
	}
	return -1
}

// close ends the room for everyone. The Hub deletes it afterwards.
func (r *Room) close(ctx context.Context) error {
	if r.match != nil {
		if err := r.match.Abort(ctx); err != nil {
			return err
		}
	}
	r.closed = true
	r.broadcast(plainMsg{T: "closed"})
	for c := range r.clients {
		c.Close()
	}
	return nil
}

// Handle processes a message from the client.
func (r *Room) Handle(ctx context.Context, c *Client, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.clients[c]; !ok || r.closed {
		return
	}
	var m clientMsg
	if err := json.Unmarshal(data, &m); err != nil {
		r.sendErr(c, "bad_message", "Invalid message")
		return
	}
	if strings.HasPrefix(m.T, "host.") && c.User.ID != r.hostID {
		r.sendErr(c, "forbidden", "Only the host of the room can do that")
		return
	}
	switch m.T {
	case "ping":
		r.send(c, plainMsg{T: "pong"})
	case "chat.send":
		r.chat(c, m.Text)
	case "seat.take":
		r.takeSeat(ctx, c, m.Seat, m.Color)
	case "seat.leave":
		if n := r.seatOf(c.User.ID); n >= 0 {
			r.freeSeat(ctx, c, &n)
		}
	case "room.claimHost":
		r.claimHost(ctx, c)
	case "host.freeSeat":
		r.freeSeat(ctx, c, m.Seat)
	case "host.transfer":
		if !r.online(m.UserID) {
			r.sendErr(c, "bad_member", "That person is not in the room right now")
			return
		}
		r.setHost(ctx, m.UserID)
	case "host.chooseGame":
		r.chooseGame(ctx, c, m.Game)
	case "host.setOptions":
		r.setOptions(ctx, c, m.Options)
	case "host.loadSave":
		r.loadSave(ctx, c, m.SaveID)
	case "host.start":
		r.start(ctx, c)
	case "host.reset":
		r.reset(ctx, c)
	case "host.removePlayer":
		r.removePlayer(ctx, c, m.PlayerID)
	case "match.save":
		r.saveMatch(ctx, c, m.Name, m.SaveID)
	case "match.move":
		r.move(ctx, c, m.MoveID, m.Move)
	default:
		r.sendErr(c, "unknown_message", fmt.Sprintf("Unknown message type %q", m.T))
	}
}

// -- chat ------------------------------------------------------------------

func (r *Room) chat(c *Client, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if utf8.RuneCountInString(text) > MaxChatLen {
		r.sendErr(c, "chat_too_long", fmt.Sprintf("Messages can't be longer than %d characters", MaxChatLen))
		return
	}
	m := r.members[c.User.ID]
	now := r.hub.now()
	if !m.chatLast.IsZero() {
		m.chatTokens = min(ChatBurst, m.chatTokens+now.Sub(m.chatLast).Seconds()/ChatRefill.Seconds())
	}
	m.chatLast = now
	if m.chatTokens < 1 {
		r.sendErr(c, "chat_rate", "You are sending messages too fast")
		return
	}
	m.chatTokens--
	if messyText(text) {
		r.sendErr(c, "bad_message", "That message can't be sent: it has glitched letters or a block drawing")
		return
	}
	msg := chatMsg{T: "chat", From: m.Name, Text: text, At: now.Format(time.RFC3339Nano)}
	r.history = append(r.history, msg)
	if len(r.history) > ChatHistory {
		r.history = r.history[len(r.history)-ChatHistory:]
	}
	r.broadcast(msg)
}

// -- seats and host --------------------------------------------------------

func (r *Room) takeSeat(ctx context.Context, c *Client, seat *int, color string) {
	if r.phase != PhaseConfiguring {
		r.sendErr(c, "wrong_phase", "Seats are chosen before the match starts")
		return
	}
	if r.loaded != nil {
		r.takeSavedSeat(ctx, c, seat)
		return
	}
	man := r.pkg.Manifest
	if seat == nil || *seat < 0 || *seat >= man.Players.Max {
		r.sendErr(c, "bad_seat", "That seat doesn't exist")
		return
	}
	if s, ok := r.seats[*seat]; ok && s.UserID != c.User.ID {
		r.sendErr(c, "seat_taken", "That seat is already taken")
		return
	}
	if color != "" {
		if !slices.Contains(man.Colors, color) {
			r.sendErr(c, "bad_color", "That color is not available in this game")
			return
		}
		for _, s := range r.seats {
			if s.Color == color && s.UserID != c.User.ID {
				r.sendErr(c, "color_taken", "Another player already picked that color")
				return
			}
		}
	}
	if old := r.seatOf(c.User.ID); old >= 0 {
		delete(r.seats, old)
	}
	r.seats[*seat] = Seat{Player: game.Player{ID: "u" + c.User.ID, Name: c.User.Name, Seat: *seat, Color: color}, UserID: c.User.ID}
	r.changed(ctx)
}

func (r *Room) freeSeat(ctx context.Context, c *Client, seat *int) {
	if r.phase != PhaseConfiguring {
		r.sendErr(c, "wrong_phase", "Seats can only be freed before the match starts")
		return
	}
	if seat == nil {
		r.sendErr(c, "bad_seat", "That seat doesn't exist")
		return
	}
	if r.loaded != nil {
		r.vacate(*seat)
	} else {
		delete(r.seats, *seat)
	}
	r.dropAway()
	r.changed(ctx)
}

// claimHost lets someone else take over a room whose host is gone.
func (r *Room) claimHost(ctx context.Context, c *Client) {
	if c.User.ID == r.hostID {
		return
	}
	if r.online(r.hostID) {
		r.sendErr(c, "forbidden", r.hostName+" is hosting this room")
		return
	}
	if left := HostAway - r.hub.now().Sub(r.hostSince); left > 0 {
		r.sendErr(c, "host_away", fmt.Sprintf("%s just left. You can take over in %d s", r.hostName, int(left.Seconds())+1))
		return
	}
	r.setHost(ctx, c.User.ID)
}

func (r *Room) setHost(ctx context.Context, userID string) {
	r.hostID, r.hostName = userID, r.members[userID].Name
	r.changed(ctx)
	r.sendMatchStates(ctx) // the rules can show the host something else
}

// -- match -----------------------------------------------------------------

func (r *Room) chooseGame(ctx context.Context, c *Client, id string) {
	if r.phase == PhasePlaying {
		r.sendErr(c, "wrong_phase", "End the current match first")
		return
	}
	pkg := r.hub.Catalog.Get(id)
	if pkg == nil {
		r.sendErr(c, "bad_game", "That game is not available")
		return
	}
	if r.phase == PhaseUnavailable && !r.dropMatch(ctx, c) {
		return
	}
	if r.loaded != nil {
		// Seats were kept for whoever played it: only those here stay.
		for n, s := range r.seats {
			if !r.online(s.UserID) {
				delete(r.seats, n)
			}
		}
	}
	r.toConfiguring()
	// Seats stay when they fit; colors belong to each game.
	r.gameID, r.pkg, r.options = pkg.Manifest.ID, pkg, pkg.Manifest.DefaultOptions()
	for n, s := range r.seats {
		if n >= pkg.Manifest.Players.Max {
			delete(r.seats, n)
			continue
		}
		s.Color = ""
		r.seats[n] = s
	}
	for n := range pkg.Manifest.Players.Max {
		if s, ok := r.seats[n]; ok {
			s.Color = r.freeColor()
			r.seats[n] = s
		}
	}
	r.dropAway()
	r.changed(ctx)
}

func (r *Room) freeColor() string {
	for _, c := range r.pkg.Manifest.Colors {
		if !slices.ContainsFunc(r.sortedSeats(), func(s Seat) bool { return s.Color == c }) {
			return c
		}
	}
	return ""
}

func (r *Room) setOptions(ctx context.Context, c *Client, opts game.OptionValues) {
	if r.phase != PhaseConfiguring {
		r.sendErr(c, "wrong_phase", "Options are chosen before the match starts")
		return
	}
	if r.loaded != nil {
		r.sendErr(c, "wrong_phase", "A saved game goes on with its own options")
		return
	}
	merged, err := r.pkg.Manifest.MergeOptions(r.options, opts)
	if err != nil {
		r.sendErr(c, "bad_options", err.Error())
		return
	}
	r.options = merged
	r.changed(ctx)
}

func (r *Room) start(ctx context.Context, c *Client) {
	if r.phase != PhaseConfiguring {
		r.sendErr(c, "wrong_phase", "There is no match to start")
		return
	}
	if r.loaded != nil {
		r.resume(ctx, c)
		return
	}
	man := r.pkg.Manifest
	if n := len(r.seats); n < man.Players.Min || n > man.Players.Max {
		r.sendErr(c, "bad_players", fmt.Sprintf("%s is for %d to %d players", man.Name, man.Players.Min, man.Players.Max))
		return
	}
	// Seats become 0..n-1 in the chosen order, and players p1..pn.
	seats := map[int]Seat{}
	players := make([]game.Player, 0, len(r.seats))
	byUser, userIDs := map[string]string{}, map[string]string{}
	for i, s := range r.sortedSeats() {
		s.Seat, s.ID = i, "p"+strconv.Itoa(i+1)
		seats[i] = s
		players = append(players, s.Player)
		byUser[s.UserID], userIDs[s.ID] = s.ID, s.UserID
	}
	m, err := r.hub.Engine.NewMatch(ctx, r.pkg, players, r.options, userIDs)
	if err != nil {
		r.log().Error("start match", "game", r.gameID, "err", err)
		r.sendErr(c, "start_failed", "The game failed to start")
		return
	}
	id := m.ID()
	r.seats, r.players, r.match, r.matchID, r.phase = seats, byUser, m, &id, PhasePlaying
	r.afterMatchChange(ctx)
}

// dropMatch marks the match as cancelled.
func (r *Room) dropMatch(ctx context.Context, c *Client) bool {
	var err error
	if r.match != nil {
		err = r.match.Abort(ctx)
	} else if r.matchID != nil {
		err = r.hub.Engine.Delete(ctx, *r.matchID)
	}
	if err != nil {
		r.log().Error("cancel match", "err", err)
		r.sendErr(c, "engine_error", "The match could not be ended")
	}
	return err == nil
}

// toConfiguring clears the table and keeps whoever is still seated.
func (r *Room) toConfiguring() {
	r.match, r.matchID, r.players, r.saveID, r.loaded = nil, nil, nil, nil, nil
	r.phase = PhaseConfiguring
	for n, s := range r.seats {
		if s.UserID == "" {
			delete(r.seats, n)
		}
	}
	r.dropAway()
}

// reset goes back to choosing seats: after a match, or cancelling it.
func (r *Room) reset(ctx context.Context, c *Client) {
	if r.phase != PhasePlaying && r.phase != PhaseResults {
		r.sendErr(c, "wrong_phase", "There is no match to end")
		return
	}
	if !r.dropMatch(ctx, c) {
		return
	}
	r.toConfiguring()
	r.changed(ctx)
}

func (r *Room) move(ctx context.Context, c *Client, moveID string, mv json.RawMessage) {
	res := func(e *game.MoveError) {
		r.send(c, moveResultMsg{T: "match.moveResult", MoveID: moveID, OK: e == nil, Error: e})
	}
	if r.phase != PhasePlaying {
		res(&game.MoveError{Code: "no_match", Message: "There is no match being played"})
		return
	}
	// The host can roll for someone who is away, if the game asks for it in its
	// status. The rules decide which moves they accept that way.
	host := c.User.ID == r.hostID
	st := r.match.Status()
	asHost := host && st.AdminMoves
	pid, ok := r.players[c.User.ID]
	if !ok && !asHost {
		res(&game.MoveError{Code: "spectator", Message: "You are watching, not playing"})
		return
	}
	if !st.IsActive(pid) && !asHost {
		res(&game.MoveError{Code: "not_your_turn", Message: "It is not your turn"})
		return
	}
	if len(mv) == 0 {
		mv = json.RawMessage("null")
	}
	merr, err := r.match.Move(ctx, pid, host, mv)
	if err != nil {
		r.log().Error("game engine", "game", r.gameID, "err", err)
		merr = &game.MoveError{Code: "engine_error", Message: "The game failed to process that move"}
	}
	res(merr)
	if merr == nil {
		r.afterMatchChange(ctx)
	}
}

// removePlayer takes a disconnected player out. Their seat keeps their name.
func (r *Room) removePlayer(ctx context.Context, c *Client, playerID string) {
	if r.phase != PhasePlaying {
		r.sendErr(c, "no_match", "There is no match being played")
		return
	}
	n := -1
	for i, s := range r.seats {
		if s.ID == playerID && !s.Left {
			n = i
		}
	}
	if n < 0 {
		r.sendErr(c, "bad_member", "That player is not in the match")
		return
	}
	s := r.seats[n]
	if r.online(s.UserID) {
		r.sendErr(c, "bad_member", s.Name+" is connected: only someone who left can be removed")
		return
	}
	merr, err := r.match.Remove(ctx, playerID)
	if err != nil {
		r.log().Error("remove player", "game", r.gameID, "err", err)
		r.sendErr(c, "engine_error", "The game failed to remove "+s.Name)
		return
	}
	if merr != nil {
		r.sendErr(c, "bad_member", s.Name+" can't be removed: "+merr.Message)
		return
	}
	delete(r.players, s.UserID) // if they come back, they watch
	s.Left, s.UserID = true, ""
	r.seats[n] = s
	r.dropAway()
	r.afterMatchChange(ctx)
}

func (r *Room) afterMatchChange(ctx context.Context) {
	if r.match.Status().Phase == "over" {
		r.phase = PhaseResults
	}
	r.changed(ctx)
	r.sendMatchStates(ctx)
}

func (r *Room) sendMatchStates(ctx context.Context) {
	if r.match == nil {
		return
	}
	for c := range r.clients {
		r.sendMatchState(ctx, c)
	}
}

func (r *Room) sendMatchState(ctx context.Context, c *Client) {
	pid := r.players[c.User.ID]
	view, err := r.match.View(ctx, pid, c.User.ID == r.hostID)
	if err != nil {
		r.log().Error("match view", "game", r.gameID, "viewer", pid, "err", err)
		r.sendErr(c, "view_failed", "The match could not be shown")
		return
	}
	var me *string
	if pid != "" {
		me = &pid
	}
	r.send(c, matchStateMsg{T: "match.state", Match: r.match.ID(), Me: me, View: view, Status: r.match.Status(), Seq: r.match.Seq()})
}
