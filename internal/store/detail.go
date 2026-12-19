package store

import (
	"context"
	"database/sql"
	"regexp"
	"unicode/utf8"

	"aturatur/internal/position"
)

const (
	maxLabelName     = 50
	maxChecklistName = 200
	maxItemText      = 500
	maxItemDesc      = 5000
)

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type Label struct {
	ID      int64  `json:"id"`
	BoardID int64  `json:"board_id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

type CheckItem struct {
	ID          int64   `json:"id"`
	ChecklistID int64   `json:"checklist_id"`
	Text        string  `json:"text"`
	Description string  `json:"description"`
	Done        bool    `json:"done"`
	StartDate   *string `json:"start_date"`
	DueDate     *string `json:"due_date"`
	DoneAt      *string `json:"done_at"`
	Status      string  `json:"status"` // derived: not_started | in_progress | done
	Position    float64 `json:"position"`
	// Links is filled by GetCardDetail and the duplicate functions; always a JSON array.
	Links []ItemLink `json:"links"`
}

const itemCols = `id, checklist_id, text, description, done, start_date, due_date, done_at, position`

func scanItem(row interface{ Scan(...any) error }) (CheckItem, error) {
	var it CheckItem
	err := row.Scan(&it.ID, &it.ChecklistID, &it.Text, &it.Description, &it.Done, &it.StartDate, &it.DueDate, &it.DoneAt, &it.Position)
	it.Status = statusOf(it.Done, false, it.StartDate, Today())
	it.Links = []ItemLink{}
	return it, err
}

type Checklist struct {
	ID       int64       `json:"id"`
	CardID   int64       `json:"card_id"`
	Title    string      `json:"title"`
	Position float64     `json:"position"`
	Items    []CheckItem `json:"items"`
}

// CardDetail is everything the card dialog needs.
type CardDetail struct {
	Card        Card         `json:"card"`
	Checklists  []Checklist  `json:"checklists"`
	Attachments []Attachment `json:"attachments"`
}

type LabelInput struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type LabelPatch struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

type ItemPatch struct {
	Text        *string        `json:"text"`
	Description *string        `json:"description"`
	Done        *bool          `json:"done"`
	StartDate   OptionalString `json:"start_date"` // absent = keep, null = clear
	DueDate     OptionalString `json:"due_date"`
}

// ---------- board-level helpers used by GetBoardFull ----------

func (s *Store) boardLabels(ctx context.Context, boardID int64) ([]Label, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, board_id, name, color FROM labels WHERE board_id = ? ORDER BY id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	labels := []Label{}
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, rows.Err()
}

// fillCardExtras adds label ids and checklist counts to every card of the board.
func (s *Store) fillCardExtras(ctx context.Context, boardID int64, out *BoardFull) error {
	byID := map[int64]*Card{}
	for i := range out.Lists {
		for j := range out.Lists[i].Cards {
			c := &out.Lists[i].Cards[j]
			byID[c.ID] = c
		}
	}
	if len(byID) == 0 {
		return nil
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT cl.card_id, cl.label_id
		   FROM card_labels cl
		   JOIN cards c ON c.id = cl.card_id
		   JOIN lists l ON l.id = c.list_id
		  WHERE l.board_id = ? ORDER BY cl.label_id`, boardID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cardID, labelID int64
		if err := rows.Scan(&cardID, &labelID); err != nil {
			rows.Close()
			return err
		}
		if c, ok := byID[cardID]; ok {
			c.LabelIDs = append(c.LabelIDs, labelID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT a.card_id, COUNT(*)
		   FROM attachments a
		   JOIN cards c ON c.id = a.card_id
		   JOIN lists l ON l.id = c.list_id
		  WHERE l.board_id = ? GROUP BY a.card_id`, boardID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cardID, n int64
		if err := rows.Scan(&cardID, &n); err != nil {
			rows.Close()
			return err
		}
		if c, ok := byID[cardID]; ok {
			c.AttachmentCount = n
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close() // single connection: close before the next query

	rows, err = s.db.QueryContext(ctx,
		`SELECT k.card_id, COUNT(i.id), COALESCE(SUM(i.done), 0)
		   FROM checklists k
		   JOIN check_items i ON i.checklist_id = k.id
		   JOIN cards c ON c.id = k.card_id
		   JOIN lists l ON l.id = c.list_id
		  WHERE l.board_id = ? GROUP BY k.card_id`, boardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cardID, total, done int64
		if err := rows.Scan(&cardID, &total, &done); err != nil {
			return err
		}
		if c, ok := byID[cardID]; ok {
			c.ChecklistTotal, c.ChecklistDone = total, done
		}
	}
	return rows.Err()
}

// ---------- card detail ----------

func (s *Store) GetCardDetail(ctx context.Context, id int64) (CardDetail, error) {
	var out CardDetail
	c, err := scanCard(s.db.QueryRowContext(ctx, `SELECT `+cardCols+` FROM cards WHERE id = ?`, id))
	if err != nil {
		return out, notFoundIfNoRows(err)
	}
	out.Card = c
	out.Checklists = []Checklist{}

	rows, err := s.db.QueryContext(ctx,
		`SELECT label_id FROM card_labels WHERE card_id = ? ORDER BY label_id`, id)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var lid int64
		if err := rows.Scan(&lid); err != nil {
			rows.Close()
			return out, err
		}
		out.Card.LabelIDs = append(out.Card.LabelIDs, lid)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT id, card_id, title, position FROM checklists WHERE card_id = ? ORDER BY position, id`, id)
	if err != nil {
		return out, err
	}
	index := map[int64]int{}
	for rows.Next() {
		k := Checklist{Items: []CheckItem{}}
		if err := rows.Scan(&k.ID, &k.CardID, &k.Title, &k.Position); err != nil {
			rows.Close()
			return out, err
		}
		index[k.ID] = len(out.Checklists)
		out.Checklists = append(out.Checklists, k)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()

	if out.Attachments, err = s.listAttachments(ctx, id); err != nil {
		return out, err
	}
	out.Card.AttachmentCount = int64(len(out.Attachments))

	rows, err = s.db.QueryContext(ctx,
		`SELECT i.id, i.checklist_id, i.text, i.description, i.done, i.start_date, i.due_date, i.done_at, i.position
		   FROM check_items i JOIN checklists k ON k.id = i.checklist_id
		  WHERE k.card_id = ? ORDER BY i.position, i.id`, id)
	if err != nil {
		return out, err
	}
	byItem := map[int64][2]int{} // item id -> (checklist index, item index)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		if i, ok := index[it.ChecklistID]; ok {
			byItem[it.ID] = [2]int{i, len(out.Checklists[i].Items)}
			out.Checklists[i].Items = append(out.Checklists[i].Items, it)
			out.Card.ChecklistTotal++
			if it.Done {
				out.Card.ChecklistDone++
			}
		}
	}
	err = rows.Err()
	rows.Close() // one connection: finish this query before starting the next
	if err != nil {
		return out, err
	}

	lrows, err := s.db.QueryContext(ctx,
		`SELECT l.id, l.item_id, l.kind, l.target, l.title
		   FROM item_links l JOIN check_items i ON i.id = l.item_id JOIN checklists k ON k.id = i.checklist_id
		  WHERE k.card_id = ? ORDER BY l.id`, id)
	if err != nil {
		return out, err
	}
	defer lrows.Close()
	for lrows.Next() {
		l, err := scanItemLink(lrows)
		if err != nil {
			return out, err
		}
		if at, ok := byItem[l.ItemID]; ok {
			it := &out.Checklists[at[0]].Items[at[1]]
			it.Links = append(it.Links, l)
		}
	}
	return out, lrows.Err()
}

