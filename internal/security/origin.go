// Package security implements pos4win's prompt-free, certificate-free
// protection layers. See docs/SECURITY.md for the threat model.
package security

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// AllowedHost reports whether an HTTP Host header names the loopback
// interface. Rejecting every other name defeats DNS rebinding, where an
// attacker's domain is re-pointed at 127.0.0.1 after the page loads.
func AllowedHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// LoopbackPeer reports whether a remote address is on this machine.
func LoopbackPeer(remoteAddr string) bool {
	h, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// NormalizeOrigin canonicalizes an Origin header to scheme://host[:port].
func NormalizeOrigin(origin string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("malformed origin %q", origin)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return scheme + "://" + host, nil
}

// SecureContext reports whether pages from origin run in a browser secure
// context: https, or http on the local machine.
func SecureContext(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := strings.ToLower(u.Hostname())
		return h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1"
	}
	return false
}

// OriginPolicy admits connections without prompting. Non-browser clients
// (no Origin header) are local processes that could reach the printer
// anyway, so they pass. Browser pages must be a secure context, and the first
// MaxPinned distinct sites are pinned on first use; afterwards only pinned
// sites can connect until the pins are reset from the tray.
type OriginPolicy struct {
	MaxPinned     int
	AllowInsecure bool
	path          string

	mu     sync.Mutex
	pinned map[string]time.Time
	// OnPin is called (outside the lock) when a new site is pinned.
	OnPin func(origin string)
}

// NewOriginPolicy loads pins from path (missing file means no pins).
func NewOriginPolicy(path string, maxPinned int, allowInsecure bool) (*OriginPolicy, error) {
	p := &OriginPolicy{MaxPinned: maxPinned, AllowInsecure: allowInsecure, path: path, pinned: map[string]time.Time{}}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &p.pinned); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return p, nil
}

// Check is Admit without pairing: it reports whether a connection from
// origin would be admitted now. Used for CORS preflights, which must never
// pair a site.
func (p *OriginPolicy) Check(origin string) error {
	if origin == "" {
		return nil
	}
	if origin == "null" {
		return errors.New("opaque (null) origins are not allowed")
	}
	o, err := NormalizeOrigin(origin)
	if err != nil {
		return err
	}
	if !p.AllowInsecure && !SecureContext(o) {
		return fmt.Errorf("origin %s is not a secure context (use https)", o)
	}
	if p.MaxPinned <= 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.pinned[o]; !ok {
		return fmt.Errorf("%s is not paired", o)
	}
	return nil
}

// Admit decides on a connection. It returns the normalized origin ("" for
// non-browser clients).
func (p *OriginPolicy) Admit(origin string) (string, error) {
	if origin == "" {
		return "", nil
	}
	if origin == "null" {
		// Opaque origins come from file:// pages and sandboxed iframes, which
		// any website can create; they never get access.
		return "", errors.New("opaque (null) origins are not allowed")
	}
	o, err := NormalizeOrigin(origin)
	if err != nil {
		return "", err
	}
	if !p.AllowInsecure && !SecureContext(o) {
		return "", fmt.Errorf("origin %s is not a secure context (use https)", o)
	}
	if p.MaxPinned <= 0 {
		return o, nil
	}
	p.mu.Lock()
	if _, ok := p.pinned[o]; ok {
		p.mu.Unlock()
		return o, nil
	}
	if len(p.pinned) >= p.MaxPinned {
		p.mu.Unlock()
		return "", fmt.Errorf("pos4win is paired with another site; reset pairing from the pos4win tray menu to use %s", o)
	}
	p.pinned[o] = time.Now().UTC()
	err = p.saveLocked()
	onPin := p.OnPin
	p.mu.Unlock()
	if err != nil {
		return "", fmt.Errorf("saving pairing: %w", err)
	}
	if onPin != nil {
		onPin(o)
	}
	return o, nil
}

// Pinned lists pinned origins, sorted.
func (p *OriginPolicy) Pinned() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.pinned))
	for o := range p.pinned {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

// Reset forgets all pins; the next site to connect is pinned.
func (p *OriginPolicy) Reset() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pinned = map[string]time.Time{}
	return p.saveLocked()
}

func (p *OriginPolicy) saveLocked() error {
	b, err := json.MarshalIndent(p.pinned, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}
