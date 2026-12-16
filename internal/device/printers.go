// Package device talks to printers. printers_windows.go uses the Windows
// spooler (winspool) and GDI through windigo; printers_virtual.go provides
// file-backed virtual printers used for development and tests.
package device

import (
	"errors"
	"image"
)

// Size is a paper size.
type Size struct {
	Name string    `json:"name"`
	In   Dimension `json:"in"`
	MM   Dimension `json:"mm"`
}

type Dimension struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Detail describes one printer (printers.list).
type Detail struct {
	Name       string   `json:"name"`
	Driver     string   `json:"driver"`
	Density    int      `json:"density"`
	Connection string   `json:"connection"`
	Default    bool     `json:"default"`
	Trays      []string `json:"trays,omitempty"`
	Sizes      []Size   `json:"sizes,omitempty"`
}

// PrintOptions control printing through the driver (GDI).
type PrintOptions struct {
	JobName   string
	Copies    int
	Landscape bool
	Fit       bool
	// Margins in inches.
	MarginTop, MarginRight, MarginBottom, MarginLeft float64
	// Width/Height of the output in inches; 0 means fit the printable area.
	Width, Height float64
	// DPI of the source image when not fitting; 0 means 96.
	DPI float64
}

// State is a printer or job state.
type State struct {
	EventType  string `json:"eventType"` // PRINTER or JOB
	StatusText string `json:"statusText"`
	Severity   string `json:"severity"`
	StatusCode int64  `json:"statusCode"`
	JobID      int    `json:"jobId,omitempty"`
	JobName    string `json:"jobName,omitempty"`
}

// Printers is the spooler abstraction.
type Printers interface {
	List() ([]string, error)
	Default() (string, error)
	Details() ([]Detail, error)
	// WriteRaw sends bytes to the printer unchanged, past the driver.
	WriteRaw(printer, jobName string, data []byte) error
	// PrintImages prints one image per page through the driver.
	PrintImages(printer string, pages []image.Image, o PrintOptions) error
	// States reports the current printer flags and queued jobs.
	States(printer string) ([]State, error)
	// ClearQueue cancels one job (jobID > 0) or every job.
	ClearQueue(printer string, jobID int) error
}

var ErrNoPrinter = errors.New("printer not found")
