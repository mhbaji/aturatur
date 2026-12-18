// Command server runs AturAtur headless (no window) for development in a browser.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"aturatur/internal/app"
	"aturatur/internal/paths"
)

func main() {
	port := flag.Int("port", 8080, "port to listen on (127.0.0.1 only)")
	dataFlag := flag.String("data", "", "data folder (default: ./data)")
	flag.Parse()

	dir := *dataFlag
	if dir == "" {
		dir = "data"
	}
	dataDir, err := paths.Ensure(dir)
	if err != nil {
		log.Fatal(err)
	}

	srv, err := app.Start(context.Background(), dataDir, *port)
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	fmt.Println("AturAtur dev server:", srv.URL, "| data:", dataDir)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
}
