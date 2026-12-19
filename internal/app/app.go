// Package app wires the database, HTTP handlers and embedded frontend together.
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"aturatur/internal/attach"
	"aturatur/internal/backup"
	"aturatur/internal/db"
	"aturatur/internal/handler"
	"aturatur/internal/opener"
	"aturatur/internal/paths"
	"aturatur/internal/store"
	"aturatur/migrations"
	"aturatur/web"
)

// Server is a running local AturAtur HTTP server.
type Server struct {
	URL string // e.g. http://127.0.0.1:51234

	httpSrv *http.Server
	db      *sql.DB
}

// Start opens the database in dataDir, runs migrations and serves on 127.0.0.1.
// Use port 0 to let the OS pick a free port.
func Start(ctx context.Context, dataDir string, port int) (*Server, error) {
	d, err := db.Open(paths.DBFile(dataDir))
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, d, migrations.FS); err != nil {
		d.Close()
		return nil, err
	}

	// One consistent database copy per day (keeps the newest 7). A failed backup
	// must never stop the app from starting.
	if err := backup.Daily(ctx, d, paths.BackupsDir(dataDir), time.Now(), 7); err != nil {
		log.Println("backup skipped:", err)
	}

	// Attachment files: mirror them into the backups folder (deleted ones stay a
	// week), and remove files no card refers to any more (e.g. after a crash).
	files := attach.NewStorage(paths.AttachmentsDir(dataDir))
	st := store.New(d)
	if err := backup.MirrorDir(paths.AttachmentsDir(dataDir), paths.BackupAttachmentsDir(dataDir), time.Now(), 7*24*time.Hour); err != nil {
		log.Println("attachment backup skipped:", err)
	}
	if names, err := st.StoredNames(ctx); err != nil {
		log.Println("attachment sweep skipped:", err)
	} else if _, err := files.Sweep(names, time.Minute, time.Now()); err != nil {
		log.Println("attachment sweep skipped:", err)
	}

	// Bind to loopback only: the app is never exposed to the network.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		d.Close()
		return nil, err
	}

	srv := &http.Server{
		Handler:           handler.New(handler.Deps{DB: d, Store: st, Web: web.FS, Files: files, OpenURL: opener.Open, OpenPath: opener.OpenPath}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s := &Server{URL: "http://" + ln.Addr().String(), httpSrv: srv, db: d}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Println("server error:", err)
		}
	}()
	return s, nil
}

// Close stops the server gracefully and closes the database.
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.httpSrv.Shutdown(ctx)
	if cerr := s.db.Close(); err == nil {
		err = cerr
	}
	return err
}
