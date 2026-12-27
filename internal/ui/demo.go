//go:build windows

package ui

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"

	"github.com/maussoft/pos4win/internal/config"
	"github.com/maussoft/pos4win/internal/service"
)

// runDemo is pos4win with --demo, to make a screenshot: paired with a site
// that is made up, and with a virtual printer. It can run next to the real
// one: it has a data folder of its own among the temporary files, emptied at
// every start, and listens on a port that is free and not on the one it
// shows. The settings of the user are not read or changed.
func runDemo(version string) int {
	fail := func(err error) int {
		win.HWND(0).MessageBox("The demo could not start.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
		return 1
	}
	log.SetOutput(io.Discard)
	cfg := config.Default()
	cfg.DataDir = filepath.Join(os.TempDir(), appName+"-demo")
	os.RemoveAll(cfg.DataDir)
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fail(err)
	}
	pins, err := json.Marshal(map[string]time.Time{"https://shop.example.com": time.Now()})
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "paired-sites.json"), pins, 0o600); err != nil {
		return fail(err)
	}
	a := &App{version: version, demo: true, cfg: cfg}
	cfg.Port = 0 // any that is free
	if a.svc, err = service.New(cfg, version, []string{"Receipt Printer"}); err != nil {
		return fail(err)
	}
	return a.run()
}
