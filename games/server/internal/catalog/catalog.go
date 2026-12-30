// Package catalog loads the games that ship with the repo. There is no
// installer: adding a game means adding a folder to games/catalog and building.
package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/calli97/DumbassFriendFlix/games/server/internal/game"
	"github.com/calli97/DumbassFriendFlix/games/server/internal/gameengine"
)

// HostAPI is the version of the game <-> host contract this service speaks.
const HostAPI = "1"

// Catalog holds the games available, by manifest id.
type Catalog struct {
	games map[string]*game.Package
}

// New builds a catalog from already loaded packages.
func New(pkgs ...*game.Package) *Catalog {
	c := &Catalog{games: map[string]*game.Package{}}
	for _, p := range pkgs {
		c.games[p.Manifest.ID] = p
	}
	return c
}

// Load reads dir/*/dist. A broken game is logged and skipped, so that it does
// not take the others down.
func Load(dir string, logger *slog.Logger) (*Catalog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	c := New()
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p, err := loadPackage(filepath.Join(dir, e.Name(), "dist"))
		if err == nil && c.games[p.Manifest.ID] != nil {
			err = fmt.Errorf("another game already uses the id %q", p.Manifest.ID)
		}
		if err != nil {
			logger.Error("game skipped", "folder", e.Name(), "err", err)
			continue
		}
		c.games[p.Manifest.ID] = p
		logger.Info("game loaded", "id", p.Manifest.ID, "version", p.Manifest.Version)
	}
	return c, nil
}

func loadPackage(dir string) (*game.Package, error) {
	b, err := os.ReadFile(filepath.Join(dir, "boardgame.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("it is not built (run npm run games:build)")
	}
	if err != nil {
		return nil, err
	}
	p := &game.Package{Dir: dir}
	if err := json.Unmarshal(b, &p.Manifest); err != nil {
		return nil, fmt.Errorf("boardgame.json: %w", err)
	}
	if errs := p.Manifest.Validate(HostAPI); len(errs) > 0 {
		return nil, fmt.Errorf("boardgame.json: %s", strings.Join(errs, "; "))
	}
	if p.Logic, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.Manifest.Logic))); err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p.Manifest.Client))); err != nil {
		return nil, err
	}
	if _, err := gameengine.NewRuntime(p.Logic, gameengine.Options{}); err != nil {
		return nil, err
	}
	return p, nil
}

// Get returns a game, or nil.
func (c *Catalog) Get(id string) *game.Package { return c.games[id] }

// List returns the games sorted by name.
func (c *Catalog) List() []*game.Package {
	out := make([]*game.Package, 0, len(c.games))
	for _, p := range c.games {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifest.Name < out[j].Manifest.Name })
	return out
}

// CanContinue says whether a match started with version saved can go on with
// version now. The saved state belongs to the rules that wrote it, so only a
// patch release may take over: bump the minor version when the rules change.
func CanContinue(saved, now string) bool {
	return semver.IsValid("v"+saved) && semver.MajorMinor("v"+saved) == semver.MajorMinor("v"+now)
}
