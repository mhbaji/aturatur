// Package store holds all SQL for boards, lists and cards.
// It only depends on database/sql, so it works with any registered driver.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"aturatur/internal/position"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidTitle       = errors.New("invalid title")
	ErrInvalidDescription = errors.New("invalid description")
	ErrInvalidDate        = errors.New("invalid date")
	ErrInvalidDateRange   = errors.New("start date is after due date")
	ErrInvalidColor       = errors.New("invalid color")
	ErrInvalidLabel       = errors.New("label belongs to another board")
)

const (
	positionStep   = position.Step // gap between neighbours; leaves room to insert between them
	maxBoardTitle  = 200
	maxListTitle   = 200
	maxCardTitle   = 500
	maxDescription = 20000
)

type Board struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Position  float64 `json:"position"`
	Archived  bool    `json:"archived"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type List struct {
	ID       int64   `json:"id"`
	BoardID  int64   `json:"board_id"`
	Title    string  `json:"title"`
	Position float64 `json:"position"`
	WIPLimit *int64  `json:"wip_limit"`
	Archived bool    `json:"archived"`
	Cards    []Card  `json:"cards"`
}

type Card struct {
	ID          int64   `json:"id"`
	ListID      int64   `json:"list_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Position    float64 `json:"position"`
	StartDate   *string `json:"start_date"` // "YYYY-MM-DD" or null
	DueDate     *string `json:"due_date"`   // "YYYY-MM-DD" or null
	Done        bool    `json:"done"`
	DoneAt      *string `json:"done_at"` // set automatically when Done turns on
	OnHold      bool    `json:"on_hold"`
	Status      string  `json:"status"` // derived: not_started | in_progress | done | on_hold
	Archived    bool    `json:"archived"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`

	// Filled by GetBoardFull and GetCardDetail only; empty in other responses.
	LabelIDs        []int64 `json:"label_ids"`
	ChecklistTotal  int64   `json:"checklist_total"`
	ChecklistDone   int64   `json:"checklist_done"`
	AttachmentCount int64   `json:"attachment_count"`
}

// BoardFull is a board with its active lists and their active cards.
type BoardFull struct {
	Board  Board   `json:"board"`
	Labels []Label `json:"labels"`
	Lists  []List  `json:"lists"`
}

type BoardPatch struct {
	Title    *string `json:"title"`
	Archived *bool   `json:"archived"`
}

type ListPatch struct {
	Title    *string `json:"title"`
	Archived *bool   `json:"archived"`
}

type CardPatch struct {
	Title       *string        `json:"title"`
	Description *string        `json:"description"`
	StartDate   OptionalString `json:"start_date"` // absent = keep, null = clear, "YYYY-MM-DD" = set
	DueDate     OptionalString `json:"due_date"`
	Done        *bool          `json:"done"`
	OnHold      *bool          `json:"on_hold"`
	Archived    *bool          `json:"archived"`
}

// OptionalString tells "field absent" (Set=false) from "field is null" (Set=true,
// Value=nil) from "field has a value" in a PATCH body.
type OptionalString struct {
	Set   bool
	Value *string
}

func (o *OptionalString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

const nowSQL = `strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`

func cleanTitle(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > max {
		return "", ErrInvalidTitle
	}
	return s, nil
}

// cleanTitlePtr validates an optional title; nil stays nil.
func cleanTitlePtr(p *string, max int) (*string, error) {
	if p == nil {
		return nil, nil
	}
	s, err := cleanTitle(*p, max)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func notFoundIfNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func exists(ctx context.Context, tx *sql.Tx, table string, id int64) error {
	var one int
	// table is always a constant from this package, never user input.
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ?`, id).Scan(&one)
	return notFoundIfNoRows(err)
}

// ---------- boards ----------

const boardCols = `id, title, position, archived, created_at, updated_at`

func scanBoard(row interface{ Scan(...any) error }) (Board, error) {
	var b Board
	err := row.Scan(&b.ID, &b.Title, &b.Position, &b.Archived, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

func (s *Store) ListBoards(ctx context.Context) ([]Board, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+boardCols+` FROM boards WHERE archived = 0 ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	boards := []Board{}
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			return nil, err
		}
		boards = append(boards, b)
	}
	return boards, rows.Err()
}

