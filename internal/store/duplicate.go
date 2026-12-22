package store

import (
	"context"
	"database/sql"
	"strconv"

	"aturatur/internal/position"
)

// DuplicateItem copies an item right below the original. The copy keeps the
// text and description; it is never done and has no dates, so the same work is
// not counted twice on the dashboard or the timeline.
func (s *Store) DuplicateItem(ctx context.Context, id int64) (CheckItem, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckItem{}, err
	}
	defer tx.Rollback()

	var checklistID int64
	var text, desc string
	if err := tx.QueryRowContext(ctx,
		`SELECT checklist_id, text, description FROM check_items WHERE id = ?`, id).
		Scan(&checklistID, &text, &desc); err != nil {
		return CheckItem{}, notFoundIfNoRows(err)
	}
	pos, err := placeBetween(ctx, tx, "check_items", "checklist_id", checklistID, 0, &id, nil)
	if err != nil {
		return CheckItem{}, err
	}
	it, err := scanItem(tx.QueryRowContext(ctx,
		`INSERT INTO check_items (checklist_id, text, description, position)
		 VALUES (?, ?, ?, ?) RETURNING `+itemCols, checklistID, text, desc, pos))
	if err != nil {
		return CheckItem{}, err
	}
	if it.Links, err = copyLinks(ctx, tx, id, it.ID); err != nil {
		return CheckItem{}, err
	}
	return it, tx.Commit()
}

// DuplicateChecklist copies a checklist and all its items right below the
// original, in one transaction. title is the new checklist's name; nil keeps
// the original name. Items follow the same rules as DuplicateItem.
func (s *Store) DuplicateChecklist(ctx context.Context, id int64, title *string) (Checklist, error) {
	var newTitle *string
	if title != nil {
		t, err := cleanTitle(*title, maxChecklistName)
		if err != nil {
			return Checklist{}, err
		}
		newTitle = &t
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Checklist{}, err
	}
	defer tx.Rollback()

	var cardID int64
	var origTitle string
	if err := tx.QueryRowContext(ctx, `SELECT card_id, title FROM checklists WHERE id = ?`, id).
		Scan(&cardID, &origTitle); err != nil {
		return Checklist{}, notFoundIfNoRows(err)
	}
	name := origTitle
	if newTitle != nil {
		name = *newTitle
	}

	// read the source items completely before writing (one connection)
	type src struct {
		id         int64
		text, desc string
	}
	var srcs []src
	rows, err := tx.QueryContext(ctx,
		`SELECT id, text, description FROM check_items WHERE checklist_id = ? ORDER BY position, id`, id)
	if err != nil {
		return Checklist{}, err
	}
	for rows.Next() {
		var s src
		if err := rows.Scan(&s.id, &s.text, &s.desc); err != nil {
			rows.Close()
			return Checklist{}, err
		}
		srcs = append(srcs, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Checklist{}, err
	}

	pos, err := placeBetween(ctx, tx, "checklists", "card_id", cardID, 0, &id, nil)
	if err != nil {
		return Checklist{}, err
	}
	// one summary line instead of one line per copied item and link
	if err := muteLog(ctx, tx, true); err != nil {
		return Checklist{}, err
	}
	k := Checklist{Items: []CheckItem{}}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO checklists (card_id, title, position) VALUES (?, ?, ?)
		 RETURNING id, card_id, title, position`, cardID, name, pos).
		Scan(&k.ID, &k.CardID, &k.Title, &k.Position); err != nil {
		return Checklist{}, err
	}
	for i, s := range srcs {
		it, err := scanItem(tx.QueryRowContext(ctx,
			`INSERT INTO check_items (checklist_id, text, description, position)
			 VALUES (?, ?, ?, ?) RETURNING `+itemCols, k.ID, s.text, s.desc, float64(i+1)*position.Step))
		if err != nil {
			return Checklist{}, err
		}
		if it.Links, err = copyLinks(ctx, tx, s.id, it.ID); err != nil {
			return Checklist{}, err
		}
		k.Items = append(k.Items, it)
	}
	if err := muteLog(ctx, tx, false); err != nil {
		return Checklist{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO activity_log (board_id, card_id, action, subject, detail, context)
		 SELECT l.board_id, c.id, 'checklist_duplicated', ?, ?, c.title
		   FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = ?`,
		k.Title, origTitle+"\x1f"+strconv.Itoa(len(k.Items)), cardID); err != nil {
		return Checklist{}, err
	}
	return k, tx.Commit()
}

// copyLinks copies every link of item from to item to and returns the new rows.
// The source rows are read completely first because the connection is single.
func copyLinks(ctx context.Context, tx *sql.Tx, from, to int64) ([]ItemLink, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind, target, title FROM item_links WHERE item_id = ? ORDER BY id`, from)
	if err != nil {
		return nil, err
	}
	var src []ItemLink
	for rows.Next() {
		var l ItemLink
		if err := rows.Scan(&l.Kind, &l.Target, &l.Title); err != nil {
			rows.Close()
			return nil, err
		}
		src = append(src, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []ItemLink{}
	for _, l := range src {
		n, err := scanItemLink(tx.QueryRowContext(ctx,
			`INSERT INTO item_links (item_id, kind, target, title) VALUES (?, ?, ?, ?) RETURNING `+itemLinkCols,
			to, l.Kind, l.Target, l.Title))
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}
