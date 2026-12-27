// Command pos4win lets web applications print and use serial ports on
// Windows point of sale terminals. It lives in the notification area and
// web pages reach it over ws://localhost:19100.
//
//	pos4win [--autostart] [--port N] [--data-dir DIR] [--virtual-printer NAME]...
//
// --autostart is how Windows starts it when the user signs in: it does not
// stay when that is switched off in the menu, and it does not complain when
// it is running already. --virtual-printer adds a printer that saves each
// page to a PNG file in the data folder, for trying pos4win without a printer.
package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"

	"github.com/maussoft/pos4win/internal/ui"
)

// version is set at build time by release.sh (-ldflags -X main.version=...).
var version = "dev"

const usage = "Usage: pos4win [--autostart] [--port N] [--data-dir DIR] [--virtual-printer NAME]... | --demo"

func main() {
	var opts ui.Options
	args := os.Args[1:]
	value := func(i *int) string {
		if *i+1 >= len(args) {
			fail("missing value for " + args[*i])
		}
		*i++
		return args[*i]
	}
	for i := 0; i < len(args); i++ {
		switch strings.ToLower(strings.TrimLeft(args[i], "-/")) {
		case "autostart":
			opts.Autostart = true
		case "demo":
			opts.Demo = true
		case "port":
			p, err := strconv.Atoi(value(&i))
			if err != nil || p <= 0 || p > 65535 {
				fail("invalid port")
			}
			opts.Port = p
		case "data-dir":
			opts.DataDir = value(&i)
		case "virtual-printer":
			opts.VirtualPrinters = append(opts.VirtualPrinters, value(&i))
		default:
			fail("Unknown argument " + args[i])
		}
	}
	runtime.LockOSThread() // the Win32 GUI is single-threaded
	os.Exit(ui.Run(version, opts))
}

func fail(text string) {
	win.HWND(0).MessageBox(text+"\n\n"+usage, "pos4win", co.MB_ICONEXCLAMATION)
	os.Exit(1)
}
