-- Rooms survive a restart. match_id is the match on the table (playing or just
-- finished); setup is the JSON of seats and options before it starts.

-- +goose Up
CREATE TABLE matches (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    game_id      TEXT     NOT NULL,
    game_version TEXT     NOT NULL,
    seed         TEXT     NOT NULL, -- hex, 32 bytes (ChaCha8)
    rng_state    BLOB     NOT NULL,
    players      TEXT     NOT NULL, -- JSON: []Player
    user_ids     TEXT     NOT NULL, -- JSON: playerID -> platform user id
    options      TEXT     NOT NULL, -- JSON
    state        TEXT     NOT NULL, -- JSON, the game's own state
    status       TEXT     NOT NULL, -- JSON: GameStatus
    seq          INTEGER  NOT NULL DEFAULT 0,
    phase        TEXT     NOT NULL CHECK (phase IN ('playing', 'over', 'aborted')),
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    finished_at  DATETIME
);

CREATE TABLE match_moves (
    match_id   INTEGER  NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq        INTEGER  NOT NULL,
    player_id  TEXT     NOT NULL,
    move       TEXT     NOT NULL, -- JSON
    created_at DATETIME NOT NULL,
    PRIMARY KEY (match_id, seq)
);

CREATE TABLE rooms (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL,
    host_id    TEXT     NOT NULL,
    host_name  TEXT     NOT NULL,
    game_id    TEXT     NOT NULL,
    setup      TEXT     NOT NULL,
    match_id   INTEGER  REFERENCES matches(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- +goose Down
DROP TABLE rooms;
DROP TABLE match_moves;
DROP TABLE matches;
