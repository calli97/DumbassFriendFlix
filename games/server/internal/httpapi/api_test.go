package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/room"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAPI(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	logic, _ := os.ReadFile("../gameengine/testdata/counter.js")
	manifest := `{"id":"contador","name":"Contador","version":"1.0.0","hostApi":"1","players":{"min":2,"max":3},"logic":"logic.js","client":"client/index.html"}`
	write(t, dir+"/a/dist/boardgame.json", manifest)
	write(t, dir+"/a/dist/logic.js", string(logic))
	write(t, dir+"/a/dist/client/index.html", "<p>hola</p>")
	write(t, dir+"/not-built/boardgame.json", manifest)
	write(t, dir+"/broken/dist/boardgame.json", strings.Replace(manifest, "contador", "roto", 1))

	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	cat, err := catalog.Load(dir, l)
	if err != nil || len(cat.List()) != 1 {
		t.Fatalf("catalog: %v %v", cat, err)
	}
	g, err := db.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(g)
	hub := &room.Hub{DB: g, Engine: &gameengine.Engine{DB: g}, Catalog: cat, Logger: l}
	srv := httptest.NewServer(New(hub, cat, "un-secreto-largo", l))
	defer srv.Close()

	header := http.Header{HeaderSecret: {"un-secreto-largo"}, HeaderUserID: {"7"}, HeaderUserName: {"Jos%C3%A9"}}
	call := func(method, path, body string, h http.Header) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header = h
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	// Without the secret there is nothing, whoever they say they are.
	noSecret := header.Clone()
	noSecret.Set(HeaderSecret, "otro")
	noUser := header.Clone()
	noUser.Del(HeaderUserID)
	for _, x := range []struct {
		method, path, body string
		h                  http.Header
		want               int
	}{
		{"GET", "/rooms", "", noSecret, 403},
		{"GET", "/play/contador/1.0.0/client/index.html", "", noSecret, 403},
		{"GET", "/rooms", "", noUser, 401},
		{"POST", "/rooms", `{"name":"Sala","game":"otro"}`, header, 400},
		{"POST", "/rooms", `no`, header, 400},
		{"POST", "/rooms", `{"name":"Sala","save":9}`, header, 400},
		{"GET", "/saves", "", noUser, 401},
		{"GET", "/saves", "", header, 200},
		{"DELETE", "/saves/9", "", header, 404},
		{"DELETE", "/saves/nada", "", header, 404},
		{"DELETE", "/rooms/nada", "", header, 404},
		{"GET", "/rooms/nada/ws", "", header, 404},
		{"GET", "/play/contador/1.0.0/logic.js", "", header, 404},
		{"GET", "/play/contador/1.0.0/client/", "", header, 404},
		{"GET", "/play/contador/1.0.0/client/%2e%2e/logic.js", "", header, 404},
		{"GET", "/play/otro/1.0.0/client/index.html", "", header, 404},
	} {
		if got, body, _ := call(x.method, x.path, x.body, x.h); got != x.want {
			t.Errorf("%s %s: %d %s, want %d", x.method, x.path, got, body, x.want)
		}
	}
	if code, body, _ := call("GET", "/catalog", "", header); code != 200 || !strings.Contains(body, `"clientPath":"play/contador/1.0.0/client/index.html"`) {
		t.Fatalf("catalog: %d %s", code, body)
	}
	if code, body, h := call("GET", "/play/contador/1.0.0/client/index.html", "", header); code != 200 || body != "<p>hola</p>" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox allow-scripts") {
		t.Fatalf("play: %d %s %v", code, body, h)
	}
	if code, body, _ := call("POST", "/rooms", `{"name":"Sala","game":"contador"}`, header); code != 201 {
		t.Fatalf("create: %d %s", code, body)
	}
	id := hub.List("7")[0].ID
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/rooms/"+id+"/ws",
		&websocket.DialOptions{HTTPHeader: header, Subprotocols: []string{room.Subprotocol}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if _, b, err := conn.Read(ctx); err != nil || !strings.Contains(string(b), `"name":"José"`) || conn.Subprotocol() != room.Subprotocol {
		t.Fatalf("welcome: %s %v", b, err)
	}
	_, _, _ = conn.Read(ctx) // room
	if code, _, _ := call("DELETE", "/rooms/"+id, "", header); code != 204 {
		t.Fatal(code)
	}
	if _, b, err := conn.Read(ctx); err != nil || string(b) != `{"t":"closed"}` {
		t.Fatalf("closed: %s %v", b, err)
	}
}
