package store

import (
	"context"
	"database/sql"
)

// Activity is one line of the activity log. The triggers of migration 0006 write
// it; the wording is the frontend's job. Detail may join several values with
// the character U+001F.
type Activity struct {
	ID             int64  `json:"id"`
	BoardID        int64  `json:"board_id"`
	CardID         *int64 `json:"card_id"`
	RelatedBoardID *int64 `json:"related_board_id"`
	Action         string `json:"action"`
	Subject        string `json:"subject"`
	Detail         string `json:"detail"`
	Context        string `json:"context"`
	CreatedAt      string `json:"created_at"`
}

// ActivityPage is a newest-first slice of the log. HasMore says that older lines exist;
// pass the last ID as `before` to get them.
type ActivityPage struct {
	Items   []Activity `json:"items"`
	HasMore bool       `json:"has_more"`
}

const (
	defaultActivityLimit = 50
	maxActivityLimit     = 200
)

const activityCols = `id, board_id, card_id, related_board_id, action, subject, detail, context, created_at`

// BoardActivity lists what happened in a board: everything in it, plus cards that
// were moved in from or out to another board. before = 0 means the newest lines.
func (s *Store) BoardActivity(ctx context.Context, boardID int64, limit int, before int64) (ActivityPage, error) {
	if err := s.existsID(ctx, "boards", boardID); err != nil {
		return ActivityPage{}, err
	}
	return s.activityPage(ctx, `(board_id = ?1 OR related_board_id = ?1)`, boardID, limit, before)
}

// CardActivity lists what happened to one card and to the checklists, items,
// labels and attachments inside it, across every board it has lived in.
func (s *Store) CardActivity(ctx context.Context, cardID int64, limit int, before int64) (ActivityPage, error) {
	if err := s.existsID(ctx, "cards", cardID); err != nil {
		return ActivityPage{}, err
	}
	return s.activityPage(ctx, `card_id = ?1`, cardID, limit, before)
}

func (s *Store) existsID(ctx context.Context, table string, id int64) error {
	var one int
	return notFoundIfNoRows(s.db.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ?`, id).Scan(&one))
}

func (s *Store) activityPage(ctx context.Context, where string, id int64, limit int, before int64) (ActivityPage, error) {
	if limit <= 0 {
		limit = defaultActivityLimit
	}
	if limit > maxActivityLimit {
		limit = maxActivityLimit
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+activityCols+` FROM activity_log
		  WHERE `+where+` AND (?2 = 0 OR id < ?2)
		  ORDER BY id DESC LIMIT ?3`, id, before, limit+1)
	if err != nil {
		return ActivityPage{}, err
	}
	defer rows.Close()
	page := ActivityPage{Items: []Activity{}}
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.BoardID, &a.CardID, &a.RelatedBoardID, &a.Action, &a.Subject, &a.Detail, &a.Context, &a.CreatedAt); err != nil {
			return ActivityPage{}, err
		}
		page.Items = append(page.Items, a)
	}
	if err := rows.Err(); err != nil {
		return ActivityPage{}, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.HasMore = true
	}
	return page, nil
}

// muteLog switches the log triggers off (on = true) or on again inside tx. Bulk
// operations use it and then write one summary line, so that duplicating a
// checklist of 100 items does not add 100 lines. The flag is part of the
// transaction, so a rollback restores it.
func muteLog(ctx context.Context, tx *sql.Tx, on bool) error {
	n := 0
	if on {
		n = 1
	}
	_, err := tx.ExecContext(ctx, `UPDATE activity_mute SET n = ?`, n)
	return err
}
