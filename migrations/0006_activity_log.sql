-- Phase 17: activity log. Triggers write the log, so every code path (API, duplicate, move,
-- cascade) is covered without touching each store function. A row says WHAT happened to WHICH
-- thing; the wording lives in the frontend (web/js/lang/id.js), keyed by `action`.
--   subject  the thing that changed (title or text, as it was at that moment)
--   detail   extra data, meaning depends on action; several values are joined with char(31)
--   context  title of the card the event belongs to (for item/checklist/label/... events)
-- Cascades are silent: deleting a card/list/board logs one line, not one per child, because the
-- trigger joins up to the parent, which is already gone when the child's trigger runs.
CREATE TABLE activity_log (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id         INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    card_id          INTEGER REFERENCES cards (id) ON DELETE SET NULL,
    related_board_id INTEGER REFERENCES boards (id) ON DELETE SET NULL,
    action           TEXT NOT NULL,
    subject          TEXT NOT NULL DEFAULT '',
    detail           TEXT NOT NULL DEFAULT '',
    context          TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_activity_board ON activity_log (board_id, id);
CREATE INDEX idx_activity_card  ON activity_log (card_id, id);
CREATE INDEX idx_activity_rel   ON activity_log (related_board_id, id);

-- Bulk operations (duplicate checklist, label remap on transfer) set n = 1 inside their
-- transaction and write one summary line themselves.
CREATE TABLE activity_mute (n INTEGER NOT NULL DEFAULT 0 CHECK (n IN (0, 1)));
INSERT INTO activity_mute (n) VALUES (0);

CREATE TRIGGER log_board_insert AFTER INSERT ON boards
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT NEW.id, NULL, NULL, 'board_created', NEW.title, '', '';
END;

CREATE TRIGGER log_board_rename AFTER UPDATE OF title ON boards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.title IS NOT NEW.title)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT NEW.id, NULL, NULL, 'board_renamed', NEW.title, OLD.title, '';
END;

CREATE TRIGGER log_list_insert AFTER INSERT ON lists
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT NEW.board_id, NULL, NULL, 'list_created', NEW.title, '', '' WHERE EXISTS (SELECT 1 FROM boards WHERE id = NEW.board_id);
END;

CREATE TRIGGER log_list_rename AFTER UPDATE OF title ON lists
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.title IS NOT NEW.title)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT NEW.board_id, NULL, NULL, 'list_renamed', NEW.title, OLD.title, '';
END;

CREATE TRIGGER log_list_delete AFTER DELETE ON lists
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT OLD.board_id, NULL, NULL, 'list_deleted', OLD.title, '', '' WHERE EXISTS (SELECT 1 FROM boards WHERE id = OLD.board_id);
END;

CREATE TRIGGER log_card_insert AFTER INSERT ON cards
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'card_created', NEW.title, l.title, '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_rename AFTER UPDATE OF title ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.title IS NOT NEW.title)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'card_renamed', NEW.title, OLD.title, '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_delete AFTER DELETE ON cards
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, NULL, NULL, 'card_deleted', OLD.title, l.title, '' FROM lists l WHERE l.id = OLD.list_id;
END;

CREATE TRIGGER log_card_done AFTER UPDATE OF done ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.done IS NOT NEW.done)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, CASE WHEN NEW.done = 1 THEN 'card_done' ELSE 'card_reopened' END, NEW.title, '', '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_hold AFTER UPDATE OF on_hold ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.on_hold IS NOT NEW.on_hold)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, CASE WHEN NEW.on_hold = 1 THEN 'card_hold' ELSE 'card_resume' END, NEW.title, '', '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_dates AFTER UPDATE OF start_date, due_date ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.start_date IS NOT NEW.start_date OR OLD.due_date IS NOT NEW.due_date)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'card_dates', NEW.title, COALESCE(NEW.start_date, '') || char(31) || COALESCE(NEW.due_date, ''), '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_desc AFTER UPDATE OF description ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.description IS NOT NEW.description)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'card_description', NEW.title, '', '' FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_card_move AFTER UPDATE OF list_id ON cards
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.list_id IS NOT NEW.list_id)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT nl.board_id, c.id, CASE WHEN ol.board_id <> nl.board_id THEN ol.board_id END, CASE WHEN ol.board_id <> nl.board_id THEN 'card_transferred' ELSE 'card_moved' END, NEW.title, CASE WHEN ol.board_id <> nl.board_id THEN (SELECT title FROM boards WHERE id = ol.board_id) || char(31) || ol.title || char(31) || (SELECT title FROM boards WHERE id = nl.board_id) || char(31) || nl.title ELSE ol.title || char(31) || nl.title END, '' FROM cards c JOIN lists nl ON nl.id = NEW.list_id JOIN lists ol ON ol.id = OLD.list_id WHERE c.id = NEW.id;
END;

