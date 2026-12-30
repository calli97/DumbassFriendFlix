// Command games is the board games service of DumbassFriendFlix. It listens on
// localhost only: browsers reach it through the platform's server.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/catalog"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/db"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/httpapi"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/room"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("games service stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	envFile := flag.String("env", "", "file to read the settings from (the platform's server/.env)")
	catalogDir := flag.String("catalog", "catalog", "folder with the games")
	dataDir := flag.String("data", "data", "folder for the database")
	flag.Parse()

	env, err := loadEnv(*envFile)
	if err != nil {
		return err
	}
	secret := env("GAMES_SECRET")
	if len(secret) < 16 {
		return errors.New("GAMES_SECRET is missing or shorter than 16 characters: set it in server/.env")
	}
	addr := "127.0.0.1:" + firstNonEmpty(env("GAMES_PORT"), "3100")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cat, err := catalog.Load(*catalogDir, logger)
	if err != nil {
		return err
	}
	g, err := db.Open(ctx, filepath.Join(*dataDir, "games.db"))
	if err != nil {
		return err
	}
	defer db.Close(g)
	hub := &room.Hub{DB: g, Engine: &gameengine.Engine{DB: g, Logger: logger}, Catalog: cat, Logger: logger}
	if err := hub.Restore(ctx); err != nil {
		return err
	}
	go func() {
		for t := time.NewTicker(10 * time.Minute); ; {
			hub.Sweep(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	srv := &http.Server{Addr: addr, Handler: httpapi.New(hub, cat, secret, logger), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("games service running", "addr", addr, "games", len(cat.List()))
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		// Every move is already saved; open sockets reconnect on their own.
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// loadEnv returns a lookup where real environment variables win over the file.
func loadEnv(path string) (func(string) string, error) {
	vals := map[string]string{}
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		for sc := bufio.NewScanner(f); sc.Scan(); {
			k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
			if !ok || strings.HasPrefix(k, "#") {
				continue
			}
			v = strings.TrimSpace(v)
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
				v = v[1 : len(v)-1]
			} else if i := strings.Index(v, " #"); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
			vals[strings.TrimSpace(k)] = v
		}
	}
	return func(k string) string { return firstNonEmpty(os.Getenv(k), vals[k]) }, nil
}
