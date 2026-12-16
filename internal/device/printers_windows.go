//go:build windows

package device

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"syscall"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"github.com/rodrigocfd/windigo/wstr"
	"golang.org/x/sys/windows"
)

// Windigo covers GDI but not the spooler API, so winspool.drv is bound here.
var (
	winspool                = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrintersW       = winspool.NewProc("EnumPrintersW")
	procGetDefaultPrinterW  = winspool.NewProc("GetDefaultPrinterW")
	procOpenPrinterW        = winspool.NewProc("OpenPrinterW")
	procClosePrinter        = winspool.NewProc("ClosePrinter")
	procStartDocPrinterW    = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter       = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter    = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter      = winspool.NewProc("EndPagePrinter")
	procWritePrinter        = winspool.NewProc("WritePrinter")
	procGetPrinterW         = winspool.NewProc("GetPrinterW")
	procEnumJobsW           = winspool.NewProc("EnumJobsW")
	procSetJobW             = winspool.NewProc("SetJobW")
	procDeviceCapabilitiesW = winspool.NewProc("DeviceCapabilitiesW")
	procDocumentPropertiesW = winspool.NewProc("DocumentPropertiesW")
)

const (
	printerEnumLocal       = 0x2
	printerEnumConnections = 0x4
	jobControlDelete       = 5
	dcPaperNames           = 16
	dcPapers               = 2
	dcPaperSize            = 3
	dcBinNames             = 12
	dcEnumResolutions      = 13
	dmOutBuffer            = 2
	dmInBuffer             = 8
	dmOrientationField     = 0x1
	errorInvalidDatatype   = syscall.Errno(1804)
)

type printerInfo2 struct {
	ServerName, PrinterName, ShareName, PortName, DriverName, Comment, Location           *uint16
	DevMode                                                                               uintptr
	SepFile, PrintProcessor, Datatype, Parameters                                         *uint16
	SecurityDescriptor                                                                    uintptr
	Attributes, Priority, DefaultPriority, StartTime, UntilTime, Status, Jobs, AveragePPM uint32
}

type jobInfo1 struct {
	JobID                                                              uint32
	PrinterName, MachineName, UserName, Document, Datatype, StatusText *uint16
	Status, Priority, Position, TotalPages, PagesPrinted               uint32
	Submitted                                                          [8]uint16
}

type docInfo1 struct {
	DocName, OutputFile, Datatype *uint16
}

func u16(p *uint16) string {
	if p == nil {
		return ""
	}
	return windows.UTF16PtrToString(p)
}

func ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// Spooler is the Windows print spooler.
type Spooler struct{}

func NewSystem() Printers { return Spooler{} }

func enumPrinters() ([]printerInfo2, []byte, error) {
	var needed, returned uint32
	flags := uintptr(printerEnumLocal | printerEnumConnections)
	procEnumPrintersW.Call(flags, 0, 2, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil, nil, nil
	}
	buf := make([]byte, needed)
	r, _, err := procEnumPrintersW.Call(flags, 0, 2, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, nil, fmt.Errorf("EnumPrinters: %v", err)
	}
	infos := unsafe.Slice((*printerInfo2)(unsafe.Pointer(&buf[0])), returned)
	return infos, buf, nil // buf keeps the strings alive
}

func (Spooler) List() ([]string, error) {
	infos, buf, err := enumPrinters()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(infos))
	for _, p := range infos {
		out = append(out, u16(p.PrinterName))
	}
	_ = buf
	return out, nil
}

func (Spooler) Default() (string, error) {
	var n uint32
	procGetDefaultPrinterW.Call(0, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return "", nil
	}
	b := make([]uint16, n)
	r, _, err := procGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", fmt.Errorf("GetDefaultPrinter: %v", err)
	}
	return windows.UTF16ToString(b), nil
}

func deviceCaps(name, port string, capability int, out unsafe.Pointer) int {
	r, _, _ := procDeviceCapabilitiesW.Call(uintptr(unsafe.Pointer(ptr(name))), uintptr(unsafe.Pointer(ptr(port))),
		uintptr(capability), uintptr(out), 0)
	return int(int32(r))
}

