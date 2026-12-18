-- Phase 12: a longer description for checklist items (the item text stays a short title).
ALTER TABLE check_items ADD COLUMN description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 5000);
