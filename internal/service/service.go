// Package service assembles pos4win without its user interface: the
// localhost server, the API and the security policy.
package service

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"

	"github.com/maussoft/pos4win/internal/api"
	"github.com/maussoft/pos4win/internal/config"
	"github.com/maussoft/pos4win/internal/device"
	"github.com/maussoft/pos4win/internal/security"
	"github.com/maussoft/pos4win/internal/serial"
	"github.com/maussoft/pos4win/internal/server"
	"github.com/maussoft/pos4win/web"
)

// Service is everything except the user interface.
type Service struct {
	Config    config.Config
	Policy    *security.OriginPolicy
	Server    *server.Server
	listeners []net.Listener
	// Notify shows a short message to the user (tray balloon); may be nil.
	// Set it before Run.
	Notify func(title, text string)
	// OnPrint is called after each print job; may be nil. Set it before Run.
	OnPrint func(who, printer string, err error)
}

// New binds the port and prepares the service. version is the pos4win
// release, shown on the status page.
func New(cfg config.Config, version string, virtualPrinters []string) (*Service, error) {
	a := &Service{Config: cfg}
	policy, err := security.NewOriginPolicy(filepath.Join(cfg.DataDir, "paired-sites.json"), cfg.MaxPinnedOrigins, cfg.AllowInsecureOrigins)
	if err != nil {
		return nil, err
	}
	policy.OnPin = func(origin string) {
		log.Printf("paired with %s", origin)
		if a.Notify != nil {
			a.Notify("pos4win paired", "Printing is now enabled for "+origin+". Reset pairing from the tray menu to use another site.")
		}
	}
	a.Policy = policy

	auditFile, err := os.OpenFile(filepath.Join(cfg.DataDir, "print-audit.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	var audit io.Writer = io.Discard
	if err == nil {
		audit = auditFile
	}

	var printers device.Printers = device.Combined{System: device.NewSystem()}
	if len(virtualPrinters) > 0 {
		printers = device.Combined{System: device.NewSystem(),
			Virtual: &device.Virtual{Dir: filepath.Join(cfg.DataDir, "virtual-printers"), Names: virtualPrinters}}
	}
	svc := &api.Services{
		Version:  version,
		Printers: printers,
		Serial:   &serial.Manager{Open: serial.OpenPort, Find: serial.FindPorts},
		Jobs:     security.NewRateLimiter(cfg.JobsPerMinute),
		Audit:    log.New(audit, "", 0),
		OnPrint: func(who, printer string, err error) {
			if a.OnPrint != nil {
				a.OnPrint(who, printer, err)
			}
		},
	}
	router := api.NewRouter()
	api.Register(router, svc)
	a.Server = &server.Server{Port: cfg.Port, Router: router, Policy: policy, MaxMessageBytes: cfg.MaxMessageBytes, Web: web.FS, AppVersion: version}
	a.listeners, err = a.Server.Listen()
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Addr is the bound IPv4 address (useful with port 0 in tests).
func (a *Service) Addr() string { return a.listeners[0].Addr().String() }

// Run serves until ctx ends.
func (a *Service) Run(ctx context.Context) error { return a.Server.Serve(ctx, a.listeners) }
