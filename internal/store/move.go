package store

import (
	"context"
	"database/sql"
	"errors"

	"aturatur/internal/position"
)

var (
	// ErrInvalidMove: a neighbour does not exist in the target, is the moved item
	// itself, or the neighbours are in the wrong order.
	ErrInvalidMove = errors.New("invalid move")
	// ErrTargetNotFound: the destination list (for a card move) does not exist.
	ErrTargetNotFound = errors.New("target not found")
)

// MoveCardInput places a card in ListID. AfterID is the card that will sit directly
// above it and BeforeID the card directly below it; either or both may be nil.
// With neither, the card goes to the end of the list.
type MoveCardInput struct {
	ListID   int64  `json:"list_id"`
	AfterID  *int64 `json:"after_id"`
	BeforeID *int64 `json:"before_id"`
}

// MoveListInput places a list inside its own board, same meaning as MoveCardInput.
type MoveListInput struct {
	AfterID  *int64 `json:"after_id"`
	BeforeID *int64 `json:"before_id"`
}

func (s *Store) MoveCard(ctx context.Context, id int64, in MoveCardInput) (Card, error) {
	if in.ListID <= 0 {
		return Card{}, ErrInvalidMove
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Card{}, err
	}
	defer tx.Rollback()

	if err := exists(ctx, tx, "cards", id); err != nil {
		return Card{}, err
	}
	if err := exists(ctx, tx, "lists", in.ListID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Card{}, ErrTargetNotFound
		}
		return Card{}, err
	}
	// Labels belong to a board, so cards may only move between lists of the same board.
	var fromBoard, toBoard int64
	if err := tx.QueryRowContext(ctx,
		`SELECT l.board_id FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = ?`, id).Scan(&fromBoard); err != nil {
		return Card{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, in.ListID).Scan(&toBoard); err != nil {
		return Card{}, err
	}
	if fromBoard != toBoard {
		return Card{}, ErrInvalidMove
	}
	pos, err := placeBetween(ctx, tx, "cards", "list_id", in.ListID, id, in.AfterID, in.BeforeID)
	if err != nil {
		return Card{}, err
	}
	c, err := scanCard(tx.QueryRowContext(ctx,
		`UPDATE cards SET list_id = ?, position = ?, updated_at = `+nowSQL+`
		  WHERE id = ? RETURNING `+cardCols, in.ListID, pos, id))
	if err != nil {
		return Card{}, err
	}
	return c, tx.Commit()
}

func (s *Store) MoveList(ctx context.Context, id int64, in MoveListInput) (List, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return List{}, err
	}
	defer tx.Rollback()

	var boardID int64
	if err := tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, id).Scan(&boardID); err != nil {
		return List{}, notFoundIfNoRows(err)
	}
	pos, err := placeBetween(ctx, tx, "lists", "board_id", boardID, id, in.AfterID, in.BeforeID)
	if err != nil {
		return List{}, err
	}
	l, err := scanList(tx.QueryRowContext(ctx,
		`UPDATE lists SET position = ? WHERE id = ? RETURNING `+listCols, pos, id))
	if err != nil {
		return List{}, err
	}
	return l, tx.Commit()
}

// placeBetween computes the new position for movingID among the rows of
// table where scopeCol = scopeID. table and scopeCol are constants from this
// package, never user input.
func placeBetween(ctx context.Context, tx *sql.Tx, table, scopeCol string,
	scopeID, movingID int64, afterID, beforeID *int64) (float64, error) {

	// Two passes at most: the second runs only after a rebalance.
	for attempt := 0; attempt < 2; attempt++ {
		prev, next, err := neighbours(ctx, tx, table, scopeCol, scopeID, movingID, afterID, beforeID)
		if err != nil {
			return 0, err
		}
		if position.NeedsRebalance(prev, next) {
			if err := rebalance(ctx, tx, table, scopeCol, scopeID); err != nil {
				return 0, err
			}
			continue
		}
		return position.Between(prev, next), nil
	}
	return 0, ErrInvalidMove
}