func (s Spooler) Details() ([]Detail, error) {
	infos, buf, err := enumPrinters()
	if err != nil {
		return nil, err
	}
	def, _ := s.Default()
	out := make([]Detail, 0, len(infos))
	for _, p := range infos {
		name, port := u16(p.PrinterName), u16(p.PortName)
		d := Detail{Name: name, Driver: u16(p.DriverName), Connection: port, Default: name == def}
		if n := deviceCaps(name, port, dcEnumResolutions, nil); n > 0 {
			res := make([]int32, 2*n)
			deviceCaps(name, port, dcEnumResolutions, unsafe.Pointer(&res[0]))
			for i := 0; i < n; i++ {
				d.Density = max(d.Density, int(res[2*i]))
			}
		}
		if n := deviceCaps(name, port, dcBinNames, nil); n > 0 {
			names := make([]uint16, 24*n)
			deviceCaps(name, port, dcBinNames, unsafe.Pointer(&names[0]))
			for i := 0; i < n; i++ {
				d.Trays = append(d.Trays, windows.UTF16ToString(names[24*i:24*i+24]))
			}
		}
		if n := deviceCaps(name, port, dcPaperNames, nil); n > 0 && n < 4096 {
			names := make([]uint16, 64*n)
			sizes := make([]int32, 2*n) // POINT in tenths of a millimetre
			deviceCaps(name, port, dcPaperNames, unsafe.Pointer(&names[0]))
			if deviceCaps(name, port, dcPaperSize, unsafe.Pointer(&sizes[0])) == n {
				for i := 0; i < n; i++ {
					wmm, hmm := float64(sizes[2*i])/10, float64(sizes[2*i+1])/10
					d.Sizes = append(d.Sizes, Size{Name: windows.UTF16ToString(names[64*i : 64*i+64]),
						MM: Dimension{wmm, hmm}, In: Dimension{wmm / 25.4, hmm / 25.4}})
				}
			}
		}
		out = append(out, d)
	}
	_ = buf
	return out, nil
}

func openPrinter(name string) (windows.Handle, error) {
	var h windows.Handle
	r, _, err := procOpenPrinterW.Call(uintptr(unsafe.Pointer(ptr(name))), uintptr(unsafe.Pointer(&h)), 0)
	if r == 0 {
		if errors.Is(err, windows.ERROR_INVALID_PRINTER_NAME) {
			return 0, ErrNoPrinter
		}
		return 0, fmt.Errorf("OpenPrinter %q: %v", name, err)
	}
	return h, nil
}

func closePrinter(h windows.Handle) { procClosePrinter.Call(uintptr(h)) }

// WriteRaw spools bytes unchanged with the RAW datatype. Printers on v4 (XPS) drivers
// reject RAW; XPS_PASS is tried next, which those drivers pass through.
func (Spooler) WriteRaw(name, jobName string, data []byte) error {
	h, err := openPrinter(name)
	if err != nil {
		return err
	}
	defer closePrinter(h)
	if jobName == "" {
		jobName = "pos4win"
	}
	var r uintptr
	for _, dt := range []string{"RAW", "XPS_PASS"} {
		di := docInfo1{DocName: ptr(jobName), Datatype: ptr(dt)}
		r, _, err = procStartDocPrinterW.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&di)))
		if r != 0 || !errors.Is(err, errorInvalidDatatype) {
			break
		}
	}
	if r == 0 {
		return fmt.Errorf("StartDocPrinter: %v", err)
	}
	defer procEndDocPrinter.Call(uintptr(h))
	if r, _, err := procStartPagePrinter.Call(uintptr(h)); r == 0 {
		return fmt.Errorf("StartPagePrinter: %v", err)
	}
	defer procEndPagePrinter.Call(uintptr(h))
	for len(data) > 0 {
		chunk := data
		if len(chunk) > 1<<20 {
			chunk = chunk[:1<<20]
		}
		var written uint32
		r, _, err := procWritePrinter.Call(uintptr(h), uintptr(unsafe.Pointer(&chunk[0])), uintptr(len(chunk)), uintptr(unsafe.Pointer(&written)))
		if r == 0 {
			return fmt.Errorf("WritePrinter: %v", err)
		}
		if written == 0 {
			return errors.New("WritePrinter wrote nothing")
		}
		data = data[written:]
	}
	return nil
}

