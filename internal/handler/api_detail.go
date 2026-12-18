package handler

import (
	"net/http"
	"strconv"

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
