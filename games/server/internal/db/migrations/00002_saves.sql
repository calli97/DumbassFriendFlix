-- A saved game is a copy of a match at the moment someone clicked "Save game".
-- It outlives the match and its room.

-- +goose Up
CREATE TABLE saves (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT     NOT NULL,
    saved_by_id   TEXT     NOT NULL,
    saved_by_name TEXT     NOT NULL,
    game_id       TEXT     NOT NULL,
    game_version  TEXT     NOT NULL,
    seed          TEXT     NOT NULL,
    rng_state     BLOB     NOT NULL,
    players       TEXT     NOT NULL, -- JSON: []Player
    user_ids      TEXT     NOT NULL, -- JSON: playerID -> platform user id
    options       TEXT     NOT NULL, -- JSON
    state         TEXT     NOT NULL, -- JSON, the game's own state
    status        TEXT     NOT NULL, -- JSON: GameStatus
    seq           INTEGER  NOT NULL,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

-- +goose Down
DROP TABLE saves;
