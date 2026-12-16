//go:build !windows

package serial

import (
	"os"
	"path/filepath"
	"sort"
)

// FindPorts lists common tty device nodes (development use only).
func FindPorts() ([]string, error) {
	var out []string
	for _, pat := range []string{"/dev/ttyS*", "/dev/ttyUSB*", "/dev/ttyACM*", "/dev/cu.*"} {
		m, _ := filepath.Glob(pat)
		out = append(out, m...)
	}
	sort.Strings(out)
	return out, nil
}

// OpenPort opens a device node as-is; line settings are not applied outside
// Windows, which is enough for pseudo terminals in tests.
func OpenPort(name string, o Options) (Port, error) {
	return os.OpenFile(name, os.O_RDWR, 0)
}
