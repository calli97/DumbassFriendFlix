package room

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
)

type testHub struct {
	*Hub
	t   *testing.T
	now time.Time
}

func testPkg(t *testing.T, id, version string, max int) *game.Package {
	b, err := os.ReadFile(filepath.Join("..", "gameengine", "testdata", id+".js"))
	if err != nil {
		t.Fatal(err)
	}
	return &game.Package{Logic: b, Manifest: game.Manifest{ID: id, Name: id, Version: version, Client: "client/index.html",
		Players: game.PlayerRange{Min: 2, Max: max}, Colors: []string{"rojo", "azul", "verde"},
		Options: []game.OptionDef{{ID: "meta", Label: "Meta", Type: "int", Default: json.RawMessage("5")}}}}
}

func testCatalog(t *testing.T, version string) *catalog.Catalog {
	return catalog.New(testPkg(t, "leave", version, 3), testPkg(t, "counter", version, 2))
}

func newHub(t *testing.T) *testHub {
	g, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(g) })
	h := &testHub{t: t, now: time.Now()}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	h.Hub = &Hub{DB: g, Engine: &gameengine.Engine{DB: g, Logger: l}, Catalog: testCatalog(t, "1.0.0"), Logger: l,
		Now: func() time.Time { return h.now }}
	return h
}

// restart loads everything again from the database, as after a deploy.
func (h *testHub) restart(version string) {
	h.t.Helper()
	h.Catalog = testCatalog(h.t, version)
	if err := h.Restore(context.Background()); err != nil {
		h.t.Fatal(err)
	}
}

