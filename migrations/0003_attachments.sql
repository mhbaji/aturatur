-- Phase 7: attachments become either an uploaded file or a link.
-- SQLite cannot relax column constraints in place, so the table is rebuilt.
-- Nothing else references it. Rows from the earlier skeleton (none in practice) are kept as files.

CREATE TABLE attachments_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    card_id     INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL CHECK (kind IN ('file', 'link')),
    title       TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
    url         TEXT,
    stored_name TEXT UNIQUE,
    mime        TEXT    NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0 CHECK (size BETWEEN 0 AND 20971520),
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    CHECK (
        (kind = 'file' AND stored_name IS NOT NULL AND url IS NULL) OR
        (kind = 'link' AND url IS NOT NULL AND stored_name IS NULL)
    )
);

INSERT INTO attachments_new (id, card_id, kind, title, stored_name, mime, size, created_at)
SELECT id, card_id, 'file', filename, stored_name, mime, size, created_at FROM attachments;

DROP TABLE attachments;
ALTER TABLE attachments_new RENAME TO attachments;
CREATE INDEX idx_attachments_card ON attachments (card_id);
