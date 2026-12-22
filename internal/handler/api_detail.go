package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"aturatur/internal/attach"
	"aturatur/internal/opener"
	"aturatur/internal/store"
)

func (d Deps) registerDetailAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cards/{id}", d.getCard)

	mux.HandleFunc("POST /api/boards/{id}/labels", d.createLabel)
	mux.HandleFunc("PATCH /api/labels/{id}", d.updateLabel)
	mux.HandleFunc("DELETE /api/labels/{id}", d.deleteLabel)
	mux.HandleFunc("POST /api/cards/{id}/labels/{labelId}", d.attachLabel)
	mux.HandleFunc("DELETE /api/cards/{id}/labels/{labelId}", d.detachLabel)

	mux.HandleFunc("POST /api/cards/{id}/checklists", d.createChecklist)
	mux.HandleFunc("PATCH /api/checklists/{id}", d.updateChecklist)
	mux.HandleFunc("DELETE /api/checklists/{id}", d.deleteChecklist)
	mux.HandleFunc("POST /api/checklists/{id}/items", d.createItem)
	mux.HandleFunc("PATCH /api/items/{id}", d.updateItem)
	mux.HandleFunc("DELETE /api/items/{id}", d.deleteItem)
	mux.HandleFunc("POST /api/items/{id}/duplicate", d.duplicateItem)
	mux.HandleFunc("POST /api/items/{id}/move", d.moveItem)
	mux.HandleFunc("GET /api/boards/{id}/activity", d.boardActivity)
	mux.HandleFunc("GET /api/cards/{id}/activity", d.cardActivity)
	mux.HandleFunc("POST /api/items/{id}/links", d.addItemLink)
	mux.HandleFunc("DELETE /api/item-links/{id}", d.deleteItemLink)
	mux.HandleFunc("POST /api/item-links/{id}/open", d.openItemLink)
	mux.HandleFunc("POST /api/checklists/{id}/duplicate", d.duplicateChecklist)
}

func parseID(w http.ResponseWriter, raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_id")
		return 0, false
	}
	return id, true
}

func (d Deps) getCard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	detail, err := d.Store.GetCardDetail(r.Context(), id)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// ---------- labels ----------

func (d Deps) createLabel(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.LabelInput
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.CreateLabel(r.Context(), boardID, in)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, l)
}

