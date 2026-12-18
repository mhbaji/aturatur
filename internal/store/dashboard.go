package store

import "context"

// StatusCounts is how many cards (or checklist items) are in each status.
// Items have no "on hold" state, so OnHold is always 0 for them.
type StatusCounts struct {
	NotStarted int64 `json:"not_started"`
	InProgress int64 `json:"in_progress"`
	OnHold     int64 `json:"on_hold"`
	Done       int64 `json:"done"`
	Total      int64 `json:"total"`
}

// DashboardSummary counts everything that is still on a board: cards that are
// not archived, in lists that are not archived, in boards that are not archived.
type DashboardSummary struct {
	Cards StatusCounts `json:"cards"`
	Items StatusCounts `json:"items"`
}

// Deadline is one unfinished checklist item that has a due date.
type Deadline struct {
	ItemID     int64   `json:"item_id"`
	Title      string  `json:"title"` // the item's text
	CardID     int64   `json:"card_id"`
	CardTitle  string  `json:"card_title"`
	DueDate    string  `json:"due_date"`
	Status     string  `json:"status"`
	BoardID    int64   `json:"board_id"`
	BoardTitle string  `json:"board_title"`
	ListTitle  string  `json:"list_title"`
	StartDate  *string `json:"start_date"`
}

// Deadlines lists the unfinished items closest to their due date, overdue ones
// first, at most the requested number. Cards are not listed here: their dates
// show on the timeline.
type Deadlines struct {
	Items []Deadline `json:"items"`
}

const (
	DefaultDeadlineLimit = 8
	MaxDeadlineLimit     = 50
)

// "visible" = still on a board a person can open.
const visibleCards = `c.archived = 0 AND l.archived = 0 AND b.archived = 0`

func (s *Store) DashboardSummary(ctx context.Context) (DashboardSummary, error) {
	today := Today()
	var out DashboardSummary

	err := s.db.QueryRowContext(ctx,
		`SELECT
		    COALESCE(SUM(c.done = 0 AND c.on_hold = 0 AND (c.start_date IS NULL OR c.start_date > ?1)), 0),
		    COALESCE(SUM(c.done = 0 AND c.on_hold = 0 AND c.start_date IS NOT NULL AND c.start_date <= ?1), 0),
		    COALESCE(SUM(c.done = 0 AND c.on_hold = 1), 0),
		    COALESCE(SUM(c.done = 1), 0),
		    COUNT(*)
		   FROM cards c JOIN lists l ON l.id = c.list_id JOIN boards b ON b.id = l.board_id
		  WHERE `+visibleCards, today).
		Scan(&out.Cards.NotStarted, &out.Cards.InProgress, &out.Cards.OnHold, &out.Cards.Done, &out.Cards.Total)
	if err != nil {
		return out, err
	}

	err = s.db.QueryRowContext(ctx,
		`SELECT
		    COALESCE(SUM(i.done = 0 AND (i.start_date IS NULL OR i.start_date > ?1)), 0),
		    COALESCE(SUM(i.done = 0 AND i.start_date IS NOT NULL AND i.start_date <= ?1), 0),
		    COALESCE(SUM(i.done = 1), 0),
		    COUNT(*)
		   FROM check_items i
		   JOIN checklists k ON k.id = i.checklist_id
		   JOIN cards c ON c.id = k.card_id
		   JOIN lists l ON l.id = c.list_id
		   JOIN boards b ON b.id = l.board_id
		  WHERE `+visibleCards, today).
		Scan(&out.Items.NotStarted, &out.Items.InProgress, &out.Items.Done, &out.Items.Total)
	return out, err
}

func (s *Store) Deadlines(ctx context.Context, limit int) (Deadlines, error) {
	if limit <= 0 {
		limit = DefaultDeadlineLimit
	}
	if limit > MaxDeadlineLimit {
		limit = MaxDeadlineLimit
	}
	today := Today()
	out := Deadlines{Items: []Deadline{}}

	// Items of a finished card no longer matter, so they are left out.
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.text, i.due_date, i.start_date, c.id, c.title, b.id, b.title, l.title
		   FROM check_items i
		   JOIN checklists k ON k.id = i.checklist_id
		   JOIN cards c ON c.id = k.card_id
		   JOIN lists l ON l.id = c.list_id
		   JOIN boards b ON b.id = l.board_id
		  WHERE `+visibleCards+` AND c.done = 0 AND i.done = 0 AND i.due_date IS NOT NULL
		  ORDER BY i.due_date, i.id LIMIT ?`, limit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Deadline
		if err := rows.Scan(&d.ItemID, &d.Title, &d.DueDate, &d.StartDate, &d.CardID, &d.CardTitle,
			&d.BoardID, &d.BoardTitle, &d.ListTitle); err != nil {
			return out, err
		}
		d.Status = statusOf(false, false, d.StartDate, today)
		out.Items = append(out.Items, d)
	}
	return out, rows.Err()
}