// neighbours finds the positions just before and just after the target slot.
// The moved row itself is always ignored.
func neighbours(ctx context.Context, tx *sql.Tx, table, scopeCol string,
	scopeID, movingID int64, afterID, beforeID *int64) (prev, next *float64, err error) {

	posOf := func(id int64) (float64, error) {
		var p float64
		e := tx.QueryRowContext(ctx,
			`SELECT position FROM `+table+` WHERE id = ? AND `+scopeCol+` = ? AND id <> ?`,
			id, scopeID, movingID).Scan(&p)
		if errors.Is(e, sql.ErrNoRows) {
			return 0, ErrInvalidMove
		}
		return p, e
	}
	// nullable aggregate over the siblings, excluding the moved row
	agg := func(query string, args ...any) (*float64, error) {
		var v sql.NullFloat64
		if e := tx.QueryRowContext(ctx, query, args...).Scan(&v); e != nil {
			return nil, e
		}
		if !v.Valid {
			return nil, nil
		}
		return &v.Float64, nil
	}

	switch {
	case afterID != nil && beforeID != nil:
		p, e := posOf(*afterID)
		if e != nil {
			return nil, nil, e
		}
		n, e := posOf(*beforeID)
		if e != nil {
			return nil, nil, e
		}
		if p >= n {
			return nil, nil, ErrInvalidMove
		}
		return &p, &n, nil

	case afterID != nil:
		p, e := posOf(*afterID)
		if e != nil {
			return nil, nil, e
		}
		n, e := agg(`SELECT MIN(position) FROM `+table+
			` WHERE `+scopeCol+` = ? AND id <> ? AND position > ?`, scopeID, movingID, p)
		return &p, n, e

	case beforeID != nil:
		n, e := posOf(*beforeID)
		if e != nil {
			return nil, nil, e
		}
		p, e := agg(`SELECT MAX(position) FROM `+table+
			` WHERE `+scopeCol+` = ? AND id <> ? AND position < ?`, scopeID, movingID, n)
		return p, &n, e

	default: // append to the end
		p, e := agg(`SELECT MAX(position) FROM `+table+
			` WHERE `+scopeCol+` = ? AND id <> ?`, scopeID, movingID)
		return p, nil, e
	}
}

// rebalance renumbers all rows of a scope to 1024, 2048, ... keeping their order.
func rebalance(ctx context.Context, tx *sql.Tx, table, scopeCol string, scopeID int64) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM `+table+` WHERE `+scopeCol+` = ? ORDER BY position, id`, scopeID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close() // read everything before writing on the same connection

	for i, pos := range position.Renumber(len(ids)) {
		if _, err := tx.ExecContext(ctx,
			`UPDATE `+table+` SET position = ? WHERE id = ?`, pos, ids[i]); err != nil {
			return err
		}
	}
	return nil
}

// Where a transferred card lands in the destination list.
const (
	PlaceTop    = "top"
	PlaceBottom = "bottom"
)

// TransferCardInput moves a card to any list, in any board. Place is "top" or
// "bottom" (default "bottom").
type TransferCardInput struct {
	ListID int64  `json:"list_id"`
	Place  string `json:"place"`
}

// TransferResult reports what a transfer did besides moving the card.
type TransferResult struct {
	Card          Card `json:"card"`
	BoardChanged  bool `json:"board_changed"`
	LabelsCreated int  `json:"labels_created"` // labels that did not exist in the new board
}

// TransferCard moves a card to a list of any board. Labels belong to a board, so
// when the board changes each label is matched in the new board by name and colour
// and created there if missing. Checklists, dates and the rest travel with the card.
func (s *Store) TransferCard(ctx context.Context, id int64, in TransferCardInput) (TransferResult, error) {
	if in.ListID <= 0 || (in.Place != "" && in.Place != PlaceTop && in.Place != PlaceBottom) {
		return TransferResult{}, ErrInvalidMove
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TransferResult{}, err
	}
	defer tx.Rollback()

	var fromBoard int64
	if err := tx.QueryRowContext(ctx,
		`SELECT l.board_id FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = ?`, id).Scan(&fromBoard); err != nil {
		return TransferResult{}, notFoundIfNoRows(err)
	}
	var toBoard int64
	var listArchived bool
	if err := tx.QueryRowContext(ctx, `SELECT board_id, archived FROM lists WHERE id = ?`, in.ListID).
		Scan(&toBoard, &listArchived); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TransferResult{}, ErrTargetNotFound
		}
		return TransferResult{}, err
	}
	if listArchived {
		return TransferResult{}, ErrTargetNotFound
	}

	out := TransferResult{BoardChanged: fromBoard != toBoard}
	if out.BoardChanged {
		// the label remap deletes and re-inserts card_labels: keep that out of the log
		if err = muteLog(ctx, tx, true); err != nil {
			return TransferResult{}, err
		}
		if out.LabelsCreated, err = remapLabels(ctx, tx, id, toBoard); err != nil {
			return TransferResult{}, err
		}
		if err = muteLog(ctx, tx, false); err != nil {
			return TransferResult{}, err
		}
	}

	// Top: just above the current first card; bottom: just below the last one.
	var pos float64
	if in.Place == PlaceTop {
		err = tx.QueryRowContext(ctx,
			`SELECT COALESCE(MIN(position), ?) - ? FROM cards WHERE list_id = ? AND id <> ?`,
			positionStep, positionStep, in.ListID, id).Scan(&pos)
	} else {
		err = tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(position), 0) + ? FROM cards WHERE list_id = ? AND id <> ?`,
			positionStep, in.ListID, id).Scan(&pos)
	}
	if err != nil {
		return TransferResult{}, err
	}
	out.Card, err = scanCard(tx.QueryRowContext(ctx,
		`UPDATE cards SET list_id = ?, position = ?, updated_at = `+nowSQL+`
		  WHERE id = ? RETURNING `+cardCols, in.ListID, pos, id))
	if err != nil {
		return TransferResult{}, err
	}
	return out, tx.Commit()
}

