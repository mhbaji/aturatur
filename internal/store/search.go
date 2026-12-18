package store

import (
	"context"
	"errors"
	"strconv"

	"aturatur/internal/textutil"
)

var ErrInvalidSetting = errors.New("invalid setting")

const (
	maxSearchLen   = 100
	maxSearchHits  = 50
	snippetRadius  = 40
	settingTheme   = "theme"
	settingLastBrd = "last_board_id"
)

// SearchHit is one card matching a search.
type SearchHit struct {
	CardID    int64  `json:"card_id"`
	Title     string `json:"title"`
	ListID    int64  `json:"list_id"`
	ListTitle string `json:"list_title"`
	Snippet   string `json:"snippet"` // text around the match in the description, or ""
}

// SearchCards finds active cards of a board whose title, description or
// checklist items contain q (case-insensitive for ASCII; % and _ are literal).
// Title matches come first, then board order.
func (s *Store) SearchCards(ctx context.Context, boardID int64, q string) ([]SearchHit, error) {
	hits := []SearchHit{}
	if len([]rune(q)) > maxSearchLen {
		return hits, ErrInvalidTitle
	}
	if q == "" {
		return hits, nil
	}
	pat := "%" + textutil.EscapeLike(q) + "%"
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.title, c.description, l.id, l.title
		   FROM cards c JOIN lists l ON l.id = c.list_id
		  WHERE l.board_id = ? AND l.archived = 0 AND c.archived = 0
		    AND (c.title LIKE ? ESCAPE '\' OR c.description LIKE ? ESCAPE '\'
		         OR EXISTS (SELECT 1 FROM checklists k JOIN check_items i ON i.checklist_id = k.id
		                     WHERE k.card_id = c.id AND i.text LIKE ? ESCAPE '\'))
		  ORDER BY CASE WHEN c.title LIKE ? ESCAPE '\' THEN 0 ELSE 1 END, l.position, c.position
		  LIMIT ?`,
		boardID, pat, pat, pat, pat, maxSearchHits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h SearchHit
		var desc string
		if err := rows.Scan(&h.CardID, &h.Title, &desc, &h.ListID, &h.ListTitle); err != nil {
			return nil, err
		}
		h.Snippet = textutil.Snippet(desc, q, snippetRadius)
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// ---------- settings ----------

// Settings are app-wide preferences kept in the database (not in the browser,
// because the window uses a different port on every start).
type Settings struct {
	Theme       *string `json:"theme"`         // "light" | "dark" | null (follow system)
	LastBoardID *int64  `json:"last_board_id"` // board to reopen at start
}

type SettingsPatch struct {
	Theme       *string `json:"theme"`
	LastBoardID *int64  `json:"last_board_id"`
}

func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	var out Settings
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		switch k {
		case settingTheme:
			out.Theme = &v
		case settingLastBrd:
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				out.LastBoardID = &n
			}
		}
	}
	return out, rows.Err()
}

func (s *Store) UpdateSettings(ctx context.Context, p SettingsPatch) (Settings, error) {
	if p.Theme != nil && *p.Theme != "light" && *p.Theme != "dark" {
		return Settings{}, ErrInvalidSetting
	}
	if p.LastBoardID != nil && *p.LastBoardID <= 0 {
		return Settings{}, ErrInvalidSetting
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	upsert := func(key, value string) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO settings (key, value) VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
		return err
	}
	if p.Theme != nil {
		if err := upsert(settingTheme, *p.Theme); err != nil {
			return Settings{}, err
		}
	}
	if p.LastBoardID != nil {
		if err := upsert(settingLastBrd, strconv.FormatInt(*p.LastBoardID, 10)); err != nil {
			return Settings{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx)
}
