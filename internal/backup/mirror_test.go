package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func has(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestMirrorDir(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "att"), filepath.Join(root, "bk", "att")
	day := 24 * time.Hour
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	keep := 7 * day

	// missing source folder is fine and creates the mirror folder
	if err := MirrorDir(src, dst, t0, keep); err != nil {
		t.Fatal(err)
	}

	write(t, src, "aaa", "one")
	write(t, src, "bbb", "two")
	if err := MirrorDir(src, dst, t0, keep); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"aaa", "bbb"} {
		if !has(dst, n) {
			t.Fatalf("%s must be copied", n)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "aaa")); string(b) != "one" {
		t.Fatalf("content: %q", b)
	}
	if has(dst, "aaa.part") {
		t.Fatal("no temporary file may remain")
	}

	// bbb is deleted from the source on day 2; the mirror keeps it for 7 more days
	os.Remove(filepath.Join(src, "bbb"))
	if err := MirrorDir(src, dst, t0.Add(1*day), keep); err != nil {
		t.Fatal(err)
	}
	if !has(dst, "bbb") {
		t.Fatal("deleted attachment must survive in the mirror for a week")
	}
	if err := MirrorDir(src, dst, t0.Add(7*day), keep); err != nil { // 6 days after it was last seen
		t.Fatal(err)
	}
	if !has(dst, "bbb") {
		t.Fatal("still inside the grace period")
	}
	if err := MirrorDir(src, dst, t0.Add(9*day), keep); err != nil { // 8 days after it was last seen
		t.Fatal(err)
	}
	if has(dst, "bbb") {
		t.Fatal("must be removed after the grace period")
	}
	if !has(dst, "aaa") {
		t.Fatal("a file still in the source must never be pruned, however old")
	}

	// a file whose size changed is copied again
	write(t, src, "aaa", "longer content")
	if err := MirrorDir(src, dst, t0.Add(10*day), keep); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "aaa")); string(b) != "longer content" {
		t.Fatalf("recopy: %q", b)
	}
}
