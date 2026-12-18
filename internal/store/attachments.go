package store

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"aturatur/internal/attach"
)

// ErrInvalidURL: a link attachment must be an http(s) address.
var ErrInvalidURL = attach.ErrInvalidURL

const (
	KindFile = "file"
	KindLink = "link"

	maxAttachmentTitle = 200
)

// Attachment is a file stored on disk or a link. StoredName never leaves the server.
type Attachment struct {
	ID         int64   `json:"id"`
	CardID     int64   `json:"card_id"`
	Kind       string  `json:"kind"`
	Title      string  `json:"title"`
	URL        *string `json:"url"` // links only
	Mime       string  `json:"mime"`
	Size       int64   `json:"size"`
	CreatedAt  string  `json:"created_at"`
	StoredName string  `json:"-"`
}

const attachmentCols = `id, card_id, kind, title, url, mime, size, created_at, stored_name`

func scanAttachment(row interface{ Scan(...any) error }) (Attachment, error) {
	var a Attachment
	var stored *string
	err := row.Scan(&a.ID, &a.CardID, &a.Kind, &a.Title, &a.URL, &a.Mime, &a.Size, &a.CreatedAt, &stored)
	if stored != nil {
		a.StoredName = *stored
	}
	return a, err
}

// AddFileAttachment records a file that is already saved under stored.
func (s *Store) AddFileAttachment(ctx context.Context, cardID int64, title, stored, mime string, size int64) (Attachment, error) {
	if title == "" || utf8.RuneCountInString(title) > 500 {
		return Attachment{}, ErrInvalidTitle
	}
	return s.addAttachment(ctx, cardID, `INSERT INTO attachments (card_id, kind, title, stored_name, mime, size)
		VALUES (?, 'file', ?, ?, ?, ?) RETURNING `+attachmentCols, cardID, title, stored, mime, size)
}

// AddLinkAttachment adds a link. An empty title falls back to the address' host.
func (s *Store) AddLinkAttachment(ctx context.Context, cardID int64, rawURL, title string) (Attachment, error) {
	clean, err := attach.CleanURL(rawURL)
	if err != nil {
		return Attachment{}, err
	}
	if title = strings.TrimSpace(title); title == "" {
		if u, err := url.Parse(clean); err == nil {
			title = u.Host
		}
	}
	if utf8.RuneCountInString(title) > maxAttachmentTitle {
		return Attachment{}, ErrInvalidTitle
	}
	return s.addAttachment(ctx, cardID, `INSERT INTO attachments (card_id, kind, title, url)
		VALUES (?, 'link', ?, ?) RETURNING `+attachmentCols, cardID, title, clean)
}

func (s *Store) addAttachment(ctx context.Context, cardID int64, query string, args ...any) (Attachment, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attachment{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "cards", cardID); err != nil {
		return Attachment{}, err
	}
	a, err := scanAttachment(tx.QueryRowContext(ctx, query, args...))
	if err != nil {
		return Attachment{}, err
	}
	return a, tx.Commit()
}

func (s *Store) GetAttachment(ctx context.Context, id int64) (Attachment, error) {
	a, err := scanAttachment(s.db.QueryRowContext(ctx,
		`SELECT `+attachmentCols+` FROM attachments WHERE id = ?`, id))
	return a, notFoundIfNoRows(err)
}

// DeleteAttachment removes the row and returns it so the caller can delete the file.
func (s *Store) DeleteAttachment(ctx context.Context, id int64) (Attachment, error) {
	a, err := scanAttachment(s.db.QueryRowContext(ctx,
		`DELETE FROM attachments WHERE id = ? RETURNING `+attachmentCols, id))
	return a, notFoundIfNoRows(err)
}

func (s *Store) listAttachments(ctx context.Context, cardID int64) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+attachmentCols+` FROM attachments WHERE card_id = ? ORDER BY id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// StoredNames returns every file name some attachment row refers to.
func (s *Store) StoredNames(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stored_name FROM attachments WHERE stored_name IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}
