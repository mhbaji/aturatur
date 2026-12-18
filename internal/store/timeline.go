package store

import (
	"context"
	"time"
)

// Limits for the dashboard timeline window.
const (
	MaxTimelineDays  = 400 // widest window a caller may ask for
	MaxTimelineCards = 300 // cards returned per window; Truncated tells when more exist
)

// TimelineItem is a checklist item with at least one date inside the window.
type TimelineItem struct {
	ID        int64   `json:"id"`
	Text      string  `json:"text"`
	StartDate *string `json:"start_date"`
	DueDate   *string `json:"due_date"`
	Status    string  `json:"status"`
}

// TimelineCard is one row of the timeline: a card whose schedule, or whose
// items' schedule, overlaps the window.
type TimelineCard struct {
	ID         int64          `json:"id"`
	Title      string         `json:"title"`
	StartDate  *string        `json:"start_date"`
	DueDate    *string        `json:"due_date"`
	Status     string         `json:"status"`
	BoardID    int64          `json:"board_id"`
	BoardTitle string         `json:"board_title"`
	ListTitle  string         `json:"list_title"`
	Items      []TimelineItem `json:"items"`
}

// Timeline is the data behind the dashboard timeline for one date window.
type Timeline struct {
	From        string         `json:"from"`
	To          string         `json:"to"`
	Cards       []TimelineCard `json:"cards"`
	Unscheduled int64          `json:"unscheduled"` // open cards with no dates, on the card or on any item
	Truncated   bool           `json:"truncated"`
}

// Overlap of a [lo, hi] range with the window [?1, ?2]. A date range runs from
// its start (or due date, if there is no start) to its due date. An unfinished
// range with a start but no due date is open-ended; a finished one ends where
// it started.
const (
	cardRange = `COALESCE(c.start_date, c.due_date) <= ?2
	  AND COALESCE(c.due_date, CASE WHEN c.done = 1 THEN c.start_date END, '9999-12-31') >= ?1`
	itemRange = `COALESCE(i.start_date, i.due_date) <= ?2
	  AND COALESCE(i.due_date, CASE WHEN i.done = 1 THEN i.start_date END, '9999-12-31') >= ?1`
)

// Timeline returns the cards and items scheduled within [from, to] (inclusive).
func (s *Store) Timeline(ctx context.Context, from, to string) (Timeline, error) {
	out := Timeline{From: from, To: to, Cards: []TimelineCard{}}
	f, err := time.Parse(dateLayout, from)
	if err != nil {
		return out, ErrInvalidDate
	}
	e, err := time.Parse(dateLayout, to)
	if err != nil {
		return out, ErrInvalidDate
	}
	if e.Before(f) || e.Sub(f) > time.Duration(MaxTimelineDays)*24*time.Hour {
		return out, ErrInvalidDateRange
	}
	today := Today()

	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.title, c.start_date, c.due_date, c.done, c.on_hold, b.id, b.title, l.title
		   FROM cards c JOIN lists l ON l.id = c.list_id JOIN boards b ON b.id = l.board_id
		  WHERE `+visibleCards+`
		    AND ((c.start_date IS NOT NULL OR c.due_date IS NOT NULL) AND `+cardRange+`
		         OR EXISTS (SELECT 1 FROM check_items i JOIN checklists k ON k.id = i.checklist_id
		                     WHERE k.card_id = c.id AND `+itemRange+`))
		  ORDER BY COALESCE(c.start_date, c.due_date, '9999-12-31'), c.id
		  LIMIT ?3`, from, to, MaxTimelineCards+1)
	if err != nil {
		return out, err
	}
	hold := map[int64]bool{}
	done := map[int64]bool{}
	byID := map[int64]int{}
	for rows.Next() {
		var c TimelineCard
		var isDone, isHold bool
		if err := rows.Scan(&c.ID, &c.Title, &c.StartDate, &c.DueDate, &isDone, &isHold,
			&c.BoardID, &c.BoardTitle, &c.ListTitle); err != nil {
			rows.Close()
			return out, err
		}
		if len(out.Cards) == MaxTimelineCards {
			out.Truncated = true
			break
		}
		c.Status = statusOf(isDone, isHold, c.StartDate, today)
		c.Items = []TimelineItem{}
		hold[c.ID], done[c.ID] = isHold, isDone
		byID[c.ID] = len(out.Cards)
		out.Cards = append(out.Cards, c)
	}
	err = rows.Err()
	rows.Close() // single connection: close before the next query
	if err != nil {
		return out, err
	}

	if len(out.Cards) > 0 {
		rows, err = s.db.QueryContext(ctx,
			`SELECT k.card_id, i.id, i.text, i.start_date, i.due_date, i.done
			   FROM check_items i JOIN checklists k ON k.id = i.checklist_id
			   JOIN cards c ON c.id = k.card_id
			   JOIN lists l ON l.id = c.list_id JOIN boards b ON b.id = l.board_id
			  WHERE `+visibleCards+` AND (i.start_date IS NOT NULL OR i.due_date IS NOT NULL) AND `+itemRange+`
			  ORDER BY COALESCE(i.start_date, i.due_date), i.id`, from, to)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var cardID int64
			var it TimelineItem
			var isDone bool
			if err := rows.Scan(&cardID, &it.ID, &it.Text, &it.StartDate, &it.DueDate, &isDone); err != nil {
				rows.Close()
				return out, err
			}
			idx, ok := byID[cardID]
			if !ok {
				continue // card cut off by the limit
			}
			it.Status = statusOf(isDone, hold[cardID] && !done[cardID], it.StartDate, today)
			out.Cards[idx].Items = append(out.Cards[idx].Items, it)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}

	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cards c JOIN lists l ON l.id = c.list_id JOIN boards b ON b.id = l.board_id
		  WHERE `+visibleCards+` AND c.done = 0 AND c.start_date IS NULL AND c.due_date IS NULL
		    AND NOT EXISTS (SELECT 1 FROM check_items i JOIN checklists k ON k.id = i.checklist_id
		                     WHERE k.card_id = c.id AND (i.start_date IS NOT NULL OR i.due_date IS NOT NULL))`).
		Scan(&out.Unscheduled)
	return out, err
}
