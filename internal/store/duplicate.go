package store

import (
	"context"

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
	type src struct{ text, desc string }
	var srcs []src
	rows, err := tx.QueryContext(ctx,
		`SELECT text, description FROM check_items WHERE checklist_id = ? ORDER BY position, id`, id)
	if err != nil {
		return Checklist{}, err
	}
	for rows.Next() {
		var s src
		if err := rows.Scan(&s.text, &s.desc); err != nil {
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
		k.Items = append(k.Items, it)
	}
	return k, tx.Commit()
}
