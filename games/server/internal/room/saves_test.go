package room

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
)

var ctx = context.Background()

// playing opens a room with Ana (2, host) and Beto (3) in a match.
func (h *testHub) playing(gameID string) (*Room, tc, tc) {
	h.t.Helper()
	r := h.open("2", "Ana", gameID)
	ana, beto := h.join(r, "2", "Ana"), h.join(r, "3", "Beto")
	ana.do(`{"t":"seat.take","seat":0,"color":"rojo"}`)
	beto.do(`{"t":"seat.take","seat":1,"color":"azul"}`)
	ana.do(`{"t":"host.setOptions","options":{"meta":4}}`)
	ana.do(`{"t":"host.start"}`)
	if r.State().Phase != PhasePlaying {
		h.t.Fatal("not playing")
	}
	return r, ana, beto
}

func (h *testHub) saves(u User) []SaveInfo {
	h.t.Helper()
	out, err := h.Saves(ctx, u)
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

func (c tc) ok(msg string) {
	c.t.Helper()
	c.drain()
	c.do(msg)
	for _, m := range c.drain() {
		if m["t"] == "error" {
			c.t.Fatalf("%s: %v", msg, m)
		}
	}
}

func view(c tc) string {
	c.t.Helper()
	return fmt.Sprint(c.last("match.state")["view"])
}

func TestSaveAndContinue(t *testing.T) {
	h := newHub(t)
	r, ana, beto := h.playing("counter")
	if got := ana.move(`{"add":1}`); got != "ok" {
		t.Fatal(got)
	}
	if n := len(h.saves(User{ID: "2"})); n != 0 {
		t.Fatalf("nothing is saved on its own: %d", n)
	}
	caro := h.join(r, "4", "Caro")
	caro.expectErr(`{"t":"match.save","name":"x"}`, "spectator")
	beto.expectErr(`{"t":"match.save","name":"  "}`, "bad_save")
	ana.drain()
	beto.do(`{"t":"match.save","name":"La larga"}`)
	if m := ana.last("match.saved"); m["by"] != "Beto" || m["name"] != "La larga" {
		t.Fatal(m)
	}
	l := h.saves(User{ID: "4"})
	if len(l) != 1 || l[0].Mine || !l[0].Available || l[0].Moves != 1 || l[0].SavedBy != "Beto" || len(l[0].Players) != 2 {
		t.Fatalf("%+v", l)
	}
	if !h.saves(User{ID: "2"})[0].Mine {
		t.Fatal("Ana plays it")
	}
	ana.drain()
	if got := beto.move(`{"add":1}`); got != "ok" {
		t.Fatal(got)
	}
	want := view(ana)
	ana.ok(`{"t":"host.reset"}`)

	// Caro did not play it; Ana did, and goes on from the save, not from the end.
	if _, err := h.CreateFromSave(ctx, User{ID: "4", Name: "Caro"}, "x", l[0].ID); !errors.Is(err, ErrNotYourSave) {
		t.Fatal(err)
	}
	r2, err := h.CreateFromSave(ctx, User{ID: "2", Name: "Ana"}, "Seguimos", l[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if st := r2.State(); st.Phase != PhaseConfiguring || st.Loaded != "La larga" || seats(r2) != "0Ana/rojo 1Beto/azul " || st.Options["meta"] != 4.0 {
		t.Fatalf("%+v", st)
	}
	ana2, beto2 := h.join(r2, "2", "Ana"), h.join(r2, "3", "Beto")
	ana2.expectErr(`{"t":"host.setOptions","options":{"meta":9}}`, "wrong_phase")
	ana2.ok(`{"t":"host.start"}`)
	ana2.drain()
	if got := beto2.move(`{"add":1}`); got != "ok" {
		t.Fatal(got)
	}
	if got := view(ana2); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if len(h.saves(User{ID: "2"})) != 1 {
		t.Fatal("continuing keeps the save")
	}
}

func TestOverwriteSaves(t *testing.T) {
	h := newHub(t)
	r, ana, _ := h.playing("counter")
	ana.ok(`{"t":"match.save","name":"Una"}`)
	id := h.saves(User{ID: "2"})[0].ID
	if st := r.State(); st.SaveID == nil || *st.SaveID != id {
		t.Fatal(st.SaveID)
	}
	ana.move(`{"add":1}`)
	ana.ok(fmt.Sprintf(`{"t":"match.save","saveId":%d}`, id))
	if l := h.saves(User{ID: "2"}); len(l) != 1 || l[0].Moves != 1 || l[0].Name != "Una" {
		t.Fatalf("%+v", l)
	}
	ana.ok(`{"t":"match.save","name":"Otra"}`)

	// Another game is saved next to them, and can't go over them.
	_, ana2, _ := h.playing("leave")
	ana2.expectErr(fmt.Sprintf(`{"t":"match.save","saveId":%d}`, id), "bad_save")
	ana2.ok(`{"t":"match.save","name":"De otro juego"}`)
	if n := len(h.saves(User{ID: "2"})); n != 3 {
		t.Fatal(n)
	}
	// Neither can someone who had nothing to do with it.
	r3 := h.open("8", "Dani", "counter")
	dani, eva := h.join(r3, "8", "Dani"), h.join(r3, "9", "Eva")
	dani.do(`{"t":"seat.take","seat":0}`)
	eva.do(`{"t":"seat.take","seat":1}`)
	dani.ok(`{"t":"host.start"}`)
	dani.expectErr(fmt.Sprintf(`{"t":"match.save","saveId":%d}`, id), "bad_save")
	if err := h.DeleteSave(ctx, User{ID: "8"}, id); !errors.Is(err, ErrNotYourSave) {
		t.Fatal(err)
	}
	if err := h.DeleteSave(ctx, User{ID: "3"}, id); err != nil {
		t.Fatal(err)
	}
	if err := h.DeleteSave(ctx, User{ID: "3"}, id); !errors.Is(err, ErrNoSave) {
		t.Fatal(err)
	}
	ana.expectErr(fmt.Sprintf(`{"t":"match.save","saveId":%d}`, id), "bad_save")
}

func TestSomeoneElseTakesASavedSeat(t *testing.T) {
	h := newHub(t)
	r, ana, beto := h.playing("counter")
	ana.move(`{"add":1}`)
	ana.ok(`{"t":"match.save","name":"Una"}`)
	id := h.saves(User{ID: "2"})[0].ID
	ana.expectErr(fmt.Sprintf(`{"t":"host.loadSave","saveId":%d}`, id), "wrong_phase")
	ana.ok(`{"t":"host.reset"}`)
	beto.expectErr(fmt.Sprintf(`{"t":"host.loadSave","saveId":%d}`, id), "forbidden")
	ana.ok(fmt.Sprintf(`{"t":"host.loadSave","saveId":%d}`, id))
	caro := h.join(r, "4", "Caro")
	caro.expectErr(`{"t":"seat.take","seat":1}`, "seat_taken")
	ana.ok(`{"t":"host.freeSeat","seat":1}`)
	caro.expectErr(`{"t":"seat.take","seat":2}`, "bad_seat")
	ana.expectErr(`{"t":"host.start"}`, "bad_players")
	caro.ok(`{"t":"seat.take","seat":1}`)

	// The lobby survives a restart with whoever was sitting.
	h.restart("1.0.1")
	r = h.Get(r.id)
	if st := r.State(); st.Loaded != "Una" || seats(r) != "0Ana/rojo 1Caro/azul " {
		t.Fatalf("%+v", st)
	}
	ana, caro, beto = h.join(r, "2", "Ana"), h.join(r, "4", "Caro"), h.join(r, "3", "Beto")
	caro.ok(`{"t":"seat.leave"}`)
	if seats(r) != "0Ana/rojo 1Beto/azul " || r.State().Seats[1].UserID != "" {
		t.Fatal("the free seat goes back to its name")
	}
	caro.ok(`{"t":"seat.take","seat":1}`)
	ana.ok(`{"t":"host.start"}`)
	if got := beto.move(`{"add":1}`); got != "spectator" {
		t.Fatal(got)
	}
	if got := caro.move(`{"add":1}`); got != "ok" {
		t.Fatal(got)
	}
	h.restart("1.0.1")
	if st := h.Get(r.id).State(); st.Phase != PhasePlaying || st.SaveID == nil {
		t.Fatalf("%+v", st)
	}
}

func TestLeaveASavedGameForANewOne(t *testing.T) {
	h := newHub(t)
	r, ana, beto := h.playing("counter")
	ana.ok(`{"t":"match.save","name":"Una"}`)
	id := h.saves(User{ID: "2"})[0].ID
	ana.ok(`{"t":"host.reset"}`)
	r.Leave(beto.Client)
	ana.ok(fmt.Sprintf(`{"t":"host.loadSave","saveId":%d}`, id))
	ana.ok(`{"t":"host.chooseGame","game":"counter"}`)
	if st := r.State(); st.Loaded != "" || st.SaveID != nil || len(st.Seats) != 1 {
		t.Fatalf("%+v", st)
	}
	// If the rules change or the save is gone, the room is still usable.
	ana.ok(fmt.Sprintf(`{"t":"host.loadSave","saveId":%d}`, id))
	h.restart("1.1.0")
	if st := h.Get(r.id).State(); st.Phase != PhaseConfiguring || st.Loaded != "" || len(st.Seats) != 0 {
		t.Fatalf("%+v", st)
	}
	if h.saves(User{ID: "2"})[0].Available {
		t.Fatal("other rules")
	}
	if _, err := h.CreateFromSave(ctx, User{ID: "2", Name: "Ana"}, "x", id); !errors.Is(err, ErrOldSave) {
		t.Fatal(err)
	}
}

func TestSaveWithARemovedPlayer(t *testing.T) {
	h := newHub(t)
	r := h.open("2", "Ana", "leave")
	ana, beto, caro := h.join(r, "2", "Ana"), h.join(r, "3", "Beto"), h.join(r, "4", "Caro")
	ana.do(`{"t":"seat.take","seat":0}`)
	beto.do(`{"t":"seat.take","seat":1}`)
	caro.do(`{"t":"seat.take","seat":2}`)
	ana.ok(`{"t":"host.start"}`)
	r.Leave(beto.Client)
	ana.ok(`{"t":"host.removePlayer","playerId":"p2"}`)
	ana.ok(`{"t":"match.save","name":"Una"}`)
	s := h.saves(User{ID: "3"})[0]
	if s.Mine || len(s.Players) != 2 {
		t.Fatalf("%+v", s)
	}
	r2, err := h.CreateFromSave(ctx, User{ID: "4", Name: "Caro"}, "x", s.ID)
	if err != nil {
		t.Fatal(err)
	}
	caro = h.join(r2, "4", "Caro")
	h.join(r2, "3", "Beto").expectErr(`{"t":"seat.take","seat":1}`, "bad_seat")
	caro.ok(`{"t":"host.start"}`)
	if st := r2.State(); st.Phase != PhasePlaying || !st.Seats[1].Left {
		t.Fatalf("%+v", st)
	}
	var n int64
	h.DB.Model(&db.Match{}).Count(&n)
	if n != 2 {
		t.Fatal(n)
	}
}