// ---------- labels ----------

func cleanLabel(name, color string) (string, string, error) {
	if utf8.RuneCountInString(name) > maxLabelName {
		return "", "", ErrInvalidTitle
	}
	if !colorRe.MatchString(color) {
		return "", "", ErrInvalidColor
	}
	return name, color, nil
}

func (s *Store) CreateLabel(ctx context.Context, boardID int64, in LabelInput) (Label, error) {
	name, color, err := cleanLabel(in.Name, in.Color)
	if err != nil {
		return Label{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Label{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "boards", boardID); err != nil {
		return Label{}, err
	}
	var l Label
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO labels (board_id, name, color) VALUES (?, ?, ?)
		 RETURNING id, board_id, name, color`, boardID, name, color).
		Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
		return Label{}, err
	}
	return l, tx.Commit()
}

func (s *Store) UpdateLabel(ctx context.Context, id int64, p LabelPatch) (Label, error) {
	if p.Name != nil && utf8.RuneCountInString(*p.Name) > maxLabelName {
		return Label{}, ErrInvalidTitle
	}
	if p.Color != nil && !colorRe.MatchString(*p.Color) {
		return Label{}, ErrInvalidColor
	}
	var l Label
	err := s.db.QueryRowContext(ctx,
		`UPDATE labels SET name = COALESCE(?, name), color = COALESCE(?, color)
		  WHERE id = ? RETURNING id, board_id, name, color`, p.Name, p.Color, id).
		Scan(&l.ID, &l.BoardID, &l.Name, &l.Color)
	return l, notFoundIfNoRows(err)
}

func (s *Store) DeleteLabel(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "labels", id)
}

// AttachLabel puts a label on a card (idempotent). The label must belong to the
// same board as the card.
func (s *Store) AttachLabel(ctx context.Context, cardID, labelID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var cardBoard, labelBoard int64
	if err := tx.QueryRowContext(ctx,
		`SELECT l.board_id FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.id = ?`, cardID).
		Scan(&cardBoard); err != nil {
		return notFoundIfNoRows(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT board_id FROM labels WHERE id = ?`, labelID).
		Scan(&labelBoard); err != nil {
		if err == sql.ErrNoRows {
			return ErrTargetNotFound
		}
		return err
	}
	if cardBoard != labelBoard {
		return ErrInvalidLabel
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO card_labels (card_id, label_id) VALUES (?, ?)`, cardID, labelID); err != nil {
		return err
	}
	return tx.Commit()
}

// DetachLabel removes a label from a card (idempotent).
func (s *Store) DetachLabel(ctx context.Context, cardID, labelID int64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM card_labels WHERE card_id = ? AND label_id = ?`, cardID, labelID)
	return err
}

// ---------- checklists ----------

func (s *Store) CreateChecklist(ctx context.Context, cardID int64, title string) (Checklist, error) {
	title, err := cleanTitle(title, maxChecklistName)
	if err != nil {
		return Checklist{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Checklist{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "cards", cardID); err != nil {
		return Checklist{}, err
	}
	k := Checklist{Items: []CheckItem{}}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO checklists (card_id, title, position)
		 VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + ? FROM checklists WHERE card_id = ?))
		 RETURNING id, card_id, title, position`, cardID, title, position.Step, cardID).
		Scan(&k.ID, &k.CardID, &k.Title, &k.Position); err != nil {
		return Checklist{}, err
	}
	return k, tx.Commit()
}

func (s *Store) UpdateChecklist(ctx context.Context, id int64, title string) (Checklist, error) {
	title, err := cleanTitle(title, maxChecklistName)
	if err != nil {
		return Checklist{}, err
	}
	k := Checklist{Items: []CheckItem{}}
	err = s.db.QueryRowContext(ctx,
		`UPDATE checklists SET title = ? WHERE id = ? RETURNING id, card_id, title, position`, title, id).
		Scan(&k.ID, &k.CardID, &k.Title, &k.Position)
	return k, notFoundIfNoRows(err)
}

func (s *Store) DeleteChecklist(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "checklists", id)
}

func (s *Store) CreateItem(ctx context.Context, checklistID int64, text string) (CheckItem, error) {
	text, err := cleanTitle(text, maxItemText)
	if err != nil {
		return CheckItem{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckItem{}, err
	}
	defer tx.Rollback()
	if err := exists(ctx, tx, "checklists", checklistID); err != nil {
		return CheckItem{}, err
	}
	it, err := scanItem(tx.QueryRowContext(ctx,
		`INSERT INTO check_items (checklist_id, text, position)
		 VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + ? FROM check_items WHERE checklist_id = ?))
		 RETURNING `+itemCols, checklistID, text, position.Step, checklistID))
	if err != nil {
		return CheckItem{}, err
	}
	return it, tx.Commit()
}

func (s *Store) UpdateItem(ctx context.Context, id int64, p ItemPatch) (CheckItem, error) {
	text, err := cleanTitlePtr(p.Text, maxItemText)
	if err != nil {
		return CheckItem{}, err
	}
	if p.Description != nil && utf8.RuneCountInString(*p.Description) > maxItemDesc {
		return CheckItem{}, ErrInvalidDescription
	}
	if p.StartDate.Set && p.StartDate.Value != nil && !validDate(*p.StartDate.Value) ||
		p.DueDate.Set && p.DueDate.Value != nil && !validDate(*p.DueDate.Value) {
		return CheckItem{}, ErrInvalidDate
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckItem{}, err
	}
	defer tx.Rollback()

	var curStart, curDue *string
	if err := tx.QueryRowContext(ctx, `SELECT start_date, due_date FROM check_items WHERE id = ?`, id).
		Scan(&curStart, &curDue); err != nil {
		return CheckItem{}, notFoundIfNoRows(err)
	}
	if err := checkDates(applyDate(curStart, p.StartDate), applyDate(curDue, p.DueDate)); err != nil {
		return CheckItem{}, err
	}

	it, err := scanItem(tx.QueryRowContext(ctx,
		`UPDATE check_items
		    SET text = COALESCE(?1, text),
		        start_date = CASE WHEN ?2 THEN ?3 ELSE start_date END,
		        due_date = CASE WHEN ?4 THEN ?5 ELSE due_date END,
		        done_at = CASE WHEN ?6 IS NULL THEN done_at
		                       WHEN ?6 = 1 AND done = 0 THEN `+nowSQL+`
		                       WHEN ?6 = 0 THEN NULL
		                       ELSE done_at END,
		        done = COALESCE(?6, done),
		        description = COALESCE(?8, description)
		  WHERE id = ?7 RETURNING `+itemCols,
		text, p.StartDate.Set, p.StartDate.Value, p.DueDate.Set, p.DueDate.Value, p.Done, id, p.Description))
	if err != nil {
		return CheckItem{}, notFoundIfNoRows(err)
	}
	return it, tx.Commit()
}

func (s *Store) DeleteItem(ctx context.Context, id int64) error {
	return deleteByID(ctx, s.db, "check_items", id)
}
