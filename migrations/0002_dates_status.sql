-- Phase 5: planned start/due dates, automatic completion time and "on hold" flag.
-- Dates are plain 'YYYY-MM-DD' (no time of day); done_at is a UTC timestamp set by the app.

ALTER TABLE cards ADD COLUMN start_date TEXT;
ALTER TABLE cards ADD COLUMN done_at    TEXT;
ALTER TABLE cards ADD COLUMN on_hold    INTEGER NOT NULL DEFAULT 0 CHECK (on_hold IN (0, 1));

ALTER TABLE check_items ADD COLUMN start_date TEXT;
ALTER TABLE check_items ADD COLUMN due_date   TEXT;
ALTER TABLE check_items ADD COLUMN done_at    TEXT;

-- Cards that were already done get a completion time so history stays consistent.
UPDATE cards SET done_at = updated_at WHERE done = 1;

CREATE INDEX idx_cards_due ON cards (due_date) WHERE archived = 0;
CREATE INDEX idx_items_due ON check_items (due_date);
