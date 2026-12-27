//go:build windows

package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/maussoft/pos4win/internal/api"
	"github.com/maussoft/pos4win/internal/config"
	"github.com/maussoft/pos4win/internal/service"
	"github.com/maussoft/pos4win/internal/update"
)

// Options come from the command line.
type Options struct {
	Autostart       bool     // started by Windows at sign-in
	DataDir         string   // "" for %APPDATA%\pos4win
	Port            int      // 0 for the configured port
	VirtualPrinters []string // file-backed printers, for testing
	Demo            bool     // a made-up paired site, for screenshots; nothing is kept
}

const (
	wmTray = co.WM_APP + 1 // from the tray icon

	timerRetry = 1 // the taskbar was not there yet
	timerBusy  = 2 // the amber icon after a job

	cmdReset uint16 = 100 + iota
	cmdStatusPage
	cmdExample
	cmdOpenData
	cmdAutostart
	cmdUpdates
	cmdAbout
	cmdExit
)

// App is the tray program.
type App struct {
	version string
	demo    bool
	cfg     config.Config
	svc     *service.Service
	wnd     *ui.Main
	tray    tray
	busy    bool

	cancel context.CancelFunc
	done   sync.WaitGroup
}

// Run shows the tray icon and serves until the user quits. It returns the
// exit code.
func Run(version string, opts Options) int {
	if opts.Demo {
		return runDemo(version)
	}
	dir := opts.DataDir
	if dir == "" {
		dir = config.DefaultDataDir()
	}
	cfg, err := config.Load(dir)
	if err != nil {
		win.HWND(0).MessageBox("The settings could not be read.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
		return 1
	}
	if opts.Port != 0 {
		cfg.Port = opts.Port
	}
	setupLog(cfg.DataDir)

	a := &App{version: version, cfg: cfg}
	if opts.Autostart && !a.autostart() {
		return 0 // switched off in the menu
	}
	if !singleInstance() {
		if !opts.Autostart {
			win.HWND(0).MessageBox(appName+" is already running. Its icon is in the notification area.", appName, co.MB_ICONINFORMATION)
		}
		return 0
	}
	a.svc, err = service.New(cfg, version, opts.VirtualPrinters)
	if err != nil {
		log.Print(err)
		if !opts.Autostart {
			win.HWND(0).MessageBox(appName+" could not start.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
		}
		return 1
	}
	log.Printf("%s %s listening on ws://localhost:%d", appName, version, cfg.Port)
	return a.run()
}

// run makes the window and handles its messages until the user quits.
func (a *App) run() int {
	a.wnd = ui.NewMain(ui.OptsMain().
		Title(appName).
		ClassName(appName).
		ClassIconId(iconApp).
		Style(co.WS_POPUP).
		ExStyle(co.WS_EX_TOOLWINDOW).
		Size(0, 0).
		CmdShow(co.SW_HIDE))
	a.events()
	return a.wnd.RunAsMain()
}

func setupLog(dir string) {
	f, err := os.OpenFile(filepath.Join(dir, "pos4win.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(f)
	}
}

// singleInstance reports whether this is the only pos4win of the session.
// The mutex is kept until the program ends.
func singleInstance() bool {
	_, err := windows.CreateMutex(nil, false, utf16Ptr(`Local\`+appName))
	return !errors.Is(err, windows.ERROR_ALREADY_EXISTS)
}

func (a *App) events() {
	on := a.wnd.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		a.tray.load(a.wnd.Hwnd())
		a.svc.Notify = func(title, text string) {
			a.wnd.UiThread(func() { a.tray.balloon(title, text) })
		}
		a.svc.OnPrint = func(who, printer string, err error) {
			a.wnd.UiThread(func() { a.printed(who, printer, err) })
		}
		ctx, cancel := context.WithCancel(context.Background())
		a.cancel = cancel
		a.done.Go(func() {
			if err := a.svc.Run(ctx); err != nil {
				log.Print(err)
				a.wnd.UiThread(func() {
					a.msgBox(appName+" stopped.\n\n"+err.Error(), co.MB_ICONEXCLAMATION)
					a.wnd.Hwnd().DestroyWindow()
				})
			}
		})
		a.refresh()
		return 0
	})
	on.Wm(wmTray, func(p ui.Wm) uintptr {
		switch co.WM(uint32(p.LParam) & 0xffff) {
		case co.WM_LBUTTONUP, co.WM_RBUTTONUP, co.WM_CONTEXTMENU:
			a.showMenu()
		}
		return 0
	})
	// Explorer started again, and its taskbar lost the icons.
	if created, err := win.RegisterWindowMessage("TaskbarCreated"); err == nil {
		on.Wm(created, func(ui.Wm) uintptr {
			a.tray.added = false
			a.refresh()
			return 0
		})
	}
	on.WmTimer(timerRetry, func() { a.refresh() })
	on.WmTimer(timerBusy, func() {
		a.wnd.Hwnd().KillTimer(timerBusy)
		a.busy = false
		a.refresh()
	})
	on.Wm(co.WM_QUERYENDSESSION, func(ui.Wm) uintptr { return 1 })
	on.Wm(co.WM_ENDSESSION, func(p ui.Wm) uintptr {
		if p.WParam != 0 {
			// The session ends, or the installer closes the program to
			// replace it.
			a.wnd.Hwnd().DestroyWindow()
		}
		return 0
	})
	on.WmDestroy(func() {
		a.tray.remove()
		if a.cancel != nil {
			a.cancel()
			a.done.Wait()
		}
	})
}

// refresh shows the state in the icon. While Windows starts the taskbar may
// not be there yet; a timer then tries again.
func (a *App) refresh() {
	state, tip := trayReady, fmt.Sprintf("%s - ready on localhost:%d", appName, a.cfg.Port)
	pinned := a.svc.Policy.Pinned()
	switch {
	case a.busy:
		state, tip = trayBusy, appName+" - printing"
	case a.cfg.MaxPinnedOrigins > 0 && len(pinned) == 0:
		state, tip = trayIdle, appName+" - waiting for a site to pair"
	case len(pinned) == 1:
		tip = appName + " - " + pinned[0]
	}
	h := a.wnd.Hwnd()
	if a.tray.show(state, tip) {
		h.KillTimer(timerRetry)
	} else {
		h.SetTimer(timerRetry, 2000)
	}
}

func (a *App) printed(_, printer string, err error) {
	if err != nil {
		a.tray.balloon("Printing failed", fmt.Sprintf("%s: %v", printer, err))
	}
	a.busy = true
	a.refresh()
	a.wnd.Hwnd().SetTimer(timerBusy, 1500)
}

func (a *App) owner() ui.Parent { return a.wnd }

func (a *App) msgBox(text string, flags co.MB) co.ID {
	ret, _ := a.wnd.Hwnd().MessageBox(text, appName, flags|co.MB_SETFOREGROUND)
	return ret
}

func (a *App) showMenu() {
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer menu.DestroyMenu()

	grey := co.MF_STRING | co.MF_GRAYED
	appendMenu(menu, grey, 1, fmt.Sprintf("%s %s on localhost:%d", appName, a.version, a.cfg.Port))
	appendMenu(menu, grey, 2, fmt.Sprintf("Connections: %d", a.svc.Server.Sessions()))
	appendMenu(menu, co.MF_SEPARATOR, 0, "")
	pinned := a.svc.Policy.Pinned()
	switch {
	case a.cfg.MaxPinnedOrigins <= 0:
		appendMenu(menu, grey, 3, "Pairing is off: any https site may print")
	case len(pinned) == 0:
		appendMenu(menu, grey, 3, "Not paired: the next site to connect is paired")
	default:
		for i, o := range pinned {
			appendMenu(menu, grey, uint16(10+i), "Paired with "+o)
		}
	}
	reset := co.MF_STRING
	if len(pinned) == 0 {
		reset |= co.MF_GRAYED
	}
	appendMenu(menu, reset, cmdReset, "Reset pairing")
	appendMenu(menu, co.MF_SEPARATOR, 0, "")
	appendMenu(menu, co.MF_STRING, cmdStatusPage, "Open status page")
	appendMenu(menu, co.MF_STRING, cmdExample, "Open example page")
	appendMenu(menu, co.MF_STRING, cmdOpenData, "Open data folder")
	auto := co.MF_STRING
	if a.autostart() {
		auto |= co.MF_CHECKED
	}
	appendMenu(menu, auto, cmdAutostart, "Start when I sign in")
	appendMenu(menu, co.MF_SEPARATOR, 0, "")
	appendMenu(menu, co.MF_STRING, cmdUpdates, "Check for updates...")
	appendMenu(menu, co.MF_STRING, cmdAbout, "About "+appName)
	appendMenu(menu, co.MF_STRING, cmdExit, "Exit")

	h := a.wnd.Hwnd()
	pt, _ := win.GetCursorPos()
	h.SetForegroundWindow()
	id, _ := menu.TrackPopupMenu(co.TPM_RETURNCMD|co.TPM_RIGHTBUTTON, int(pt.X), int(pt.Y), h)
	h.PostMessage(co.WM_NULL, 0, 0)

	switch uint16(id) {
	case cmdReset:
		if a.msgBox("Forget the paired site?\n\nThe next site that connects to "+appName+" is paired and can print.",
			co.MB_YESNO|co.MB_ICONQUESTION) == co.ID_YES {
			if err := a.svc.Policy.Reset(); err != nil {
				a.msgBox(err.Error(), co.MB_ICONEXCLAMATION)
			}
			a.refresh()
		}
	case cmdStatusPage:
		shellOpen(a.url())
	case cmdExample:
		shellOpen(a.url() + "example")
	case cmdOpenData:
		shellOpen(a.cfg.DataDir)
	case cmdAutostart:
		if a.demo {
			a.cfg.Autostart = !a.cfg.Autostart
		} else if err := a.setAutostart(!a.autostart()); err == nil {
			err = a.cfg.Save()
			if err != nil {
				a.msgBox("The setting could not be saved.\n\n"+err.Error(), co.MB_ICONEXCLAMATION)
			}
		} else {
			a.msgBox(err.Error(), co.MB_ICONEXCLAMATION)
		}
	case cmdUpdates:
		a.checkForUpdates()
	case cmdAbout:
		a.showAbout()
	case cmdExit:
		h.DestroyWindow()
	}
}

// url is the address of the pages of the server.
func (a *App) url() string {
	if a.demo {
		return "http://" + a.svc.Addr() + "/"
	}
	return fmt.Sprintf("http://localhost:%d/", a.cfg.Port)
}

func shellOpen(target string) {
	windows.ShellExecute(0, utf16Ptr("open"), utf16Ptr(target), nil, nil, windows.SW_SHOWNORMAL)
}

func (a *App) showAbout() {
	ver := "Version " + a.version
	if !update.IsRelease(a.version) {
		ver = "Development build (" + a.version + ")"
	}
	a.msgBox(fmt.Sprintf("%s\n%s (API level %d)\n\nPrinting and serial ports for web applications on Windows.\n\n"+
		"© %d %s (author: Maurits van der Schee)\nReleased under the MIT License.\n\n%s",
		appName, ver, api.Level, max(time.Now().Year(), 2026), author, repoURL), co.MB_ICONINFORMATION)
}

// installed reports whether this is the copy the MSI installed, in
// %LOCALAPPDATA%\Programs\pos4win, and not a portable exe.
func installed() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName)
	return strings.EqualFold(filepath.Clean(filepath.Dir(exe)), filepath.Clean(dir))
}

// checkForUpdates runs from the menu; see updatecheck.go.
func (a *App) checkForUpdates() {
	checkUpdates(updateHooks{
		version: a.version,
		owner:   a.owner,
		modal:   func(o *ui.VarOptsModal) *ui.Modal { return ui.NewModal(a.owner(), o) },
		msgBox:  a.msgBox,
		note:    "Printing stops for a moment.",
		quit:    func() { a.wnd.Hwnd().DestroyWindow() },
	})
}

// The start at sign-in. The installer writes the command to the Run key of
// the user, so that uninstalling removes it; the setting then decides
// whether a start by Windows stays. A portable copy has no installer and
// writes the command itself.
const (
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartFlag = "--autostart"
)

func autostartCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" ` + autostartFlag
}

func (a *App) autostart() bool {
	if a.demo || installed() {
		return a.cfg.Autostart
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(appName)
	return err == nil && strings.EqualFold(v, autostartCommand())
}

// setAutostart changes it; the caller saves the settings.
func (a *App) setAutostart(on bool) error {
	if installed() {
		a.cfg.Autostart = on
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		a.cfg.Autostart = true
		return k.SetStringValue(appName, autostartCommand())
	}
	if err := k.DeleteValue(appName); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}
