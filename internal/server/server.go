// Package server is the localhost HTTP + WebSocket listener.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/maussoft/pos4win/internal/api"
	"github.com/maussoft/pos4win/internal/security"
)

type Server struct {
	Port            int
	Router          *api.Router
	Policy          *security.OriginPolicy
	MaxMessageBytes int64
	// Web holds pos4win.js and pos4win-loader.js.
	Web fs.FS
	// AppVersion is the pos4win release.
	AppVersion string

	sessions atomic.Int64
	httpSrv  []*http.Server
	mu       sync.Mutex
	open     map[*api.Session]*websocket.Conn
}

// Listen binds the loopback addresses only. IPv6 is optional (it may be
// disabled on the machine); IPv4 is required.
func (s *Server) Listen() ([]net.Listener, error) {
	port := strconv.Itoa(s.Port)
	l4, err := net.Listen("tcp4", "127.0.0.1:"+port)
	if err != nil {
		return nil, fmt.Errorf("listening on 127.0.0.1:%s: %w (is pos4win already running?)", port, err)
	}
	ls := []net.Listener{l4}
	if l6, err := net.Listen("tcp6", "[::1]:"+port); err == nil {
		ls = append(ls, l6)
	}
	return ls, nil
}

// Serve runs until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ls []net.Listener) error {
	s.open = map[*api.Session]*websocket.Conn{}
	errc := make(chan error, len(ls))
	for _, l := range ls {
		hs := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second,
			BaseContext: func(net.Listener) context.Context { return ctx }}
		s.httpSrv = append(s.httpSrv, hs)
		go func(l net.Listener) { errc <- hs.Serve(l) }(l)
	}
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, hs := range s.httpSrv {
			hs.Shutdown(sctx)
		}
		s.mu.Lock()
		for _, c := range s.open {
			c.Close(websocket.StatusGoingAway, "pos4win is shutting down")
		}
		s.mu.Unlock()
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// Sessions is the number of live connections.
func (s *Server) Sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Layer 1: only this machine, only under a loopback host name. The Host
	// check defeats DNS rebinding; the peer check is defence in depth.
	if !security.LoopbackPeer(r.RemoteAddr) || !security.AllowedHost(r.Host) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch {
	case r.Method == http.MethodOptions:
		s.preflight(w, r)
	case isUpgrade(r):
		s.websocket(w, r)
	case r.URL.Path == "/pos4win.js" || r.URL.Path == "/pos4win-loader.js" || r.URL.Path == "/example.js":
		s.script(w, r)
	case r.URL.Path == "/example":
		s.example(w, r)
	case r.URL.Path == "/":
		s.status(w, r)
	default:
		http.NotFound(w, r)
	}
}

func isUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// preflight answers Local Network Access preflights for pages that may
// connect, without pairing them.
func (s *Server) preflight(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if err := s.Policy.Check(origin); err != nil || origin == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origin)
	h.Set("Access-Control-Allow-Methods", "GET")
	h.Set("Access-Control-Allow-Private-Network", "true")
	h.Set("Access-Control-Allow-Local-Network", "true")
	h.Set("Vary", "Origin")
	w.WriteHeader(http.StatusNoContent)
}

// script serves the client library. It is public code, so any page may load
// it; it carries no secrets. It is never cached so a tray update ships new
// client code on the next page load.
func (s *Server) script(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.Web, strings.TrimPrefix(r.URL.Path, "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Access-Control-Allow-Origin", "*")
	w.Write(b)
}

// example serves the example page, which uses every feature. It is served
// by the tray itself, so it connects without pairing (see self).
func (s *Server) example(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.Web, "example.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
		"img-src 'self' data: blob:; connect-src 'self' ws://"+r.Host+"; frame-ancestors 'none'")
	w.Write(b)
}

// self reports whether a page was served by this tray: its origin is the
// address the tray answers on. Only the tray serves that origin, so such a
// page (the example) needs no pairing and does not use it up.
func self(r *http.Request, origin string) bool {
	return origin != "" && strings.EqualFold(origin, "http://"+r.Host)
}

var statusPage = template.Must(template.New("status").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>pos4win</title>
<style>body{font:15px/1.5 system-ui,sans-serif;max-width:40em;margin:3em auto;padding:0 1em;color:#222}
code{background:#f3f3f3;padding:.1em .3em;border-radius:3px}</style></head><body>
<h1>pos4win {{.AppVersion}}</h1>
<p>Print service for this computer, API level {{.Level}}, listening on <code>ws://localhost:{{.Port}}</code>.</p>
<p>Try every feature on the <a href="/example">example page</a>.</p>
<p>Client library: <a href="/pos4win.js">/pos4win.js</a> (loader: <a href="/pos4win-loader.js">/pos4win-loader.js</a>)</p>
<p>Active connections: {{.Sessions}}</p>
</body></html>`))

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	statusPage.Execute(w, map[string]any{"Level": api.Level, "AppVersion": s.AppVersion, "Port": s.Port, "Sessions": s.Sessions()})
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) websocket(w http.ResponseWriter, r *http.Request) {
	var origin string
	var admitErr error
	if o := r.Header.Get("Origin"); self(r, o) {
		origin = o
	} else {
		origin, admitErr = s.Policy.Admit(o)
	}
	// Origin was checked by Policy; the library's same-origin check would
	// refuse every web page, so it is turned off here.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	if s.MaxMessageBytes > 0 {
		c.SetReadLimit(s.MaxMessageBytes)
	}
	ctx := r.Context()
	var wmu sync.Mutex
	write := func(b []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, b)
	}
	sess := api.NewSession(ctx, newID(), origin, write)
	defer sess.Close()

	if admitErr != nil {
		// Refused pages get a working socket that answers every call with
		// the reason, so the page can show something useful, then closes.
		log.Printf("refused connection from %q: %v", r.Header.Get("Origin"), admitErr)
		refuse(ctx, c, write, admitErr)
		return
	}

	s.mu.Lock()
	s.open[sess] = c
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.open, sess)
		s.mu.Unlock()
	}()
	log.Printf("session %s connected (origin %q)", sess.ID, origin)
	for {
		typ, msg, err := c.Read(ctx)
		if err != nil {
			log.Printf("session %s closed: %v", sess.ID, websocket.CloseStatus(err))
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		s.Router.Serve(sess, msg)
	}
}
