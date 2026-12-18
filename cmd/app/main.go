// Command app is the AturAtur desktop program: local server + WebView window.
package main

import (
	"context"
	"errors"
	"log"

	"aturatur/internal/app"
	"aturatur/internal/paths"
	"aturatur/internal/shell"
)

func main() {
	release, err := shell.AcquireSingleInstance()
	if err != nil {
		if errors.Is(err, shell.ErrAlreadyRunning) {
			shell.Message(shell.Title, "AturAtur sudah berjalan.")
			return
		}
		log.Fatal(err)
	}
	defer release()

	dataDir, err := paths.DataDir()
	if err != nil {
		shell.Message(shell.Title, "Folder data tidak dapat ditulis.\n"+
			"Letakkan AturAtur di folder biasa (bukan Program Files).\n\n"+err.Error())
		log.Fatal(err)
	}

	srv, err := app.Start(context.Background(), dataDir, 0) // 0 = any free port
	if err != nil {
		shell.Message(shell.Title, "Gagal memulai AturAtur:\n"+err.Error())
		log.Fatal(err)
	}
	defer srv.Close()

	if err := shell.Run(srv.URL); err != nil {
		log.Print(err)
	}
}
