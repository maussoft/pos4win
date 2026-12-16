//go:build !windows

// On other systems pos4win runs without a user interface and only with
// virtual printers. That is for development and the end-to-end tests:
//
//	go run ./cmd/pos4win --virtual-printer "Receipt Printer"
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/maussoft/pos4win/internal/config"
	"github.com/maussoft/pos4win/internal/service"
)

var version = "dev"

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func main() {
	dataDir := flag.String("data-dir", config.DefaultDataDir(), "folder for settings, pairing and logs")
	port := flag.Int("port", 0, "listening port (default from pos4win.json, else 19100)")
	var virtual listFlag
	flag.Var(&virtual, "virtual-printer", "add a file-backed printer with this name (repeatable)")
	flag.Parse()

	cfg, err := config.Load(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if *port != 0 {
		cfg.Port = *port
	}
	if len(virtual) == 0 {
		fmt.Fprintln(os.Stderr, "pos4win: no printers outside Windows; add --virtual-printer NAME")
	}
	svc, err := service.New(cfg, version, virtual)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("pos4win %s listening on ws://localhost:%d (data in %s)", version, cfg.Port, cfg.DataDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := svc.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