func (h *testHub) open(id, name, gameID string) *Room {
	h.t.Helper()
	r, err := h.Create(context.Background(), User{ID: id, Name: name}, "Sala de "+name, gameID)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

type tc struct {
	*Client
	t *testing.T
	r *Room
}

func (h *testHub) join(r *Room, id, name string) tc {
	h.t.Helper()
	c := NewClient(User{ID: id, Name: name})
	if !r.Join(c) {
		h.t.Fatal("room closed")
	}
	return tc{c, h.t, r}
}

func (c tc) drain() (out []map[string]any) {
	for {
		select {
		case b := <-c.Outbox():
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			out = append(out, m)
		default:
			return
		}
	}
}

func (c tc) last(typ string) (found map[string]any) {
	c.t.Helper()
	for _, m := range c.drain() {
		if m["t"] == typ {
			found = m
		}
	}
	if found == nil {
		c.t.Fatalf("no %q arrived", typ)
	}
	return
}

func (c tc) do(msg string) { c.r.Handle(context.Background(), c.Client, []byte(msg)) }

func (c tc) expectErr(msg, code string) {
	c.t.Helper()
	c.drain()
	c.do(msg)
	if e := c.last("error"); e["code"] != code {
		c.t.Fatalf("%s: want %q, got %v", msg, code, e)
	}
}

func (c tc) move(mv string) string {
	c.t.Helper()
	c.drain()
	c.do(`{"t":"match.move","moveId":"m","move":` + mv + `}`)
	res := c.last("match.moveResult")
	if res["ok"] == true {
		return "ok"
	}
	return res["error"].(map[string]any)["code"].(string)
}

func seats(r *Room) string {
	out := ""
	for _, s := range r.State().Seats {
		out += string(rune('0'+s.Seat)) + s.Name + "/" + s.Color + " "
	}
	return out
}

func TestAnyoneHostsTheirRoom(t *testing.T) {
	h := newHub(t)
	r := h.open("2", "Ana", "counter")
	ana, beto := h.join(r, "2", "Ana"), h.join(r, "3", "Beto")
	beto.expectErr(`{"t":"host.start"}`, "forbidden")
	beto.expectErr(`{"t":"host.setOptions","options":{"meta":9}}`, "forbidden")
	ana.expectErr(`{"t":"host.start"}`, "bad_players")
	ana.do(`{"t":"seat.take","seat":1,"color":"rojo"}`)
	beto.expectErr(`{"t":"seat.take","seat":1}`, "seat_taken")
	beto.expectErr(`{"t":"seat.take","seat":0,"color":"rojo"}`, "color_taken")
	beto.expectErr(`{"t":"seat.take","seat":2}`, "bad_seat")
	beto.do(`{"t":"seat.take","seat":0,"color":"azul"}`)
	ana.do(`{"t":"host.setOptions","options":{"meta":6}}`)
	ana.do(`{"t":"host.start"}`)
	if st := r.State(); st.Phase != PhasePlaying || st.Options["meta"] != 6.0 {
		t.Fatalf("started: %+v", st)
	}
	caro := h.join(r, "4", "Caro")
	if m := caro.last("match.state"); m["me"] != nil {
		t.Fatalf("Caro only watches: %v", m)
	}
	if got := caro.move(`{"add":1}`); got != "spectator" {
		t.Fatal(got)
	}
	if got := ana.move(`{"add":1}`); got != "not_your_turn" {
		t.Fatal(got)
	}
	if got := beto.move(`{"add":3}`); got != "ok" {
		t.Fatal(got)
	}
	if l := h.List("2"); !l[0].YourTurn || h.List("3")[0].YourTurn || h.List("4")[0].Seated {
		t.Fatalf("list: %+v", l)
	}
	if got := ana.move(`{"add":3}`); got != "ok" || r.State().Phase != PhaseResults {
		t.Fatal("it should be over", got)
	}
	// Play again: same seats, ready to start.
	ana.do(`{"t":"host.reset"}`)
	ana.do(`{"t":"host.start"}`)
	if r.State().Phase != PhasePlaying || seats(r) != "0Beto/azul 1Ana/rojo " {
		t.Fatalf("again: %+v", r.State())
	}
}

// Several matches at once, each with its own state.
func TestSimultaneousRooms(t *testing.T) {
	h := newHub(t)
	var wg sync.WaitGroup
	for i := range 8 {
		a, b := string(rune('a'+i)), string(rune('A'+i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := h.open(a, a, "leave")
			ca, cb := h.join(r, a, a), h.join(r, b, b)
			ca.do(`{"t":"seat.take","seat":0}`)
			cb.do(`{"t":"seat.take","seat":1}`)
			ca.do(`{"t":"host.start"}`)
			for range i + 1 {
				ca.do(`{"t":"match.move","moveId":"x","move":{"add":1}}`)
				cb.do(`{"t":"match.move","moveId":"y","move":{"add":1}}`)
				h.List(a)
			}
			if v := cb.last("match.state")["view"].(map[string]any); v["total"] != float64(2*(i+1)) {
				t.Errorf("room %d: %v", i, v)
			}
		}()
	}
	wg.Wait()
	if n := len(h.List("a")); n != 8 {
		t.Fatalf("%d rooms", n)
	}
}

func TestRestart(t *testing.T) {
	h := newHub(t)
	playing, waiting := h.open("1", "Nahuel", "leave"), h.open("2", "Ana", "leave")
	n, a := h.join(playing, "1", "Nahuel"), h.join(playing, "2", "Ana")
	n.do(`{"t":"seat.take","seat":0,"color":"rojo"}`)
	a.do(`{"t":"seat.take","seat":2,"color":"verde"}`)
	n.do(`{"t":"host.start"}`)
	n.move(`{"add":4}`)
	w := h.join(waiting, "2", "Ana")
	w.do(`{"t":"seat.take","seat":1,"color":"azul"}`)
	w.do(`{"t":"host.setOptions","options":{"meta":8}}`)

	h.restart("1.0.3")
	r := h.Get(playing.id)
	a = h.join(r, "2", "Ana")
	if m := a.last("match.state"); m["me"] != "p2" || m["seq"] != 1.0 || m["view"].(map[string]any)["total"] != 4.0 {
		t.Fatalf("goes on: %v", m)
	}
	if got := a.move(`{"add":1}`); got != "ok" {
		t.Fatal(got)
	}
	if r2 := h.Get(waiting.id); seats(r2) != "1Ana/azul " || r2.State().Options["meta"] != 8.0 || r2.State().HostID != "2" {
		t.Fatalf("waiting: %+v", r2.State())
	}

	// New rules: that match can't go on, but the room is still good.
	h.restart("1.1.0")
	r = h.Get(playing.id)
	n = h.join(r, "1", "Nahuel")
	if r.State().Phase != PhaseUnavailable {
		t.Fatalf("%+v", r.State())
	}
	n.expectErr(`{"t":"host.start"}`, "wrong_phase")
	n.expectErr(`{"t":"seat.take","seat":0}`, "wrong_phase")
	h.List("1")
	n.do(`{"t":"host.chooseGame","game":"counter"}`)
	n.do(`{"t":"host.start"}`)
	if r.State().Phase != PhasePlaying {
		t.Fatalf("%+v", r.State())
	}
}

func TestHostMovesAndRemoves(t *testing.T) {
	h := newHub(t)
	r := h.open("1", "Nahuel", "leave")
	host, ana, beto := h.join(r, "1", "Nahuel"), h.join(r, "2", "Ana"), h.join(r, "3", "Beto")
	caro := h.join(r, "4", "Caro")
	ana.do(`{"t":"seat.take","seat":0}`)
	beto.do(`{"t":"seat.take","seat":1}`)
	caro.do(`{"t":"seat.take","seat":2}`)
	host.do(`{"t":"host.start"}`)
	if host.last("match.state")["view"].(map[string]any)["admin"] != true || ana.last("match.state")["view"].(map[string]any)["admin"] != false {
		t.Fatal("ctx.admin is the host")
	}
	if got := ana.move(`{"add":1,"player":"p2","admin":true}`); got != "admin" {
		t.Fatal(got)
	}
	if got := host.move(`{"add":1,"player":"p1"}`); got != "ok" {
		t.Fatal(got)
	}
	host.expectErr(`{"t":"host.removePlayer","playerId":"p2"}`, "bad_member")
	r.Leave(beto.Client)
	ana.expectErr(`{"t":"host.removePlayer","playerId":"p2"}`, "forbidden")
	host.do(`{"t":"host.removePlayer","playerId":"p2"}`)
	if m := ana.last("match.state"); !reflect.DeepEqual(m["status"].(map[string]any)["activePlayers"], []any{"p3"}) {
		t.Fatalf("goes on without Beto: %v", m)
	}
	if beto = h.join(r, "3", "Beto"); beto.last("match.state")["me"] != nil {
		t.Fatal("whoever was removed comes back to watch")
	}
	h.restart("1.0.0")
	r = h.Get(r.id)
	if s := r.State().Seats[1]; !s.Left || s.UserID != "" || h.join(r, "3", "Beto").last("match.state")["me"] != nil {
		t.Fatalf("still out after a restart: %+v", s)
	}
	host = h.join(r, "1", "Nahuel")
	host.do(`{"t":"host.reset"}`)
	if seats(r) != "0Ana/ 2Caro/ " {
		t.Fatalf("the removed seat is free again: %s", seats(r))
	}
	host.do(`{"t":"host.freeSeat","seat":2}`)
	if seats(r) != "0Ana/ " {
		t.Fatal(seats(r))
	}
}

func TestHostHandover(t *testing.T) {
	h := newHub(t)
	r := h.open("1", "Nahuel", "leave")
	host, ana := h.join(r, "1", "Nahuel"), h.join(r, "2", "Ana")
	ana.expectErr(`{"t":"room.claimHost"}`, "forbidden")
	r.Leave(host.Client)
	ana.expectErr(`{"t":"room.claimHost"}`, "host_away")
	h.now = h.now.Add(HostAway)
	ana.do(`{"t":"room.claimHost"}`)
	if st := r.State(); st.HostID != "2" || st.HostName != "Ana" {
		t.Fatalf("%+v", st)
	}
	host = h.join(r, "1", "Nahuel")
	ana.expectErr(`{"t":"host.transfer","userId":"9"}`, "bad_member")
	ana.do(`{"t":"host.transfer","userId":"1"}`)
	if r.State().HostID != "1" {
		t.Fatal("transfer")
	}
}

func TestCreateCloseSweep(t *testing.T) {
	ctx := context.Background()
	h := newHub(t)
	ana := User{ID: "2", Name: "Ana"}
	for name, want := range map[string]error{" ": ErrBadName, string(make([]rune, 61)): ErrBadName} {
		if _, err := h.Create(ctx, ana, name, "leave"); !errors.Is(err, want) {
			t.Fatalf("%q: %v", name, err)
		}
	}
	if _, err := h.Create(ctx, ana, "x", "nope"); !errors.Is(err, ErrBadGame) {
		t.Fatal(err)
	}
	r := h.open("2", "Ana", "leave")
	for range MaxRoomsPerHost - 1 {
		h.open("2", "Ana", "leave")
	}
	if _, err := h.Create(ctx, ana, "x", "leave"); !errors.Is(err, ErrTooMany) {
		t.Fatal(err)
	}
	c := h.join(r, "2", "Ana")
	if err := h.Close(ctx, r.id, User{ID: "3", Name: "Beto"}); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if err := h.Close(ctx, r.id, User{ID: "9", Name: "Admin", Admin: true}); err != nil {
		t.Fatal(err)
	}
	c.last("closed")
	select {
	case <-c.Done():
	default:
		t.Fatal("still connected")
	}
	if r.Join(NewClient(ana)) || h.Get(r.id) != nil {
		t.Fatal("the room is gone")
	}

	// One in use, one with a match in progress; the other two go away.
	rest := h.List("2")
	used, busy := h.Get(rest[0].ID), h.Get(rest[1].ID)
	h.join(used, "2", "Ana")
	a, b := h.join(busy, "2", "Ana"), h.join(busy, "3", "Beto")
	a.do(`{"t":"seat.take","seat":0}`)
	b.do(`{"t":"seat.take","seat":1}`)
	a.do(`{"t":"host.start"}`)
	busy.Leave(a.Client)
	busy.Leave(b.Client)
	h.now = h.now.Add(IdleRoom + time.Minute)
	h.Sweep(ctx)
	h.restart("1.0.0")
	if len(h.List("2")) != 2 || h.Get(used.id) == nil || h.Get(busy.id) == nil {
		t.Fatalf("after the sweep: %+v", h.List("2"))
	}
}
