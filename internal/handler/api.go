package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"aturatur/internal/store"
)

// Store is what the API handlers need from the data layer (implemented by *store.Store).
type Store interface {
	ListBoards(ctx context.Context) ([]store.Board, error)
	CreateBoard(ctx context.Context, title string) (store.Board, error)
	GetBoardFull(ctx context.Context, id int64) (store.BoardFull, error)
	UpdateBoard(ctx context.Context, id int64, p store.BoardPatch) (store.Board, error)
	DeleteBoard(ctx context.Context, id int64) error

	CreateList(ctx context.Context, boardID int64, title string) (store.List, error)
	UpdateList(ctx context.Context, id int64, p store.ListPatch) (store.List, error)
	DeleteList(ctx context.Context, id int64) error

	CreateCard(ctx context.Context, listID int64, title string) (store.Card, error)
	UpdateCard(ctx context.Context, id int64, p store.CardPatch) (store.Card, error)
	DeleteCard(ctx context.Context, id int64) error

	MoveCard(ctx context.Context, id int64, in store.MoveCardInput) (store.Card, error)
	TransferCard(ctx context.Context, id int64, in store.TransferCardInput) (store.TransferResult, error)
	MoveList(ctx context.Context, id int64, in store.MoveListInput) (store.List, error)

	GetCardDetail(ctx context.Context, id int64) (store.CardDetail, error)

	CreateLabel(ctx context.Context, boardID int64, in store.LabelInput) (store.Label, error)
	UpdateLabel(ctx context.Context, id int64, p store.LabelPatch) (store.Label, error)
	DeleteLabel(ctx context.Context, id int64) error
	AttachLabel(ctx context.Context, cardID, labelID int64) error
	DetachLabel(ctx context.Context, cardID, labelID int64) error

	CreateChecklist(ctx context.Context, cardID int64, title string) (store.Checklist, error)
	UpdateChecklist(ctx context.Context, id int64, title string) (store.Checklist, error)
	DeleteChecklist(ctx context.Context, id int64) error
	CreateItem(ctx context.Context, checklistID int64, text string) (store.CheckItem, error)
	UpdateItem(ctx context.Context, id int64, p store.ItemPatch) (store.CheckItem, error)
	DeleteItem(ctx context.Context, id int64) error
	DuplicateItem(ctx context.Context, id int64) (store.CheckItem, error)
	MoveItem(ctx context.Context, id int64, in store.MoveItemInput) (store.CheckItem, error)
	AddItemLink(ctx context.Context, itemID int64, raw, title string) (store.ItemLink, error)
	GetItemLink(ctx context.Context, id int64) (store.ItemLink, error)
	DeleteItemLink(ctx context.Context, id int64) error
	BoardActivity(ctx context.Context, boardID int64, limit int, before int64) (store.ActivityPage, error)
	CardActivity(ctx context.Context, cardID int64, limit int, before int64) (store.ActivityPage, error)
	DuplicateChecklist(ctx context.Context, id int64, title *string) (store.Checklist, error)

	SearchCards(ctx context.Context, boardID int64, q string) ([]store.SearchHit, error)
	AddFileAttachment(ctx context.Context, cardID int64, title, stored, mime string, size int64) (store.Attachment, error)
	AddLinkAttachment(ctx context.Context, cardID int64, rawURL, title string) (store.Attachment, error)
	GetAttachment(ctx context.Context, id int64) (store.Attachment, error)
	DeleteAttachment(ctx context.Context, id int64) (store.Attachment, error)
	StoredNames(ctx context.Context) (map[string]bool, error)

	DashboardSummary(ctx context.Context) (store.DashboardSummary, error)
	Deadlines(ctx context.Context, limit int) (store.Deadlines, error)
	Timeline(ctx context.Context, from, to string) (store.Timeline, error)

	GetSettings(ctx context.Context) (store.Settings, error)
	UpdateSettings(ctx context.Context, p store.SettingsPatch) (store.Settings, error)
}

const maxBodyBytes = 1 << 20 // 1 MB for JSON bodies

func (d Deps) registerAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/boards", d.listBoards)
	mux.HandleFunc("POST /api/boards", d.createBoard)
	mux.HandleFunc("GET /api/boards/{id}", d.getBoard)
	mux.HandleFunc("PATCH /api/boards/{id}", d.updateBoard)
	mux.HandleFunc("DELETE /api/boards/{id}", d.deleteBoard)

	mux.HandleFunc("POST /api/boards/{id}/lists", d.createList)
	mux.HandleFunc("PATCH /api/lists/{id}", d.updateList)
	mux.HandleFunc("DELETE /api/lists/{id}", d.deleteList)

	mux.HandleFunc("POST /api/lists/{id}/cards", d.createCard)
	mux.HandleFunc("PATCH /api/cards/{id}", d.updateCard)
	mux.HandleFunc("DELETE /api/cards/{id}", d.deleteCard)

	mux.HandleFunc("POST /api/cards/{id}/move", d.moveCard)
	mux.HandleFunc("POST /api/cards/{id}/transfer", d.transferCard)
	mux.HandleFunc("POST /api/lists/{id}/move", d.moveList)

	d.registerDetailAPI(mux)
	d.registerMiscAPI(mux)
	d.registerAttachAPI(mux)
	d.registerDashboardAPI(mux)
}

