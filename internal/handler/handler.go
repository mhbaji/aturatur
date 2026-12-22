// Package handler contains the HTTP layer of AturAtur.
package handler

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"
)

// Version is the application version reported by /api/health.
const Version = "1.3.0"

// Pinger is the small part of *sql.DB the handlers need.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Deps are the dependencies shared by all handlers.
type Deps struct {
	DB    Pinger
	Store Store
	Web   fs.FS // static frontend files (index.html, css/, js/)

	Files   Files              // uploaded attachment files; nil disables uploads
	OpenURL func(string) error // opens a link in the default browser; nil disables it
	// OpenPath opens a local file or folder in its default application; nil disables it.
	// It returns opener.ErrPathMissing when the path does not exist.
	OpenPath func(string) error
}

// New builds the root HTTP handler: JSON API under /api/, static files elsewhere.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", d.health)
	d.registerAPI(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found")
	})
	mux.Handle("/", http.FileServer(http.FS(d.Web)))
	return noStore(mux)
}

func (d Deps) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := d.DB.PingContext(ctx); err != nil {
		WriteError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": Version,
	})
}

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the uniform error body {"error":{"code":"..."}}.
// The code is translated to Indonesian by the frontend dictionary.
func WriteError(w http.ResponseWriter, status int, code string) {
	WriteJSON(w, status, map[string]any{"error": map[string]string{"code": code}})
}

// noStore keeps the desktop window from showing stale files after an update.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