// remapLabels replaces the card's labels with the matching labels of toBoard
// (same name and colour, colour compared without case), creating missing ones.
// It returns how many labels it had to create.
func remapLabels(ctx context.Context, tx *sql.Tx, cardID, toBoard int64) (int, error) {
	type lab struct{ name, color string }
	rows, err := tx.QueryContext(ctx,
		`SELECT l.name, l.color FROM card_labels cl JOIN labels l ON l.id = cl.label_id
		  WHERE cl.card_id = ? ORDER BY l.id`, cardID)
	if err != nil {
		return 0, err
	}
	var labs []lab
	for rows.Next() {
		var l lab
		if err := rows.Scan(&l.name, &l.color); err != nil {
			rows.Close()
			return 0, err
		}
		labs = append(labs, l)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close() // single connection: close before the next query

	if _, err := tx.ExecContext(ctx, `DELETE FROM card_labels WHERE card_id = ?`, cardID); err != nil {
		return 0, err
	}
	created := 0
	for _, l := range labs {
		var target int64
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM labels WHERE board_id = ? AND name = ? AND lower(color) = lower(?) ORDER BY id LIMIT 1`,
			toBoard, l.name, l.color).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx,
				`INSERT INTO labels (board_id, name, color) VALUES (?, ?, ?) RETURNING id`,
				toBoard, l.name, l.color).Scan(&target)
			created++
		}
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO card_labels (card_id, label_id) VALUES (?, ?)`, cardID, target); err != nil {
			return 0, err
		}
	}
	return created, nil
}

// MoveItemInput places a checklist item in ChecklistID, same meaning as
// MoveCardInput. The target must belong to the same card as the item.
type MoveItemInput struct {
	ChecklistID int64  `json:"checklist_id"`
	AfterID     *int64 `json:"after_id"`
	BeforeID    *int64 `json:"before_id"`
}

// MoveItem moves an item inside its checklist or to another checklist of the
// same card. Text, description, dates and done state are untouched.
func (s *Store) MoveItem(ctx context.Context, id int64, in MoveItemInput) (CheckItem, error) {
	if in.ChecklistID <= 0 {
		return CheckItem{}, ErrInvalidMove
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckItem{}, err
	}
	defer tx.Rollback()

	var fromCard int64
	if err := tx.QueryRowContext(ctx,
		`SELECT k.card_id FROM check_items i JOIN checklists k ON k.id = i.checklist_id WHERE i.id = ?`, id).
		Scan(&fromCard); err != nil {
		return CheckItem{}, notFoundIfNoRows(err)
	}
	var toCard int64
	if err := tx.QueryRowContext(ctx, `SELECT card_id FROM checklists WHERE id = ?`, in.ChecklistID).Scan(&toCard); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CheckItem{}, ErrTargetNotFound
		}
		return CheckItem{}, err
	}
	if fromCard != toCard {
		return CheckItem{}, ErrInvalidMove
	}
	pos, err := placeBetween(ctx, tx, "check_items", "checklist_id", in.ChecklistID, id, in.AfterID, in.BeforeID)
	if err != nil {
		return CheckItem{}, err
	}
	it, err := scanItem(tx.QueryRowContext(ctx,
		`UPDATE check_items SET checklist_id = ?, position = ? WHERE id = ? RETURNING `+itemCols,
		in.ChecklistID, pos, id))
	if err != nil {
		return CheckItem{}, err
	}
	return it, tx.Commit()
}
