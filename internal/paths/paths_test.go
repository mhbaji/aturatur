package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCreatesFolders(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	abs, err := Ensure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(AttachmentsDir(abs)); err != nil || !st.IsDir() {
		t.Fatalf("attachments dir missing: %v", err)
	}
}

func TestDataDirUsesEnvOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom")
	t.Setenv(EnvDataDir, want)
	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
