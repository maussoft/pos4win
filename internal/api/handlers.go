package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/maussoft/pos4win/internal/device"
	"github.com/maussoft/pos4win/internal/security"
	"github.com/maussoft/pos4win/internal/serial"
)

// Level is the API level, raised when methods or parameters change.
const Level = 1

// Services are the capabilities behind the API.
type Services struct {
	Version  string // the pos4win release
	Printers device.Printers
	Serial   *serial.Manager
	Jobs     *security.RateLimiter
	// Audit receives one line per print job; may be nil.
	Audit *log.Logger
	// OnPrint is called after each job (tray activity); may be nil.
	OnPrint func(who, printer string, err error)
	// StatusInterval is how often watched printers are polled.
	StatusInterval time.Duration
}

// Register installs every method on the router.
func Register(r *Router, svc *Services) {
	w := &watchers{svc: svc, subs: map[string]*watch{}}

	r.Handle("version", func(*Session, json.RawMessage) (any, error) {
		return map[string]any{"version": svc.Version, "api": Level}, nil
	})

	// --- printers -------------------------------------------------------
	r.Handle("printers.list", func(*Session, json.RawMessage) (any, error) {
		d, err := svc.Printers.Details()
		if d == nil {
			d = []device.Detail{}
		}
		return d, err
	})
	r.Handle("printers.status", func(s *Session, params json.RawMessage) (any, error) {
		var p struct {
			Printer string `json:"printer"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return svc.Printers.States(p.Printer)
	})
	r.Handle("printers.watch", w.start)
	r.Handle("printers.unwatch", func(s *Session, _ json.RawMessage) (any, error) { w.stop(s.ID); return nil, nil })
	r.Handle("printers.cancel", func(s *Session, params json.RawMessage) (any, error) {
		var p struct {
			Printer string `json:"printer"`
			JobID   int    `json:"jobId"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return nil, svc.Printers.ClearQueue(p.Printer, p.JobID)
	})
	r.HandleOrdered("print", svc.print)
	r.HandleOrdered("printRaw", svc.printRaw)

	// --- serial ---------------------------------------------------------
	type portParams struct {
		Port    string         `json:"port"`
		Options serial.Options `json:"options"`
		serial.Data
	}
	r.Handle("serial.list", func(*Session, json.RawMessage) (any, error) {
		ports, err := svc.Serial.Find()
		if ports == nil {
			ports = []string{}
		}
		return ports, err
	})
	r.Handle("serial.open", func(s *Session, params json.RawMessage) (any, error) {
		var p portParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		s.OnClose(func() { svc.Serial.CloseAll(s.ID) })
		return nil, svc.Serial.OpenPort(s.ID, p.Port, p.Options, func(e serial.Event) { s.Emit(EventSerial, e) })
	})
	r.HandleOrdered("serial.write", func(s *Session, params json.RawMessage) (any, error) {
		var p portParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return nil, svc.Serial.Write(s.ID, p.Port, p.Data)
	})
	r.Handle("serial.close", func(s *Session, params json.RawMessage) (any, error) {
		var p portParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return nil, svc.Serial.ClosePort(s.ID, p.Port)
	})
}

func who(s *Session) string {
	if s.Origin == "" {
		return "local client"
	}
	return s.Origin
}

// printRaw sends bytes to the printer exactly as given, past the driver:
// printer commands such as ESC/POS or ZPL, or the cash drawer kick.
func (svc *Services) printRaw(s *Session, params json.RawMessage) (any, error) {
	var p struct {
		Printer string `json:"printer"`
		Base64  string `json:"base64"`
		JobName string `json:"jobName"`
	}
	if err := decode(params, &p); err != nil {
		return nil, err
	}
	if p.Printer == "" {
		return nil, paramsError{errors.New("no printer given")}
	}
	data, err := base64.StdEncoding.DecodeString(p.Base64)
	if err != nil {
		return nil, paramsError{fmt.Errorf("invalid base64: %v", err)}
	}
	if len(data) == 0 {
		return nil, paramsError{errors.New("no data given")}
	}
	if err := svc.Jobs.Allow(who(s), 1); err != nil {
		return nil, err
	}
	err = svc.Printers.WriteRaw(p.Printer, p.JobName, data)
	svc.audit(s, p.Printer, fmt.Sprintf("%d raw bytes", len(data)), err)
	return nil, err
}

// margins is a number or {top, right, bottom, left}.
type margins struct{ Top, Right, Bottom, Left float64 }

func (m *margins) UnmarshalJSON(b []byte) error {
	var all float64
	if json.Unmarshal(b, &all) == nil {
		*m = margins{all, all, all, all}
		return nil
	}
	type plain margins
	return json.Unmarshal(b, (*plain)(m))
}

// print prints images, one per page, through the printer driver.
func (svc *Services) print(s *Session, params json.RawMessage) (any, error) {
	var p struct {
		Printer     string   `json:"printer"`
		Images      []string `json:"images"` // base64, one per page
		Copies      int      `json:"copies"`
		JobName     string   `json:"jobName"`
		Orientation string   `json:"orientation"` // portrait (default) or landscape
		Fit         *bool    `json:"fit"`         // scale to the page (default true)
		Units       string   `json:"units"`       // in (default) or mm
		Width       float64  `json:"width"`
		Height      float64  `json:"height"`
		Margins     margins  `json:"margins"`
		DPI         float64  `json:"dpi"` // of the image when not fitting (default 96)
	}
	if err := decode(params, &p); err != nil {
		return nil, err
	}
	if p.Printer == "" {
		return nil, paramsError{errors.New("no printer given")}
	}
	if len(p.Images) == 0 {
		return nil, paramsError{errors.New("no images given")}
	}
	inch := func(v float64) float64 { return v }
	switch strings.ToLower(p.Units) {
	case "", "in":
	case "mm":
		inch = func(v float64) float64 { return v / 25.4 }
	default:
		return nil, paramsError{fmt.Errorf("units must be in or mm, not %q", p.Units)}
	}
	var pages []image.Image
	for i, b64 := range p.Images {
		img, err := device.DecodeImage(b64)
		if err != nil {
			return nil, paramsError{fmt.Errorf("images[%d]: %w", i, err)}
		}
		pages = append(pages, img)
	}
	if err := svc.Jobs.Allow(who(s), 1); err != nil {
		return nil, err
	}
	o := device.PrintOptions{
		JobName: p.JobName, Copies: p.Copies, DPI: p.DPI,
		Landscape: strings.EqualFold(p.Orientation, "landscape"),
		Fit:       p.Fit == nil || *p.Fit,
		Width:     inch(p.Width), Height: inch(p.Height),
		MarginTop: inch(p.Margins.Top), MarginRight: inch(p.Margins.Right),
		MarginBottom: inch(p.Margins.Bottom), MarginLeft: inch(p.Margins.Left),
	}
	err := svc.Printers.PrintImages(p.Printer, pages, o)
	svc.audit(s, p.Printer, fmt.Sprintf("%d pages", len(pages)), err)
	return nil, err
}

func (svc *Services) audit(s *Session, dest, size string, err error) {
	if svc.OnPrint != nil {
		svc.OnPrint(who(s), dest, err)
	}
	if svc.Audit == nil {
		return
	}
	status := "ok"
	if err != nil {
		status = "error: " + err.Error()
	}
	svc.Audit.Printf("%s job to %q (%s) from %s: %s", time.Now().Format(time.RFC3339), dest, size, who(s), status)
}

// --- printer watching ---------------------------------------------------

type watchers struct {
	svc  *Services
	mu   sync.Mutex
	subs map[string]*watch // by session
}

type watch struct {
	stop chan struct{}
	last map[string]string // printer -> states last sent
}

// PrinterEvent is a state of a watched printer or of one of its jobs.
type PrinterEvent struct {
	Printer string `json:"printer"`
	device.State
}

func (w *watchers) start(s *Session, _ json.RawMessage) (any, error) {
	w.stop(s.ID)
	sub := &watch{stop: make(chan struct{}), last: map[string]string{}}
	w.mu.Lock()
	w.subs[s.ID] = sub
	w.mu.Unlock()
	s.OnClose(func() { w.stop(s.ID) })
	interval := w.svc.StatusInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			w.poll(s, sub) // the first poll sends the current states
			select {
			case <-sub.stop:
				return
			case <-s.Context().Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil, nil
}

func (w *watchers) stop(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if sub, ok := w.subs[id]; ok {
		close(sub.stop)
		delete(w.subs, id)
	}
}

// poll sends the states of the printers that changed since the last poll.
func (w *watchers) poll(s *Session, sub *watch) {
	names, err := w.svc.Printers.List()
	if err != nil {
		return
	}
	for _, name := range names {
		states, err := w.svc.Printers.States(name)
		if err != nil {
			states = []device.State{{EventType: "PRINTER", StatusText: "NOT_AVAILABLE", Severity: "FATAL"}}
		}
		fp, _ := json.Marshal(states)
		if sub.last[name] == string(fp) {
			continue
		}
		sub.last[name] = string(fp)
		for _, st := range states {
			s.Emit(EventPrinter, PrinterEvent{Printer: name, State: st})
		}
	}
}
