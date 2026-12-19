package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"aturatur/internal/attach"
)

var (
	// ErrInvalidTarget: the link is neither an http(s) address nor an absolute Windows path.
	ErrInvalidTarget = attach.ErrInvalidTarget
	// ErrBlockedTarget: the path points to a file type the app will not launch.
	ErrBlockedTarget = attach.ErrBlockedTarget
	// ErrTooManyLinks: an item already holds maxItemLinks links.
	ErrTooManyLinks = errors.New("too many links")
)

const (
	maxItemLinks     = 20
	maxItemLinkTitle = 200
)

// ItemLink is a web address ("url") or a local file/folder path ("path") on a checklist item.
type ItemLink struct {
	ID     int64  `json:"id"`
	ItemID int64  `json:"item_id"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Title  string `json:"title"`
}

const itemLinkCols = `id, item_id, kind, target, title`

func scanItemLink(row interface{ Scan(...any) error }) (ItemLink, error) {
	var l ItemLink
	err := row.Scan(&l.ID, &l.ItemID, &l.Kind, &l.Target, &l.Title)
	return l, err
}

// AddItemLink adds a link to an item. An empty title falls back to the file name or host.
func (s *Store) AddItemLink(ctx context.Context, itemID int64, raw, title string) (ItemLink, error) {
	kind, target, auto, err := attach.CleanTarget(raw)
	if err != nil {
		return ItemLink{}, err
	}
	if title = strings.TrimSpace(title); title == "" {
		title = auto
	}
	if utf8.RuneCountInString(title) > maxItemLinkTitle {
		return ItemLink{}, ErrInvalidTitle
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ItemLink{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "check_items", itemID); err != nil {
		return ItemLink{}, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_links WHERE item_id = ?`, itemID).Scan(&n); err != nil {
		return ItemLink{}, err
	}
	if n >= maxItemLinks {
		return ItemLink{}, ErrTooManyLinks
	}
	l, err := scanItemLink(tx.QueryRowContext(ctx,
		`INSERT INTO item_links (item_id, kind, target, title) VALUES (?, ?, ?, ?) RETURNING `+itemLinkCols,
		itemID, kind, target, title))
	if err != nil {
		return ItemLink{}, err
	}
	return l, tx.Commit()
}

func (s *Store) GetItemLink(ctx context.Context, id int64) (ItemLink, error) {
	l, err := scanItemLink(s.db.QueryRowContext(ctx, `SELECT `+itemLinkCols+` FROM item_links WHERE id = ?`, id))
	return l, notFoundIfNoRows(err)
}

func (s *Store) DeleteItemLink(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM item_links WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
