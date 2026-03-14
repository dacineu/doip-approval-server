package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/dacineu/doip-approval-server/internal/server"
)

func main() {
	wsPort := flag.String("ws-port", ":8443", "WebSocket port for approval requests")
	adminPort := flag.String("admin-port", ":8080", "HTTP admin API port")
	strict := flag.String("strict", "", "Comma-separated list of strict fields (initial)")
	staticDir := flag.String("gui-dir", "", "Directory containing GUI static files (served at /)")
	configFile := flag.String("config", "", "Path to JSON config file for dynamic strict fields")
	flag.Parse()

	// Parse strict fields
	strictFields := []string{}
	if *strict != "" {
		strictFields = strings.Split(*strict, ",")
	}

	logger := log.New(os.Stdout, "[doip] ", log.Flags())

	// Create server
	srv := server.New(strictFields, *staticDir, logger, *configFile)

	// Start admin server
	go func() {
		logger.Printf("admin API listening on %s", *adminPort)
		if err := http.ListenAndServe(*adminPort, srv); err != nil {
			logger.Fatalf("admin server stopped: %v", err)
		}
	}()

	// Start WebSocket+static server
	go func() {
		logger.Printf("approval WebSocket endpoint on %s/approval and /ws", *wsPort)
		if err := http.ListenAndServe(*wsPort, srv); err != nil {
			logger.Fatalf("approval server stopped: %v", err)
		}
	}()

	// Wait for interrupt
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	logger.Println("shutting down...")
	// Close server resources (stops config watcher, etc.)
	srv.Close()
	// Give goroutines a moment to clean up
	time.Sleep(500 * time.Millisecond)
}
