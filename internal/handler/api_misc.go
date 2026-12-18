package handler

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"aturatur/internal/store"
)

const maxQueryLen = 100

func (d Deps) registerMiscAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/search", d.search)
	mux.HandleFunc("GET /api/settings", d.getSettings)
	mux.HandleFunc("PUT /api/settings", d.putSettings)
}

// GET /api/search?board=<id>&q=<text>
func (d Deps) search(w http.ResponseWriter, r *http.Request) {
	boardID, ok := parseID(w, r.URL.Query().Get("board"))
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > maxQueryLen {
		WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	hits, err := d.Store.SearchCards(r.Context(), boardID, q)
	if err != nil {
		fail(w, err, "board_not_found")
		return
	}
	WriteJSON(w, http.StatusOK, hits)
}

func (d Deps) getSettings(w http.ResponseWriter, r *http.Request) {
	s, err := d.Store.GetSettings(r.Context())
	if err != nil {
		fail(w, err, "not_found")
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

func (d Deps) putSettings(w http.ResponseWriter, r *http.Request) {
	var in store.SettingsPatch
	if !decode(w, r, &in) {
		return
	}
	s, err := d.Store.UpdateSettings(r.Context(), in)
	if err != nil {
		fail(w, err, "not_found")
		return
	}
	WriteJSON(w, http.StatusOK, s)
}