// devMode returns the printer's default DEVMODE (with driver-private bytes),
// optionally switched to landscape.
func devMode(h windows.Handle, name string, landscape bool) []byte {
	n, _, _ := procDocumentPropertiesW.Call(0, uintptr(h), uintptr(unsafe.Pointer(ptr(name))), 0, 0, 0)
	if int32(n) <= 0 {
		return nil
	}
	buf := make([]byte, n)
	r, _, _ := procDocumentPropertiesW.Call(0, uintptr(h), uintptr(unsafe.Pointer(ptr(name))),
		uintptr(unsafe.Pointer(&buf[0])), 0, dmOutBuffer)
	if int32(r) < 0 {
		return nil
	}
	if landscape {
		dm := (*win.DEVMODE)(unsafe.Pointer(&buf[0]))
		dm.Fields |= co.DM(dmOrientationField)
		dm.Printer().Orientation = co.DMORIENT_LANDSCAPE
	}
	return buf
}

// PrintImages draws each image on its own page through GDI (windigo).
func (Spooler) PrintImages(name string, pages []image.Image, o PrintOptions) error {
	h, err := openPrinter(name)
	if err != nil {
		return err
	}
	dmBuf := devMode(h, name, o.Landscape)
	closePrinter(h)
	var dm *win.DEVMODE
	if len(dmBuf) > 0 {
		dm = (*win.DEVMODE)(unsafe.Pointer(&dmBuf[0]))
	}
	hdc, err := win.CreateDC("WINSPOOL", name, dm)
	if err != nil {
		return fmt.Errorf("CreateDC %q: %v", name, err)
	}
	defer hdc.DeleteDC()

	jobName := o.JobName
	if jobName == "" {
		jobName = "pos4win"
	}
	var di win.DOCINFO
	di.SetCbSize()
	di.LpszDocName = wstr.EncodeToPtr(jobName)
	if err := hdc.StartDoc(&di); err != nil {
		return fmt.Errorf("StartDoc: %v", err)
	}
	dpiX := float64(hdc.GetDeviceCaps(co.GDC_LOGPIXELSX))
	dpiY := float64(hdc.GetDeviceCaps(co.GDC_LOGPIXELSY))
	offX := float64(hdc.GetDeviceCaps(co.GDC_PHYSICALOFFSETX))
	offY := float64(hdc.GetDeviceCaps(co.GDC_PHYSICALOFFSETY))
	physW := float64(hdc.GetDeviceCaps(co.GDC_PHYSICALWIDTH))
	physH := float64(hdc.GetDeviceCaps(co.GDC_PHYSICALHEIGHT))

	copies := max(o.Copies, 1)
	for c := 0; c < copies; c++ {
		for _, img := range pages {
			if err := hdc.StartPage(); err != nil {
				hdc.AbortDoc()
				return fmt.Errorf("StartPage: %v", err)
			}
			// Area in device pixels, relative to the printable origin.
			left := o.MarginLeft*dpiX - offX
			top := o.MarginTop*dpiY - offY
			areaW := physW - (o.MarginLeft+o.MarginRight)*dpiX
			areaH := physH - (o.MarginTop+o.MarginBottom)*dpiY
			if o.Width > 0 {
				areaW = o.Width * dpiX
			}
			if o.Height > 0 {
				areaH = o.Height * dpiY
			}
			b := img.Bounds()
			w, hgt := float64(b.Dx()), float64(b.Dy())
			switch {
			case o.Width > 0 && o.Height == 0: // the height follows
				w, hgt = areaW, hgt*areaW/w
			case o.Height > 0 && o.Width == 0:
				w, hgt = w*areaH/hgt, areaH
			case o.Fit || o.Width > 0:
				s := min(areaW/w, areaH/hgt)
				w, hgt = w*s, hgt*s
			default:
				density := o.DPI
				if density <= 0 {
					density = 96
				}
				w, hgt = w*dpiX/density, hgt*dpiY/density
			}
			if err := drawImage(hdc, img, int32(max(left, 0)), int32(max(top, 0)), int32(w), int32(hgt)); err != nil {
				hdc.AbortDoc()
				return err
			}
			if err := hdc.EndPage(); err != nil {
				hdc.AbortDoc()
				return fmt.Errorf("EndPage: %v", err)
			}
		}
	}
	return hdc.EndDoc()
}

