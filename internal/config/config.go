// Package config holds pos4win settings, read from pos4win.json in the data
// directory. Every field has a safe default so the file is optional.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Config struct {
	// Port is the single localhost port the tray listens on.
	Port int `json:"port"`

	// MaxPinnedOrigins is how many sites are pinned on first use. Once full,
	// other sites are refused until the pins are reset from the tray. 0
	// disables pinning (any secure-context site may connect).
	MaxPinnedOrigins int `json:"maxPinnedOrigins"`

	// AllowInsecureOrigins accepts plain http:// pages from other hosts.
	AllowInsecureOrigins bool `json:"allowInsecureOrigins"`

	// JobsPerMinute caps print jobs per site, a guard against print bombing.
	JobsPerMinute int `json:"jobsPerMinute"`

	// MaxMessageBytes caps a single WebSocket message (print payload).
	MaxMessageBytes int64 `json:"maxMessageBytes"`

	// Autostart decides whether a start by Windows at sign-in stays. The
	// installer writes the Run key; this switches it off without admin
	// rights or registry changes.
	Autostart bool `json:"autostart"`

	// DataDir is where settings, pairing and logs live. Set at load time.
	DataDir string `json:"-"`
}

func Default() Config {
	return Config{
		Port:             19100,
		MaxPinnedOrigins: 1,
		JobsPerMinute:    120,
		MaxMessageBytes:  64 << 20,
		Autostart:        true,
	}
}

// DefaultDataDir is %APPDATA%\pos4win on Windows, ~/.config/pos4win elsewhere.
func DefaultDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	name := "pos4win"
	return filepath.Join(base, name)
}

// Load reads dir/pos4win.json over the defaults. A missing file is fine.
func Load(dir string) (Config, error) {
	c := Default()
	c.DataDir = dir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return c, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "pos4win.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	c.DataDir = dir
	return c, nil
}

// Save writes the settings to DataDir/pos4win.json.
func (c Config) Save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(c.DataDir, "pos4win.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
