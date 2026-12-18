// Package paths resolves where AturAtur keeps its data.
//
// The data folder lives next to the executable (portable mode). For development
// it can be overridden with the ATURATUR_DATA environment variable.
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// EnvDataDir overrides the data folder location (development only).
const EnvDataDir = "ATURATUR_DATA"

// ErrNotWritable is returned when the data folder cannot be created or written.
var ErrNotWritable = errors.New("data directory is not writable")

// DataDir returns the absolute path of the data folder, creating it if needed.
func DataDir() (string, error) {
	dir := os.Getenv(EnvDataDir)
	if dir == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("locate executable: %w", err)
		}
		dir = filepath.Join(filepath.Dir(exe), "data")
	}
	return Ensure(dir)
}

// Ensure creates dir (and the attachments subfolder) and verifies it is writable.
func Ensure(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(abs, "attachments"), 0o755); err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	probe, err := os.CreateTemp(abs, ".write-test-*")
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	probe.Close()
	os.Remove(probe.Name())
	return abs, nil
}

// DBFile returns the path of the SQLite database inside dataDir.
func DBFile(dataDir string) string { return filepath.Join(dataDir, "app.db") }

// AttachmentsDir returns the folder where uploaded files are stored.
func AttachmentsDir(dataDir string) string { return filepath.Join(dataDir, "attachments") }

// BackupsDir returns the folder for the daily database copies.
func BackupsDir(dataDir string) string { return filepath.Join(dataDir, "backups") }

// BackupAttachmentsDir returns the mirror of the attachments folder inside the backups.
func BackupAttachmentsDir(dataDir string) string {
	return filepath.Join(BackupsDir(dataDir), "attachments")
}
