//go:build windows

// Package ui is what the user sees of pos4win: the icon in the notification
// area with its menu. There is no main window; a hidden one receives the
// messages.
package ui

import (
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
)

const (
	appName = "pos4win"
	repoURL = "https://github.com/maussoft/pos4win"
	author  = "Maussoft B.V."
)

// Icon resources, see winres/winres.json.
const (
	iconApp  = 1 // green printer: ready, paired with a site
	iconIdle = 2 // grey printer: waiting for a site to pair
	iconBusy = 3 // amber printer: a job is being printed
)

// Win32 functions that windigo does not wrap.
var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	procAppendMenuW = user32.NewProc("AppendMenuW")
	procLoadImageW  = user32.NewProc("LoadImageW")
	procDestroyIcon = user32.NewProc("DestroyIcon")
)

func utf16Ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func appendMenu(m win.HMENU, flags co.MF, id uint16, text string) {
	var p *uint16
	if text != "" {
		p = utf16Ptr(text)
	}
	procAppendMenuW.Call(uintptr(m), uintptr(flags), uintptr(id), uintptr(unsafe.Pointer(p)))
}
