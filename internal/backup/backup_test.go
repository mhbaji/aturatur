package backup_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aturatur/internal/backup"
	"aturatur/internal/db"
	"aturatur/migrations"
)

func TestDailyBackupCopyAndRotation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := db.Migrate(ctx, d, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO boards (title) VALUES ('keep me')`); err != nil {
		t.Fatal(err)
	}

	bdir := filepath.Join(dir, "backups")
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	for i := 0; i < 5; i++ {
		if err := backup.Daily(ctx, d, bdir, day.AddDate(0, 0, i), 3); err != nil {
			t.Fatal(err)
		}
	}
	// same day twice is a no-op
	if err := backup.Daily(ctx, d, bdir, day.AddDate(0, 0, 4), 3); err != nil {
		t.Fatal(err)
	}

	entries, _ := os.ReadDir(bdir)
	if len(entries) != 3 {
		t.Fatalf("want 3 backups kept, got %d", len(entries))
	}
	if _, err := os.Stat(filepath.Join(bdir, "app-20261205.db")); err != nil {
		t.Fatalf("newest backup missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bdir, "app-20261201.db")); err == nil {
		t.Fatal("oldest backup should have been rotated out")
	}

	// the backup must be a usable database containing the data
	copyDB, err := db.Open(filepath.Join(bdir, "app-20261205.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var n int
	if err := copyDB.QueryRow(`SELECT COUNT(*) FROM boards WHERE title = 'keep me'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("backup content wrong: n=%d err=%v", n, err)
	}
}
