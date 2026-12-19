// Package opener opens an http(s) address in the user's default web browser and
// local files or folders in their default application.
package opener

import (
	"errors"
	"os"
	"os/exec"
	"runtime"

	"aturatur/internal/attach"
)

// ErrPathMissing: the file or folder is not there (moved, deleted, drive not connected).
var ErrPathMissing = errors.New("path does not exist")

// Open launches the default browser for rawURL. Only plain http(s) links are
// allowed, so an attachment can never start a program through a custom scheme.
func Open(rawURL string) error {
	u, err := attach.CleanURL(rawURL)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap the child; the browser keeps running on its own
	return nil
}

// OpenPath opens a local file or folder with its default application. The path
// is checked again here, whatever the caller did: it must be an absolute Windows
// path (or UNC path), must not be a launchable type, and must exist.
func OpenPath(raw string) error {
	kind, p, _, err := attach.CleanTarget(raw)
	if err != nil {
		return err
	}
	if kind != "path" {
		return attach.ErrInvalidTarget
	}
	if _, err := os.Stat(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrPathMissing
		}
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
