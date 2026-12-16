//go:build windows

package serial

import (
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// FindPorts lists COM ports from HKLM\HARDWARE\DEVICEMAP\SERIALCOMM.
func FindPorts() ([]string, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return []string{}, nil // no serial hardware at all
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out, nil
}

type comPort struct{ h windows.Handle }

// OpenPort opens and configures a COM port. Reads block until data arrives
// (or 100 ms pass with data pending), which suits a reader goroutine.
func OpenPort(name string, o Options) (Port, error) {
	o.withDefaults()
	path := name
	if !strings.HasPrefix(path, `\\.\`) {
		path = `\\.\` + name
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("Unable to open port %s: %v", name, err)
	}
	var dcb windows.DCB
	dcb.DCBlength = uint32(unsafe.Sizeof(dcb))
	if err := windows.GetCommState(h, &dcb); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("GetCommState %s: %v", name, err)
	}
	dcb.BaudRate = uint32(o.BaudRate)
	dcb.ByteSize = uint8(o.DataBits)
	switch o.StopBits {
	case 1.5:
		dcb.StopBits = windows.ONE5STOPBITS
	case 2:
		dcb.StopBits = windows.TWOSTOPBITS
	default:
		dcb.StopBits = windows.ONESTOPBIT
	}
	switch strings.ToUpper(o.Parity) {
	case "ODD":
		dcb.Parity = windows.ODDPARITY
	case "EVEN":
		dcb.Parity = windows.EVENPARITY
	case "MARK":
		dcb.Parity = windows.MARKPARITY
	case "SPACE":
		dcb.Parity = windows.SPACEPARITY
	default:
		dcb.Parity = windows.NOPARITY
	}
	// DCB bit fields: fBinary=bit0, fParity=bit1, fOutxCtsFlow=bit2,
	// fOutX=bit8, fInX=bit9, fDtrControl=bits4-5, fRtsControl=bits12-13.
	const (
		fBinary       = 1 << 0
		fParity       = 1 << 1
		fOutxCtsFlow  = 1 << 2
		fDtrEnable    = 1 << 4
		fOutX         = 1 << 8
		fInX          = 1 << 9
		fRtsEnable    = 1 << 12
		fRtsHandshake = 2 << 12
	)
	flags := uint32(fBinary | fDtrEnable)
	if dcb.Parity != windows.NOPARITY {
		flags |= fParity
	}
	fc := strings.ToUpper(o.FlowControl)
	switch {
	case strings.HasPrefix(fc, "RTSCTS"):
		flags |= fOutxCtsFlow | fRtsHandshake
	case strings.HasPrefix(fc, "XONXOFF"):
		flags |= fOutX | fInX | fRtsEnable
	default:
		flags |= fRtsEnable
	}
	dcb.Flags = flags
	if err := windows.SetCommState(h, &dcb); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("SetCommState %s: %v", name, err)
	}
	to := windows.CommTimeouts{
		ReadIntervalTimeout:        0xFFFFFFFF,
		ReadTotalTimeoutMultiplier: 0xFFFFFFFF,
		ReadTotalTimeoutConstant:   100,
		WriteTotalTimeoutConstant:  5000,
	}
	if err := windows.SetCommTimeouts(h, &to); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("SetCommTimeouts %s: %v", name, err)
	}
	return &comPort{h: h}, nil
}

func (c *comPort) Read(b []byte) (int, error) {
	for {
		var n uint32
		if err := windows.ReadFile(c.h, b, &n, nil); err != nil {
			return 0, err
		}
		if n > 0 {
			return int(n), nil
		}
		// Timeout with no data: poll again. Close() makes ReadFile fail.
	}
}

func (c *comPort) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(c.h, b, &n, nil)
	return int(n), err
}

func (c *comPort) Close() error {
	windows.CancelIoEx(c.h, nil)
	return windows.CloseHandle(c.h)
}
