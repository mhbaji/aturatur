//go:build !windows

package shell

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
)

// ErrAlreadyRunning mirrors the Windows build.
var ErrAlreadyRunning = errors.New("AturAtur is already running")

// AcquireSingleInstance is a no-op outside Windows (AturAtur targets Windows).
func AcquireSingleInstance() (func(), error) { return func() {}, nil }

// Run has no native window on this OS: print the URL and wait for Ctrl+C.
func Run(url string) error {
	fmt.Println("AturAtur is running at", url, "(press Ctrl+C to stop)")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
	return nil
}

// Message prints to stderr.
func Message(title, text string) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, text) }