// ---------- helpers ----------

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_id")
		return 0, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body")
		return false
	}
	return true
}

// fail maps store errors to HTTP status + error code. notFound is the code to use
// for ErrNotFound ("board_not_found", "list_not_found" or "card_not_found").
func fail(w http.ResponseWriter, err error, notFound string) {
	failWith(w, err, notFound, "list_not_found")
}

// failWith is fail with an explicit code for store.ErrTargetNotFound.
func failWith(w http.ResponseWriter, err error, notFound, targetNotFound string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		WriteError(w, http.StatusNotFound, notFound)
	case errors.Is(err, store.ErrInvalidTitle):
		WriteError(w, http.StatusBadRequest, "invalid_title")
	case errors.Is(err, store.ErrInvalidDescription):
		WriteError(w, http.StatusBadRequest, "invalid_description")
	case errors.Is(err, store.ErrInvalidSetting):
		WriteError(w, http.StatusBadRequest, "invalid_setting")
	case errors.Is(err, store.ErrInvalidMove):
		WriteError(w, http.StatusBadRequest, "invalid_move")
	case errors.Is(err, store.ErrInvalidDate):
		WriteError(w, http.StatusBadRequest, "invalid_date")
	case errors.Is(err, store.ErrInvalidURL):
		WriteError(w, http.StatusBadRequest, "invalid_url")
	case errors.Is(err, store.ErrInvalidDateRange):
		WriteError(w, http.StatusBadRequest, "invalid_date_range")
	case errors.Is(err, store.ErrInvalidColor):
		WriteError(w, http.StatusBadRequest, "invalid_color")
	case errors.Is(err, store.ErrInvalidLabel):
		WriteError(w, http.StatusBadRequest, "invalid_label")
	case errors.Is(err, store.ErrInvalidTarget):
		WriteError(w, http.StatusBadRequest, "invalid_target")
	case errors.Is(err, store.ErrBlockedTarget):
		WriteError(w, http.StatusBadRequest, "blocked_target")
	case errors.Is(err, store.ErrTooManyLinks):
		WriteError(w, http.StatusBadRequest, "too_many_links")
	case errors.Is(err, store.ErrTargetNotFound):
		WriteError(w, http.StatusNotFound, targetNotFound)
	default:
		WriteError(w, http.StatusInternalServerError, "internal_error")
	}
}

type titleBody struct {
	Title string `json:"title"`
}

// ---------- boards ----------

func (d Deps) listBoards(w http.ResponseWriter, r *http.Request) {
	boards, err := d.Store.ListBoards(r.Context())
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, boards)
}

func (d Deps) createBoard(w http.ResponseWriter, r *http.Request) {
	var in titleBody
	if !decode(w, r, &in) {
		return
	}
	b, err := d.Store.CreateBoard(r.Context(), in.Title)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, b)
}

func (d Deps) getBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	full, err := d.Store.GetBoardFull(r.Context(), id)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, full)
}

func (d Deps) updateBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.BoardPatch
	if !decode(w, r, &in) {
		return
	}
	b, err := d.Store.UpdateBoard(r.Context(), id, in)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

func (d Deps) deleteBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteBoard(r.Context(), id); err != nil {
		fail(w, err, "board_not_found")
		return
	}
	d.SweepFiles(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// ---------- lists ----------

func (d Deps) createList(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in titleBody
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.CreateList(r.Context(), boardID, in.Title)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, l)
}

func (d Deps) updateList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.ListPatch
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.UpdateList(r.Context(), id, in)
	if err != nil {
		fail(w, err, "list_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (d Deps) deleteList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteList(r.Context(), id); err != nil {
		fail(w, err, "list_not_found")
		return
	}
	d.SweepFiles(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// ---------- cards ----------

func (d Deps) createCard(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in titleBody
	if !decode(w, r, &in) {
		return
	}
	c, err := d.Store.CreateCard(r.Context(), listID, in.Title)
	if err != nil {
		fail(w, err, "list_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, c)
}

func (d Deps) updateCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.CardPatch
	if !decode(w, r, &in) {
		return
	}
	c, err := d.Store.UpdateCard(r.Context(), id, in)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

func (d Deps) deleteCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteCard(r.Context(), id); err != nil {
		fail(w, err, "card_not_found")
		return
	}
	d.SweepFiles(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// ---------- moving ----------

func (d Deps) moveCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.MoveCardInput
	if !decode(w, r, &in) {
		return
	}
	c, err := d.Store.MoveCard(r.Context(), id, in)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

func (d Deps) moveList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.MoveListInput
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.MoveList(r.Context(), id, in)
	if err != nil {
		fail(w, err, "list_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

// POST /api/cards/{id}/transfer  {"list_id": 7, "place": "top"|"bottom"}
// Moves a card to a list of any board (labels are re-matched in the new board).
func (d Deps) transferCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.TransferCardInput
	if !decode(w, r, &in) {
		return
	}
	res, err := d.Store.TransferCard(r.Context(), id, in)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