func drawImage(hdc win.HDC, img image.Image, x, y, w, h int32) error {
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	// Composite onto white: printers have no alpha channel.
	draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Over)
	// 32 bpp top-down BGRA for StretchDIBits.
	px := rgba.Pix
	for i := 0; i+3 < len(px); i += 4 {
		px[i], px[i+2] = px[i+2], px[i]
	}
	var bmi win.BITMAPINFO
	bmi.BmiHeader.SetBiSize()
	bmi.BmiHeader.Width = int32(b.Dx())
	bmi.BmiHeader.Height = -int32(b.Dy())
	bmi.BmiHeader.Planes = 1
	bmi.BmiHeader.BitCount = co.BITCOUNT_32
	bmi.BmiHeader.Compression = co.BI_RGB
	_, err := hdc.StretchDIBits(win.POINT{X: x, Y: y}, win.SIZE{Cx: w, Cy: h},
		win.POINT{}, win.SIZE{Cx: int32(b.Dx()), Cy: int32(b.Dy())},
		&px[0], &bmi, co.DIB_COLORS_RGB, co.ROP_SRCCOPY)
	if err != nil {
		return fmt.Errorf("StretchDIBits: %v", err)
	}
	return nil
}

func (Spooler) States(name string) ([]State, error) {
	h, err := openPrinter(name)
	if err != nil {
		return nil, err
	}
	defer closePrinter(h)
	var needed uint32
	procGetPrinterW.Call(uintptr(h), 2, 0, 0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 {
		return nil, errors.New("GetPrinter failed")
	}
	buf := make([]byte, needed)
	r, _, err := procGetPrinterW.Call(uintptr(h), 2, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)))
	if r == 0 {
		return nil, fmt.Errorf("GetPrinter: %v", err)
	}
	info := (*printerInfo2)(unsafe.Pointer(&buf[0]))
	states := PrinterStates(info.Status)

	jobs, jbuf, err := enumJobs(h)
	if err == nil {
		for _, j := range jobs {
			s := JobState(j.Status)
			s.JobID = int(j.JobID)
			s.JobName = u16(j.Document)
			states = append(states, s)
		}
	}
	_ = jbuf
	return states, nil
}

func enumJobs(h windows.Handle) ([]jobInfo1, []byte, error) {
	var needed, returned uint32
	procEnumJobsW.Call(uintptr(h), 0, 1024, 1, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil, nil, nil
	}
	buf := make([]byte, needed)
	r, _, err := procEnumJobsW.Call(uintptr(h), 0, 1024, 1, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, nil, fmt.Errorf("EnumJobs: %v", err)
	}
	return unsafe.Slice((*jobInfo1)(unsafe.Pointer(&buf[0])), returned), buf, nil
}

func (Spooler) ClearQueue(name string, jobID int) error {
	h, err := openPrinter(name)
	if err != nil {
		return err
	}
	defer closePrinter(h)
	ids := []uint32{uint32(jobID)}
	if jobID <= 0 {
		jobs, _, err := enumJobs(h)
		if err != nil {
			return err
		}
		ids = ids[:0]
		for _, j := range jobs {
			ids = append(ids, j.JobID)
		}
	}
	for _, id := range ids {
		if r, _, err := procSetJobW.Call(uintptr(h), uintptr(id), 0, 0, jobControlDelete); r == 0 {
			return fmt.Errorf("cancel job %d: %v", id, err)
		}
	}
	return nil
}
