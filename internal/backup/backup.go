// Package backup makes one consistent copy of the database per day and mirrors
// the attachment files.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aturatur/internal/rotate"
)

const filePrefix = "app-"
const fileSuffix = ".db"

// Daily writes dir/app-YYYYMMDD.db unless today's copy already exists, then
// deletes all but the newest `keep` copies. VACUUM INTO produces a consistent
// snapshot even while the database is open in WAL mode.
func Daily(ctx context.Context, db *sql.DB, dir string, now time.Time, keep int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	final := filepath.Join(dir, filePrefix+now.Format("20060102")+fileSuffix)
	if _, err := os.Stat(final); err == nil {
		return nil // already done today
	}

	tmp := final + ".tmp"
	os.Remove(tmp)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("backup: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	return prune(dir, keep)
}

func prune(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, filePrefix) && strings.HasSuffix(n, fileSuffix) {
			names = append(names, n)
		}
	}
	for _, n := range rotate.Oldest(names, keep) {
		if err := os.Remove(filepath.Join(dir, n)); err != nil {
			return err
		}
	}
	return nil
}

// MirrorDir keeps dst as a copy of the files directly inside src. Uploaded
// attachments never change after they are saved, so a file already present in
// dst with the same size is only "touched" (its mtime becomes now = last time it
// was seen in src). A file that disappeared from src stays in dst for keep
// after that, then is removed, so deleting an attachment can still be undone
// from the backup for a week.
func MirrorDir(src, dst string, now time.Time, keep time.Duration) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	inSrc := map[string]bool{}
	entries, err := os.ReadDir(src)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !e.Type().IsRegular() {
			continue
		}
		inSrc[e.Name()] = true
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		si, err := e.Info()
		if err != nil {
			return err
		}
		if di, err := os.Stat(to); err == nil && di.Size() == si.Size() {
			if err := os.Chtimes(to, now, now); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
		if err := os.Chtimes(to, now, now); err != nil {
			return err
		}
	}

	old, err := os.ReadDir(dst)
	if err != nil {
		return err
	}
	for _, e := range old {
		if e.IsDir() || inSrc[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > keep {
			os.Remove(filepath.Join(dst, e.Name()))
		}
	}
	return nil
}

// copyFile writes to a temporary name first so a half-copied file is never
// mistaken for a complete one.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".part"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}
