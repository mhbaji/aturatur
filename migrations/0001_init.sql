-- AturAtur initial schema. Positions are REAL (fractional indexing) so that
-- moving a card only updates one row.

CREATE TABLE boards (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    title      TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    position   REAL    NOT NULL DEFAULT 0,
    archived   INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE lists (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id  INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    title     TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    position  REAL    NOT NULL,
    wip_limit INTEGER CHECK (wip_limit IS NULL OR wip_limit > 0),
    archived  INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1))
);
CREATE INDEX idx_lists_board ON lists (board_id, position);

CREATE TABLE cards (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    list_id     INTEGER NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
    title       TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
    description TEXT    NOT NULL DEFAULT '',
    position    REAL    NOT NULL,
    due_date    TEXT,
    done        INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    archived    INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_cards_list ON cards (list_id, position);

CREATE TABLE labels (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL DEFAULT '',
    color    TEXT    NOT NULL CHECK (color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]')
);
CREATE INDEX idx_labels_board ON labels (board_id);

CREATE TABLE card_labels (
    card_id  INTEGER NOT NULL REFERENCES cards (id)  ON DELETE CASCADE,
    label_id INTEGER NOT NULL REFERENCES labels (id) ON DELETE CASCADE,
    PRIMARY KEY (card_id, label_id)
);

CREATE TABLE checklists (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    card_id  INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    title    TEXT    NOT NULL DEFAULT '',
    position REAL    NOT NULL
);
CREATE INDEX idx_checklists_card ON checklists (card_id, position);

CREATE TABLE check_items (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    checklist_id INTEGER NOT NULL REFERENCES checklists (id) ON DELETE CASCADE,
    text         TEXT    NOT NULL CHECK (length(text) BETWEEN 1 AND 500),
    done         INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    position     REAL    NOT NULL
);
CREATE INDEX idx_check_items_list ON check_items (checklist_id, position);

-- Optional feature (phase 3b): file attachments, max 20 MB each, stored on disk.
CREATE TABLE attachments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    card_id     INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    filename    TEXT    NOT NULL,
    stored_name TEXT    NOT NULL UNIQUE,
    mime        TEXT    NOT NULL DEFAULT 'application/octet-stream',
    size        INTEGER NOT NULL CHECK (size BETWEEN 0 AND 20971520),
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_attachments_card ON attachments (card_id);

-- Key/value app settings, e.g. last_board_id, theme.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