CREATE TRIGGER log_label_add AFTER INSERT ON card_labels
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'label_added', COALESCE(NULLIF(b.name, ''), b.color), '', c.title FROM cards c JOIN lists l ON l.id = c.list_id JOIN labels b ON b.id = NEW.label_id WHERE c.id = NEW.card_id;
END;

CREATE TRIGGER log_label_remove AFTER DELETE ON card_labels
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'label_removed', COALESCE(NULLIF(b.name, ''), b.color), '', c.title FROM cards c JOIN lists l ON l.id = c.list_id JOIN labels b ON b.id = OLD.label_id WHERE c.id = OLD.card_id;
END;

CREATE TRIGGER log_checklist_insert AFTER INSERT ON checklists
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'checklist_created', NEW.title, '', c.title FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.card_id;
END;

CREATE TRIGGER log_checklist_rename AFTER UPDATE OF title ON checklists
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.title IS NOT NEW.title)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'checklist_renamed', NEW.title, OLD.title, c.title FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.card_id;
END;

CREATE TRIGGER log_checklist_delete AFTER DELETE ON checklists
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'checklist_deleted', OLD.title, '', c.title FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = OLD.card_id;
END;

CREATE TRIGGER log_item_insert AFTER INSERT ON check_items
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_created', NEW.text, k.title, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_text AFTER UPDATE OF text ON check_items
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.text IS NOT NEW.text)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_renamed', NEW.text, OLD.text, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_done AFTER UPDATE OF done ON check_items
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.done IS NOT NEW.done)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, CASE WHEN NEW.done = 1 THEN 'item_done' ELSE 'item_reopened' END, NEW.text, k.title, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_dates AFTER UPDATE OF start_date, due_date ON check_items
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.start_date IS NOT NEW.start_date OR OLD.due_date IS NOT NEW.due_date)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_dates', NEW.text, COALESCE(NEW.start_date, '') || char(31) || COALESCE(NEW.due_date, ''), c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_desc AFTER UPDATE OF description ON check_items
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.description IS NOT NEW.description)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_description', NEW.text, k.title, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_move AFTER UPDATE OF checklist_id ON check_items
WHEN (SELECT n FROM activity_mute) = 0 AND (OLD.checklist_id IS NOT NEW.checklist_id)
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_moved', NEW.text, (SELECT title FROM checklists WHERE id = OLD.checklist_id) || char(31) || k.title, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.id;
END;

CREATE TRIGGER log_item_delete AFTER DELETE ON check_items
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'item_deleted', OLD.text, k.title, c.title FROM checklists k JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE k.id = OLD.checklist_id;
END;

CREATE TRIGGER log_link_add AFTER INSERT ON item_links
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'link_added', NEW.title, i.text, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = NEW.item_id;
END;

CREATE TRIGGER log_link_remove AFTER DELETE ON item_links
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'link_removed', OLD.title, i.text, c.title FROM check_items i JOIN checklists k ON k.id = i.checklist_id JOIN cards c ON c.id = k.card_id JOIN lists l ON l.id = c.list_id WHERE i.id = OLD.item_id;
END;

CREATE TRIGGER log_attach_add AFTER INSERT ON attachments
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'attachment_added', NEW.title, NEW.kind, c.title FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = NEW.card_id;
END;

CREATE TRIGGER log_attach_remove AFTER DELETE ON attachments
WHEN (SELECT n FROM activity_mute) = 0
BEGIN
  INSERT INTO activity_log (board_id, card_id, related_board_id, action, subject, detail, context)
  SELECT l.board_id, c.id, NULL, 'attachment_removed', OLD.title, OLD.kind, c.title FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = OLD.card_id;
END;
