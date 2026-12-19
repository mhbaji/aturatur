-- Phase 16: a checklist item can hold several links: web addresses or local file/folder paths.
-- The target is opened by the server (never taken from a request); see internal/opener.
CREATE TABLE item_links (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id    INTEGER NOT NULL REFERENCES check_items (id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK (kind IN ('url', 'path')),
    target     TEXT    NOT NULL CHECK (length(target) BETWEEN 1 AND 2000),
    title      TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    created_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_item_links_item ON item_links (item_id);
