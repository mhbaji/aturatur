package db

import (
	"context"
	"path/filepath"
	"testing"

	"aturatur/migrations"
)

func TestMigrateIsIdempotentAndSchemaWorks(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	for i := 0; i < 2; i++ { // second run must be a no-op
		if err := Migrate(ctx, d, migrations.FS); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	res, err := d.ExecContext(ctx, `INSERT INTO boards (title) VALUES ('Test')`)
	if err != nil {
		t.Fatal(err)
	}
	boardID, _ := res.LastInsertId()
	res, err = d.ExecContext(ctx, `INSERT INTO lists (board_id, title, position) VALUES (?, 'Todo', 1)`, boardID)
	if err != nil {
		t.Fatal(err)
	}
	listID, _ := res.LastInsertId()
	if _, err := d.ExecContext(ctx, `INSERT INTO cards (list_id, title, position) VALUES (?, 'Card', 1)`, listID); err != nil {
		t.Fatal(err)
	}

	// Foreign keys must be on: deleting the board cascades to lists and cards.
	if _, err := d.ExecContext(ctx, `DELETE FROM boards WHERE id = ?`, boardID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM cards`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("cascade delete failed, %d cards left", n)
	}
}
