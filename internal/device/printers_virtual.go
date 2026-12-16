package device

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Virtual printers write each job to a directory, one file per job. They
// exist on every platform (Windows lists them next to real printers when
// enabled) and make end-to-end tests possible without hardware.
type Virtual struct {
	Dir   string
	Names []string
	seq   atomic.Int64
	mu    sync.Mutex
}

func (v *Virtual) Has(name string) bool {
	for _, n := range v.Names {
		if n == name {
			return true
		}
	}
	return false
}

func (v *Virtual) List() ([]string, error) { return append([]string(nil), v.Names...), nil }

func (v *Virtual) Default() (string, error) {
	if len(v.Names) == 0 {
		return "", ErrNoPrinter
	}
	return v.Names[0], nil
}

func (v *Virtual) Details() ([]Detail, error) {
	var out []Detail
	for i, n := range v.Names {
		out = append(out, Detail{Name: n, Driver: "pos4win virtual", Density: 203, Connection: "FILE:" + v.dir(n), Default: i == 0,
			Sizes: []Size{{Name: "80mm roll", In: Dimension{3.15, 11}, MM: Dimension{80, 279.4}}}})
	}
	return out, nil
}

func (v *Virtual) dir(name string) string {
	safe := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' {
			return '_'
		}
		return r
	}, name)
	return filepath.Join(v.Dir, safe)
}

func (v *Virtual) next(name, ext string) (string, error) {
	if !v.Has(name) {
		return "", ErrNoPrinter
	}
	d := v.dir(name)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(d, fmt.Sprintf("job-%06d.%s", v.seq.Add(1), ext)), nil
}

func (v *Virtual) WriteRaw(name, jobName string, data []byte) error {
	p, err := v.next(name, "bin")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

func (v *Virtual) PrintImages(name string, pages []image.Image, o PrintOptions) error {
	copies := max(o.Copies, 1)
	for c := 0; c < copies; c++ {
		for _, img := range pages {
			p, err := v.next(name, "png")
			if err != nil {
				return err
			}
			f, err := os.Create(p)
			if err != nil {
				return err
			}
			err = png.Encode(f, img)
			f.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *Virtual) States(name string) ([]State, error) {
	if !v.Has(name) {
		return nil, ErrNoPrinter
	}
	return PrinterStates(0), nil
}

func (v *Virtual) ClearQueue(name string, jobID int) error {
	if !v.Has(name) {
		return ErrNoPrinter
	}
	return nil
}

// Jobs lists written job files (for tests).
func (v *Virtual) Jobs(name string) []string {
	m, _ := filepath.Glob(filepath.Join(v.dir(name), "job-*"))
	sort.Strings(m)
	return m
}

// Combined overlays virtual printers on a system spooler.
type Combined struct {
	System  Printers // may be nil
	Virtual *Virtual // may be nil
}

func (c Combined) pick(name string) (Printers, error) {
	if c.Virtual != nil && c.Virtual.Has(name) {
		return c.Virtual, nil
	}
	if c.System != nil {
		return c.System, nil
	}
	return nil, ErrNoPrinter
}

func (c Combined) List() ([]string, error) {
	var out []string
	if c.System != nil {
		l, err := c.System.List()
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	if c.Virtual != nil {
		out = append(out, c.Virtual.Names...)
	}
	return out, nil
}

func (c Combined) Default() (string, error) {
	if c.System != nil {
		if d, err := c.System.Default(); err == nil && d != "" {
			return d, nil
		}
	}
	if c.Virtual != nil {
		return c.Virtual.Default()
	}
	return "", ErrNoPrinter
}

func (c Combined) Details() ([]Detail, error) {
	var out []Detail
	if c.System != nil {
		d, err := c.System.Details()
		if err != nil {
			return nil, err
		}
		out = append(out, d...)
	}
	if c.Virtual != nil {
		d, _ := c.Virtual.Details()
		if c.System != nil {
			for i := range d {
				d[i].Default = false
			}
		}
		out = append(out, d...)
	}
	return out, nil
}

func (c Combined) WriteRaw(name, job string, data []byte) error {
	p, err := c.pick(name)
	if err != nil {
		return err
	}
	return p.WriteRaw(name, job, data)
}

func (c Combined) PrintImages(name string, pages []image.Image, o PrintOptions) error {
	p, err := c.pick(name)
	if err != nil {
		return err
	}
	return p.PrintImages(name, pages, o)
}

func (c Combined) States(name string) ([]State, error) {
	p, err := c.pick(name)
	if err != nil {
		return nil, err
	}
	return p.States(name)
}

func (c Combined) ClearQueue(name string, id int) error {
	p, err := c.pick(name)
	if err != nil {
		return err
	}
	return p.ClearQueue(name, id)
}
