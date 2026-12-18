// Package opener opens an http(s) address in the user's default web browser.
package opener

import (
	"os/exec"
	"runtime"

	"aturatur/internal/attach"
)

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
