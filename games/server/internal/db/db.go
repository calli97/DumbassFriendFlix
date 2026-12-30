// Package db opens the SQLite database of the games service and runs its
// migrations. It holds rooms and matches only: users live in the platform.
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open creates the parent folder if needed, opens path and migrates it.
func Open(ctx context.Context, path string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	g, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:  logger.Discard,
		NowFunc: func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	sqlDB, err := g.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1) // SQLite has a single writer
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, sub)
	if err == nil {
		_, err = p.Up(ctx)
	}
	if err != nil {
		_ = Close(g)
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return g, nil
}

// Close closes the connection.
func Close(g *gorm.DB) error {
	sqlDB, err := g.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Stored phases of a match.
const (
	MatchPlaying = "playing"
	MatchOver    = "over"
	MatchAborted = "aborted"
)

// Match is saved after every accepted move.
type Match struct {
	ID          int64      `gorm:"column:id;primaryKey"`
	GameID      string     `gorm:"column:game_id"`
	GameVersion string     `gorm:"column:game_version"`
	Seed        string     `gorm:"column:seed"`
	RNGState    []byte     `gorm:"column:rng_state"`
	Players     string     `gorm:"column:players"`
	UserIDs     string     `gorm:"column:user_ids"`
	Options     string     `gorm:"column:options"`
	State       string     `gorm:"column:state"`
	Status      string     `gorm:"column:status"`
	Seq         int        `gorm:"column:seq"`
	Phase       string     `gorm:"column:phase"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
	FinishedAt  *time.Time `gorm:"column:finished_at"`
}

func (Match) TableName() string { return "matches" }

// MatchMove is an accepted move.
type MatchMove struct {
	MatchID   int64     `gorm:"column:match_id;primaryKey"`
	Seq       int       `gorm:"column:seq;primaryKey"`
	PlayerID  string    `gorm:"column:player_id"`
	Move      string    `gorm:"column:move"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (MatchMove) TableName() string { return "match_moves" }

// Room is an open room.
type Room struct {
	ID        string    `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	HostID    string    `gorm:"column:host_id"`
	HostName  string    `gorm:"column:host_name"`
	GameID    string    `gorm:"column:game_id"`
	Setup     string    `gorm:"column:setup"`
	MatchID   *int64    `gorm:"column:match_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false"`
}

func (Room) TableName() string { return "rooms" }

// Snapshot is what it takes to go on with a match.
type Snapshot struct {
	GameID      string `gorm:"column:game_id"`
	GameVersion string `gorm:"column:game_version"`
	Seed        string `gorm:"column:seed"`
	RNGState    []byte `gorm:"column:rng_state"`
	Players     string `gorm:"column:players"`
	UserIDs     string `gorm:"column:user_ids"`
	Options     string `gorm:"column:options"`
	State       string `gorm:"column:state"`
	Status      string `gorm:"column:status"`
	Seq         int    `gorm:"column:seq"`
}

// Save is a saved game.
type Save struct {
	ID          int64  `gorm:"column:id;primaryKey"`
	Name        string `gorm:"column:name"`
	SavedByID   string `gorm:"column:saved_by_id"`
	SavedByName string `gorm:"column:saved_by_name"`
	Snapshot    `gorm:"embedded"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime:false"`
}

func (Save) TableName() string { return "saves" }
