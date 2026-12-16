package security

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAllowedHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:8182": true, "127.0.0.1:8182": true, "[::1]:8182": true, "LOCALHOST": true,
		"localhost.:8182":   true,
		"evil.example:8182": false, "127.0.0.1.nip.io:8182": false, "192.168.1.5:8182": false, "": false,
	} {
		if got := AllowedHost(host); got != want {
			t.Errorf("AllowedHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestNormalizeAndSecureContext(t *testing.T) {
	cases := []struct {
		in, norm string
		secure   bool
	}{
		{"https://Shop.Example.com", "https://shop.example.com", true},
		{"https://shop.example.com:443", "https://shop.example.com", true},
		{"https://shop.example.com:8443", "https://shop.example.com:8443", true},
		{"http://localhost:3000", "http://localhost:3000", true},
		{"http://pos.localhost", "http://pos.localhost", true},
		{"http://127.0.0.1:80", "http://127.0.0.1", true},
		{"http://shop.example.com", "http://shop.example.com", false},
		{"http://192.168.1.10", "http://192.168.1.10", false},
	}
	for _, c := range cases {
		n, err := NormalizeOrigin(c.in)
		if err != nil || n != c.norm {
			t.Errorf("NormalizeOrigin(%q) = %q, %v; want %q", c.in, n, err, c.norm)
		}
		if SecureContext(n) != c.secure {
			t.Errorf("SecureContext(%q) = %v", n, !c.secure)
		}
	}
}

func TestOriginPolicyPinning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pins.json")
	p, err := NewOriginPolicy(path, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	var pinned []string
	p.OnPin = func(o string) { pinned = append(pinned, o) }

	if o, err := p.Admit(""); err != nil || o != "" {
		t.Fatalf("non-browser client refused: %v", err)
	}
	if _, err := p.Admit("null"); err == nil {
		t.Fatal("opaque origin admitted")
	}
	if _, err := p.Admit("http://shop.example.com"); err == nil {
		t.Fatal("insecure origin admitted")
	}
	if o, err := p.Admit("https://shop.example.com"); err != nil || o != "https://shop.example.com" {
		t.Fatalf("first site refused: %v", err)
	}
	if _, err := p.Admit("https://shop.example.com:443"); err != nil {
		t.Fatalf("pinned site refused: %v", err)
	}
	if _, err := p.Admit("https://evil.example"); err == nil || !strings.Contains(err.Error(), "paired") {
		t.Fatalf("second site admitted: %v", err)
	}
	if len(pinned) != 1 {
		t.Fatalf("OnPin called %d times", len(pinned))
	}

	// Pins survive a restart.
	p2, err := NewOriginPolicy(path, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Admit("https://evil.example"); err == nil {
		t.Fatal("pin lost after reload")
	}
	if err := p2.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Admit("https://evil.example"); err != nil {
		t.Fatalf("after reset: %v", err)
	}

	open, _ := NewOriginPolicy(filepath.Join(t.TempDir(), "x.json"), 0, false)
	for _, o := range []string{"https://a.example", "https://b.example"} {
		if _, err := open.Admit(o); err != nil {
			t.Fatalf("pinning disabled but %s refused: %v", o, err)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	r := NewRateLimiter(2)
	now := time.Unix(0, 0)
	r.now = func() time.Time { return now }
	if r.Allow("a", 1) != nil || r.Allow("a", 1) != nil {
		t.Fatal("budget refused")
	}
	if r.Allow("a", 1) == nil {
		t.Fatal("over budget allowed")
	}
	if r.Allow("b", 1) != nil {
		t.Fatal("keys not independent")
	}
	now = now.Add(30 * time.Second)
	if r.Allow("a", 1) != nil {
		t.Fatal("budget not refilled")
	}
}

func TestCheckNeverPairs(t *testing.T) {
	p, _ := NewOriginPolicy(filepath.Join(t.TempDir(), "pins.json"), 1, false)
	if err := p.Check("https://evil.example"); err == nil {
		t.Fatal("unpaired site passes Check")
	}
	if len(p.Pinned()) != 0 {
		t.Fatal("Check paired a site")
	}
	p.Admit("https://shop.example")
	if err := p.Check("https://shop.example"); err != nil {
		t.Fatalf("paired site fails Check: %v", err)
	}
}