func (s *Store) CreateBoard(ctx context.Context, title string) (Board, error) {
	title, err := cleanTitle(title, maxBoardTitle)
	if err != nil {
		return Board{}, err
	}
	return scanBoard(s.db.QueryRowContext(ctx,
		`INSERT INTO boards (title, position)
		 VALUES (?, (SELECT COALESCE(MAX(position), 0) + ? FROM boards))
		 RETURNING `+boardCols, title, positionStep))
}

func (s *Store) GetBoardFull(ctx context.Context, id int64) (BoardFull, error) {
	var out BoardFull
	b, err := scanBoard(s.db.QueryRowContext(ctx,
		`SELECT `+boardCols+` FROM boards WHERE id = ?`, id))
	if err != nil {
		return out, notFoundIfNoRows(err)
	}
	out.Board = b
	out.Lists = []List{}
	if out.Labels, err = s.boardLabels(ctx, id); err != nil {
		return out, err
	}

	lrows, err := s.db.QueryContext(ctx,
		`SELECT id, board_id, title, position, wip_limit, archived
		   FROM lists WHERE board_id = ? AND archived = 0 ORDER BY position, id`, id)
	if err != nil {
		return out, err
	}
	for lrows.Next() {
		l := List{Cards: []Card{}}
		if err := lrows.Scan(&l.ID, &l.BoardID, &l.Title, &l.Position, &l.WIPLimit, &l.Archived); err != nil {
			lrows.Close()
			return out, err
		}
		out.Lists = append(out.Lists, l)
	}
	if err := lrows.Err(); err != nil {
		lrows.Close()
		return out, err
	}
	lrows.Close() // must be closed before the next query (single connection)

	index := make(map[int64]int, len(out.Lists))
	for i, l := range out.Lists {
		index[l.ID] = i
	}

	crows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.list_id, c.title, c.description, c.position, c.start_date, c.due_date,
		        c.done, c.done_at, c.on_hold, c.archived, c.created_at, c.updated_at
		   FROM cards c JOIN lists l ON l.id = c.list_id
		  WHERE l.board_id = ? AND l.archived = 0 AND c.archived = 0
		  ORDER BY c.position, c.id`, id)
	if err != nil {
		return out, err
	}
	for crows.Next() {
		c, err := scanCard(crows)
		if err != nil {
			crows.Close()
			return out, err
		}
		if i, ok := index[c.ListID]; ok {
			out.Lists[i].Cards = append(out.Lists[i].Cards, c)
		}
	}
	if err := crows.Err(); err != nil {
		crows.Close()
		return out, err
	}
	crows.Close() // must be closed before the next query (single connection)

	return out, s.fillCardExtras(ctx, id, &out)
}

func (s *Store) UpdateBoard(ctx context.Context, id int64, p BoardPatch) (Board, error) {
	title, err := cleanTitlePtr(p.Title, maxBoardTitle)
	if err != nil {
		return Board{}, err
	}
	b, err := scanBoard(s.db.QueryRowContext(ctx,
		`UPDATE boards
		    SET title = COALESCE(?, title), archived = COALESCE(?, archived), updated_at = `+nowSQL+`
		  WHERE id = ? RETURNING `+boardCols, title, p.Archived, id))
	return b, notFoundIfNoRows(err)
}

func (s *Store) DeleteBoard(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "boards", id)
}

// ---------- lists ----------

const listCols = `id, board_id, title, position, wip_limit, archived`

func scanList(row interface{ Scan(...any) error }) (List, error) {
	l := List{Cards: []Card{}}
	err := row.Scan(&l.ID, &l.BoardID, &l.Title, &l.Position, &l.WIPLimit, &l.Archived)
	return l, err
}

func (s *Store) CreateList(ctx context.Context, boardID int64, title string) (List, error) {
	title, err := cleanTitle(title, maxListTitle)
	if err != nil {
		return List{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return List{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "boards", boardID); err != nil {
		return List{}, err
	}
	l, err := scanList(tx.QueryRowContext(ctx,
		`INSERT INTO lists (board_id, title, position)
		 VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + ? FROM lists WHERE board_id = ?))
		 RETURNING `+listCols, boardID, title, positionStep, boardID))
	if err != nil {
		return List{}, err
	}
	return l, tx.Commit()
}

func (s *Store) UpdateList(ctx context.Context, id int64, p ListPatch) (List, error) {
	title, err := cleanTitlePtr(p.Title, maxListTitle)
	if err != nil {
		return List{}, err
	}
	l, err := scanList(s.db.QueryRowContext(ctx,
		`UPDATE lists SET title = COALESCE(?, title), archived = COALESCE(?, archived)
		  WHERE id = ? RETURNING `+listCols, title, p.Archived, id))
	return l, notFoundIfNoRows(err)
}

func (s *Store) DeleteList(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "lists", id)
}

// ---------- cards ----------

const cardCols = `id, list_id, title, description, position, start_date, due_date, done, done_at, on_hold, archived, created_at, updated_at`

func scanCard(row interface{ Scan(...any) error }) (Card, error) {
	c := Card{LabelIDs: []int64{}}
	err := row.Scan(&c.ID, &c.ListID, &c.Title, &c.Description, &c.Position,
		&c.StartDate, &c.DueDate, &c.Done, &c.DoneAt, &c.OnHold, &c.Archived, &c.CreatedAt, &c.UpdatedAt)
	c.Status = statusOf(c.Done, c.OnHold, c.StartDate, Today())
	return c, err
}

func (s *Store) CreateCard(ctx context.Context, listID int64, title string) (Card, error) {
	title, err := cleanTitle(title, maxCardTitle)
	if err != nil {
		return Card{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Card{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "lists", listID); err != nil {
		return Card{}, err
	}
	c, err := scanCard(tx.QueryRowContext(ctx,
		`INSERT INTO cards (list_id, title, position)
		 VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + ? FROM cards WHERE list_id = ?))
		 RETURNING `+cardCols, listID, title, positionStep, listID))
	if err != nil {
		return Card{}, err
	}
	return c, tx.Commit()
}

func (s *Store) UpdateCard(ctx context.Context, id int64, p CardPatch) (Card, error) {
	title, err := cleanTitlePtr(p.Title, maxCardTitle)
	if err != nil {
		return Card{}, err
	}
	if p.Description != nil && utf8.RuneCountInString(*p.Description) > maxDescription {
		return Card{}, ErrInvalidDescription
	}
	if p.StartDate.Set && p.StartDate.Value != nil && !validDate(*p.StartDate.Value) ||
		p.DueDate.Set && p.DueDate.Value != nil && !validDate(*p.DueDate.Value) {
		return Card{}, ErrInvalidDate
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Card{}, err
	}
	defer tx.Rollback()

	// The start <= due rule applies to the values the card will have after this patch.
	var curStart, curDue *string
	if err := tx.QueryRowContext(ctx, `SELECT start_date, due_date FROM cards WHERE id = ?`, id).
		Scan(&curStart, &curDue); err != nil {
		return Card{}, notFoundIfNoRows(err)
	}
	if err := checkDates(applyDate(curStart, p.StartDate), applyDate(curDue, p.DueDate)); err != nil {
		return Card{}, err
	}

	// done_at follows the done flag: set when it turns on, cleared when it turns off.
	c, err := scanCard(tx.QueryRowContext(ctx,
		`UPDATE cards
		    SET title = COALESCE(?1, title),
		        description = COALESCE(?2, description),
		        start_date = CASE WHEN ?3 THEN ?4 ELSE start_date END,
		        due_date = CASE WHEN ?5 THEN ?6 ELSE due_date END,
		        done_at = CASE WHEN ?7 IS NULL THEN done_at
		                       WHEN ?7 = 1 AND done = 0 THEN `+nowSQL+`
		                       WHEN ?7 = 0 THEN NULL
		                       ELSE done_at END,
		        done = COALESCE(?7, done),
		        on_hold = COALESCE(?8, on_hold),
		        archived = COALESCE(?9, archived),
		        updated_at = `+nowSQL+`
		  WHERE id = ?10 RETURNING `+cardCols,
		title, p.Description, p.StartDate.Set, p.StartDate.Value, p.DueDate.Set, p.DueDate.Value,
		p.Done, p.OnHold, p.Archived, id))
	if err != nil {
		return Card{}, notFoundIfNoRows(err)
	}
	return c, tx.Commit()
}

func (s *Store) DeleteCard(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "cards", id)
}

func deleteByID(ctx context.Context, db *sql.DB, table string, id int64) error {
	// table is always a constant from this package, never user input.
	res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
