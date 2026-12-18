package handler

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"time"

	"aturatur/internal/attach"
	"aturatur/internal/store"
)

// Files is the on-disk store for uploaded attachments (see package attach).
type Files interface {
	Save(r io.Reader) (stored string, size int64, mime string, err error)
	Open(stored string) (*os.File, error)
	Remove(stored string) error
	Sweep(keep map[string]bool, minAge time.Duration, now time.Time) (int, error)
}

// multipart framing and the other form fields add a little to the file itself
const uploadOverhead = 1 << 20

func (d Deps) registerAttachAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/cards/{id}/attachments", d.uploadAttachment)
	mux.HandleFunc("POST /api/cards/{id}/links", d.addLink)
	mux.HandleFunc("GET /api/attachments/{id}/download", d.downloadAttachment)
	mux.HandleFunc("POST /api/attachments/{id}/open", d.openAttachment)
	mux.HandleFunc("DELETE /api/attachments/{id}", d.deleteAttachment)
}

// SweepFiles deletes stored files that no attachment row refers to any more
// (after a card, list or board with attachments was deleted). Best effort.
func (d Deps) SweepFiles(ctx context.Context) {
	if d.Files == nil {
		return
	}
	names, err := d.Store.StoredNames(ctx)
	if err != nil {
		log.Println("sweep attachments:", err)
		return
	}
	if _, err := d.Files.Sweep(names, time.Minute, time.Now()); err != nil {
		log.Println("sweep attachments:", err)
	}
}

func isTooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.Is(err, attach.ErrTooLarge) || errors.As(err, &mbe)
}

// POST /api/cards/{id}/attachments  (multipart/form-data, one part named "file")
// The upload is streamed to disk, never held in memory.
func (d Deps) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r)
	if !ok {
		return
	}
	if d.Files == nil {
		WriteError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, attach.MaxFileSize+uploadOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_upload")
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			WriteError(w, http.StatusBadRequest, "invalid_upload") // no file part
			return
		}
		if err != nil {
			if isTooLarge(err) {
				WriteError(w, http.StatusRequestEntityTooLarge, "attachment_too_large")
			} else {
				WriteError(w, http.StatusBadRequest, "invalid_upload")
			}
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}

		name := attach.CleanName(part.FileName())
		if attach.Blocked(name) {
			WriteError(w, http.StatusUnsupportedMediaType, "attachment_type_blocked")
			return
		}
		stored, size, mimeType, err := d.Files.Save(part)
		if err != nil {
			if isTooLarge(err) {
				WriteError(w, http.StatusRequestEntityTooLarge, "attachment_too_large")
			} else {
				log.Println("save attachment:", err)
				WriteError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}
		a, err := d.Store.AddFileAttachment(r.Context(), cardID, name, stored, mimeType, size)
		if err != nil {
			_ = d.Files.Remove(stored) // no row: do not keep an orphan file
			fail(w, err, "card_not_found")
			return
		}
		WriteJSON(w, http.StatusCreated, a)
		return
	}
}

// POST /api/cards/{id}/links  {"url": "https://...", "title": "optional"}
func (d Deps) addLink(w http.ResponseWriter, r *http.Request) {
	cardID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := d.Store.AddLinkAttachment(r.Context(), cardID, in.URL, in.Title)
	if err != nil {
		fail(w, err, "card_not_found")
		return
	}
	WriteJSON(w, http.StatusCreated, a)
}

// GET /api/attachments/{id}/download
// Always served as an opaque download: never rendered by the browser, so an
// uploaded .html or .svg cannot run scripts in the app's origin.
func (d Deps) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := d.Store.GetAttachment(r.Context(), id)
	if err != nil || a.Kind != store.KindFile || d.Files == nil {
		WriteError(w, http.StatusNotFound, "attachment_not_found")
		return
	}
	f, err := d.Files.Open(a.StoredName)
	if err != nil {
		WriteError(w, http.StatusNotFound, "attachment_not_found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	disp := mime.FormatMediaType("attachment", map[string]string{"filename": a.Title})
	if disp == "" {
		disp = "attachment"
	}
	h.Set("Content-Disposition", disp)
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// POST /api/attachments/{id}/open  opens a saved link in the default browser.
// The address comes from the database, never from the request.
func (d Deps) openAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := d.Store.GetAttachment(r.Context(), id)
	if err != nil || a.Kind != store.KindLink || a.URL == nil {
		WriteError(w, http.StatusNotFound, "attachment_not_found")
		return
	}
	if d.OpenURL == nil {
		WriteError(w, http.StatusInternalServerError, "open_failed")
		return
	}
	if err := d.OpenURL(*a.URL); err != nil {
		log.Println("open link:", err)
		WriteError(w, http.StatusInternalServerError, "open_failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/attachments/{id}
func (d Deps) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := d.Store.DeleteAttachment(r.Context(), id)
	if err != nil {
		fail(w, err, "attachment_not_found")
		return
	}
	if a.StoredName != "" && d.Files != nil {
		if err := d.Files.Remove(a.StoredName); err != nil {
			log.Println("remove attachment file:", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
