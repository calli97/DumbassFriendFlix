// Package httpapi is the HTTP API of the games service. Only the platform's
// server talks to it: every request carries the shared secret and, in headers,
// the user the platform has already authenticated.
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/room"
)

// Headers set by the platform (server/src/modules/games).
const (
	HeaderSecret    = "X-Games-Secret"
	HeaderUserID    = "X-Games-User-Id"
	HeaderUserName  = "X-Games-User-Name" // URL-encoded
	HeaderUserAdmin = "X-Games-User-Admin"
)

// gameCSP confines the page of a game: opaque origin (no access to the
// platform's session) and no network beyond loading its own files. 'self' means
// nothing in an opaque origin and the public address is not known here, hence
// the schemes.
const gameCSP = "default-src 'none'; script-src http: https:; style-src http: https: 'unsafe-inline'; " +
	"img-src http: https: data: blob:; font-src http: https: data:; media-src http: https: data: blob:; " +
	"connect-src 'none'; base-uri 'none'; form-action 'none'; sandbox allow-scripts"

type api struct {
	hub    *room.Hub
	cat    *catalog.Catalog
	secret string
	log    *slog.Logger
}

// New returns the handler of the service.
func New(hub *room.Hub, cat *catalog.Catalog, secret string, logger *slog.Logger) http.Handler {
	a := &api{hub, cat, secret, logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog", a.catalog)
	mux.HandleFunc("GET /rooms", a.withUser(a.listRooms))
	mux.HandleFunc("POST /rooms", a.withUser(a.createRoom))
	mux.HandleFunc("DELETE /rooms/{id}", a.withUser(a.closeRoom))
	mux.HandleFunc("GET /rooms/{id}/ws", a.withUser(a.roomSocket))
	mux.HandleFunc("GET /saves", a.withUser(a.listSaves))
	mux.HandleFunc("DELETE /saves/{id}", a.withUser(a.deleteSave))
	mux.HandleFunc("GET /play/{game}/{version}/{file...}", a.play)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(HeaderSecret)), []byte(secret)) != 1 {
			writeErr(w, http.StatusForbidden, "Forbidden")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *api) withUser(next func(http.ResponseWriter, *http.Request, room.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, err := url.QueryUnescape(r.Header.Get(HeaderUserName))
		u := room.User{ID: r.Header.Get(HeaderUserID), Name: name, Admin: r.Header.Get(HeaderUserAdmin) == "1"}
		if err != nil || u.ID == "" || u.Name == "" {
			writeErr(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		next(w, r, u)
	}
}

func (a *api) catalog(w http.ResponseWriter, _ *http.Request) {
	out := []room.GameInfo{}
	for _, p := range a.cat.List() {
		out = append(out, room.InfoOf(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) listRooms(w http.ResponseWriter, _ *http.Request, u room.User) {
	writeJSON(w, http.StatusOK, a.hub.List(u.ID))
}

func (a *api) createRoom(w http.ResponseWriter, r *http.Request, u room.User) {
	var in struct {
		Name, Game string
		Save       int64 // go on with a saved game, instead of a new one of Game
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid request")
		return
	}
	var rm *room.Room
	var err error
	if in.Save != 0 {
		rm, err = a.hub.CreateFromSave(r.Context(), u, in.Name, in.Save)
	} else {
		rm, err = a.hub.Create(r.Context(), u, in.Name, in.Game)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": rm.State().ID})
}

func (a *api) closeRoom(w http.ResponseWriter, r *http.Request, u room.User) {
	err := a.hub.Close(r.Context(), r.PathValue("id"), u)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, room.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, room.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	default:
		a.log.Error("close room", "err", err)
		writeErr(w, http.StatusInternalServerError, "The room could not be closed")
	}
}

func (a *api) listSaves(w http.ResponseWriter, r *http.Request, u room.User) {
	out, err := a.hub.Saves(r.Context(), u)
	if err != nil {
		a.log.Error("list saved games", "err", err)
		writeErr(w, http.StatusInternalServerError, "The saved games could not be loaded")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) deleteSave(w http.ResponseWriter, r *http.Request, u room.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	err := a.hub.DeleteSave(r.Context(), u, id)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, room.ErrNoSave):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, room.ErrNotYourSave):
		writeErr(w, http.StatusForbidden, err.Error())
	default:
		a.log.Error("delete saved game", "err", err)
		writeErr(w, http.StatusInternalServerError, "The saved game could not be deleted")
	}
}

func (a *api) roomSocket(w http.ResponseWriter, r *http.Request, u room.User) {
	rm := a.hub.Get(r.PathValue("id"))
	if rm == nil {
		writeErr(w, http.StatusNotFound, room.ErrNotFound.Error())
		return
	}
	rm.ServeWS(w, r, u)
}

// play serves the page of a game. Any version in the URL gets the current
// files: it is only there so browsers don't mix two versions in their cache.
func (a *api) play(w http.ResponseWriter, r *http.Request) {
	p, file := a.cat.Get(r.PathValue("game")), r.PathValue("file")
	// Only the client folder: logic.js stays on the server.
	if p == nil || !game.SafePath(file) || !strings.HasPrefix(file, strings.Split(p.Manifest.Client, "/")[0]+"/") {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(p.Dir, filepath.FromSlash(file)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", gameCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Access-Control-Allow-Origin", "*") // module scripts from an opaque origin use CORS
	if strings.Contains(file, "/assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // Vite puts a hash in the name
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"statusCode": status, "message": msg})
}