func (d Deps) updateLabel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.LabelPatch
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.UpdateLabel(r.Context(), id, in)
	if err != nil {
		fail(w, err, "label_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (d Deps) deleteLabel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteLabel(r.Context(), id); err != nil {
		fail(w, err, "label_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) attachLabel(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r)
	if !ok {
		return
	}
	labelID, ok := parseID(w, r.PathValue("labelId"))
	if !ok {
		return
	}
	if err := d.Store.AttachLabel(r.Context(), cardID, labelID); err != nil {
		failWith(w, err, "card_not_found", "label_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) detachLabel(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r)
	if !ok {
		return
	}
	labelID, ok := parseID(w, r.PathValue("labelId"))
	if !ok {
		return
	}
	if err := d.Store.DetachLabel(r.Context(), cardID, labelID); err != nil {
		fail(w, err, "card_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- checklists ----------

func (d Deps) createChecklist(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in titleBody
	if !decode(w, r, &in) {
		return
	}
	k, err := d.Store.CreateChecklist(r.Context(), cardID, in.Title)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, k)
}

func (d Deps) updateChecklist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in titleBody
	if !decode(w, r, &in) {
		return
	}
	k, err := d.Store.UpdateChecklist(r.Context(), id, in.Title)
	if err != nil {
		fail(w, err, "checklist_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, k)
}

func (d Deps) deleteChecklist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteChecklist(r.Context(), id); err != nil {
		fail(w, err, "checklist_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) createItem(w http.ResponseWriter, r *http.Request) {
	checklistID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	it, err := d.Store.CreateItem(r.Context(), checklistID, in.Text)
	if err != nil {
		fail(w, err, "checklist_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, it)
}

func (d Deps) updateItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.ItemPatch
	if !decode(w, r, &in) {
		return
	}
	it, err := d.Store.UpdateItem(r.Context(), id, in)
	if err != nil {
		fail(w, err, "item_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, it)
}

func (d Deps) deleteItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteItem(r.Context(), id); err != nil {
		fail(w, err, "item_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/items/{id}/duplicate -> 201 with the copy, placed right below the original
func (d Deps) duplicateItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	it, err := d.Store.DuplicateItem(r.Context(), id)
	if err != nil {
		fail(w, err, "item_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, it)
}

// POST /api/checklists/{id}/duplicate  body (optional): {"title": "..."}
// -> 201 with the copy and its items. Without a title the original name is kept.
func (d Deps) duplicateChecklist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Title *string `json:"title"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_body")
			return
		}
	}
	k, err := d.Store.DuplicateChecklist(r.Context(), id, in.Title)
	if err != nil {
		fail(w, err, "checklist_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, k)
}

// POST /api/items/{id}/move  {"checklist_id":..,"after_id":..,"before_id":..}
// -> 200 with the moved item. The target checklist must be in the same card.
func (d Deps) moveItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.MoveItemInput
	if !decode(w, r, &in) {
		return
	}
	it, err := d.Store.MoveItem(r.Context(), id, in)
	if err != nil {
		failWith(w, err, "item_not_found", "checklist_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, it)
}

type itemLinkBody struct {
	Target string `json:"target"`
	Title  string `json:"title"`
}

// POST /api/items/{id}/links  {"target": "https://..." | "C:\\folder\\file.xlsx", "title": "optional"} -> 201
func (d Deps) addItemLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in itemLinkBody
	if !decode(w, r, &in) {
		return
	}
	l, err := d.Store.AddItemLink(r.Context(), id, in.Target, in.Title)
	if err != nil {
		fail(w, err, "item_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, l)
}

// DELETE /api/item-links/{id}
func (d Deps) deleteItemLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.DeleteItemLink(r.Context(), id); err != nil {
		fail(w, err, "link_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/item-links/{id}/open  opens the saved address or path.
// The target comes from the database, never from the request.
func (d Deps) openItemLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := d.Store.GetItemLink(r.Context(), id)
	if err != nil {
		fail(w, err, "link_not_found")
		return
	}
	open := d.OpenURL
	if l.Kind == "path" {
		open = d.OpenPath
	}
	if open == nil {
		WriteError(w, http.StatusInternalServerError, "open_failed")
		return
	}
	if err := open(l.Target); err != nil {
		switch {
		case errors.Is(err, opener.ErrPathMissing):
			WriteError(w, http.StatusNotFound, "path_not_found")
		case errors.Is(err, attach.ErrBlockedTarget):
			WriteError(w, http.StatusBadRequest, "blocked_target")
		default:
			log.Println("open item link:", err)
			WriteError(w, http.StatusInternalServerError, "open_failed")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// activityParams reads ?limit= (default and maximum are the store's) and ?before=<id>.
func activityParams(w http.ResponseWriter, r *http.Request) (limit int, before int64, ok bool) {
	q := r.URL.Query()
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_limit")
			return 0, 0, false
		}
		limit = n
	}
	if raw := q.Get("before"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_id")
			return 0, 0, false
		}
		before = n
	}
	return limit, before, true
}

// GET /api/boards/{id}/activity?limit=50&before=<id> -> {"items":[...newest first],"has_more":bool}
func (d Deps) boardActivity(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	limit, before, ok := activityParams(w, r)
	if !ok {
		return
	}
	page, err := d.Store.BoardActivity(r.Context(), id, limit, before)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

// GET /api/cards/{id}/activity?limit=50&before=<id>
func (d Deps) cardActivity(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	limit, before, ok := activityParams(w, r)
	if !ok {
		return
	}
	page, err := d.Store.CardActivity(r.Context(), id, limit, before)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, page)
}
