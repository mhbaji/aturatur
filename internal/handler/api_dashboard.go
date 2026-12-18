package handler

import (
	"net/http"
	"strconv"
)

func (d Deps) registerDashboardAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dashboard/summary", d.dashboardSummary)
	mux.HandleFunc("GET /api/dashboard/deadlines", d.dashboardDeadlines)
	mux.HandleFunc("GET /api/dashboard/timeline", d.dashboardTimeline)
}

// GET /api/dashboard/summary -> {"cards": {...counts}, "items": {...counts}}
func (d Deps) dashboardSummary(w http.ResponseWriter, r *http.Request) {
	s, err := d.Store.DashboardSummary(r.Context())
	if err != nil {
		fail(w, err, "not_found")
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

// GET /api/dashboard/deadlines?limit=8 -> {"cards": [...], "items": [...]}
func (d Deps) dashboardDeadlines(w http.ResponseWriter, r *http.Request) {
	limit := 0 // the store applies its default and maximum
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_limit")
			return
		}
		limit = n
	}
	res, err := d.Store.Deadlines(r.Context(), limit)
	if err != nil {
		fail(w, err, "not_found")
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// GET /api/dashboard/timeline?from=YYYY-MM-DD&to=YYYY-MM-DD
// -> {"from","to","cards":[{..., "items":[...]}],"unscheduled":N,"truncated":false}
func (d Deps) dashboardTimeline(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" || to == "" {
		WriteError(w, http.StatusBadRequest, "invalid_date")
		return
	}
	res, err := d.Store.Timeline(r.Context(), from, to)
	if err != nil {
		fail(w, err, "not_found")
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
