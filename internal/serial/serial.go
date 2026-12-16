// Package serial gives pages access to COM ports (scales, pole displays,
// scanners). Received bytes are passed on as they are read.
package serial

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Options configure a port. Zero values mean 9600 8N1 without flow control.
type Options struct {
	BaudRate    int     `json:"baudRate"`
	DataBits    int     `json:"dataBits"`
	StopBits    float64 `json:"stopBits"`    // 1, 1.5 or 2
	Parity      string  `json:"parity"`      // none, odd, even, mark, space
	FlowControl string  `json:"flowControl"` // none, rtscts, xonxoff
	Encoding    string  `json:"encoding"`    // code page of text sent and received
}

func (o *Options) withDefaults() {
	if o.BaudRate == 0 {
		o.BaudRate = 9600
	}
	if o.DataBits == 0 {
		o.DataBits = 8
	}
	if o.StopBits == 0 {
		o.StopBits = 1
	}
	if o.Parity == "" {
		o.Parity = "none"
	}
	if o.FlowControl == "" {
		o.FlowControl = "none"
	}
}

// Port is an opened serial device.
type Port interface {
	io.ReadWriteCloser
}

// Manager tracks open ports across sessions. A port belongs to the session
// that opened it.
type Manager struct {
	Open  func(name string, o Options) (Port, error) // platform specific
	Find  func() ([]string, error)
	mu    sync.Mutex
	ports map[string]*openPort
}

type openPort struct {
	port   Port
	owner  string
	enc    *Encoder
	closed chan struct{}
}

// Event is what a page receives: bytes read, or an error after which the
// port is closed.
type Event struct {
	Port   string `json:"port"`
	Text   string `json:"text,omitempty"`
	Base64 string `json:"base64,omitempty"`
	Error  string `json:"error,omitempty"`
}

var ErrNotOpen = errors.New("the port is not open")

func (m *Manager) OpenPort(owner, name string, o Options, emit func(Event)) error {
	o.withDefaults()
	enc, err := NewEncoder(o.Encoding)
	if err != nil {
		return err
	}
	key := strings.ToUpper(name)
	m.mu.Lock()
	if m.ports == nil {
		m.ports = map[string]*openPort{}
	}
	if _, ok := m.ports[key]; ok {
		m.mu.Unlock()
		return fmt.Errorf("%s is already open", name)
	}
	m.mu.Unlock()
	p, err := m.Open(name, o)
	if err != nil {
		return err
	}
	op := &openPort{port: p, owner: owner, enc: enc, closed: make(chan struct{})}
	m.mu.Lock()
	m.ports[key] = op
	m.mu.Unlock()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				emit(Event{Port: name, Text: enc.Decode(buf[:n]), Base64: base64.StdEncoding.EncodeToString(buf[:n])})
			}
			if err != nil {
				select {
				case <-op.closed:
				default:
					emit(Event{Port: name, Error: err.Error()})
					m.ClosePort(owner, name)
				}
				return
			}
		}
	}()
	return nil
}

func (m *Manager) get(owner, name string) (*openPort, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.ports[strings.ToUpper(name)]
	if !ok || op.owner != owner {
		return nil, ErrNotOpen
	}
	return op, nil
}

// Write sends data; text is encoded with the port's encoding.
func (m *Manager) Write(owner, name string, d Data) error {
	op, err := m.get(owner, name)
	if err != nil {
		return err
	}
	data, err := d.bytes(op.enc)
	if err != nil {
		return err
	}
	_, err = op.port.Write(data)
	return err
}

func (m *Manager) ClosePort(owner, name string) error {
	key := strings.ToUpper(name)
	m.mu.Lock()
	op, ok := m.ports[key]
	if !ok || op.owner != owner {
		m.mu.Unlock()
		return ErrNotOpen
	}
	delete(m.ports, key)
	m.mu.Unlock()
	close(op.closed)
	return op.port.Close()
}

// CloseAll closes every port of an owner (session end).
func (m *Manager) CloseAll(owner string) {
	m.mu.Lock()
	var names []string
	for n, op := range m.ports {
		if op.owner == owner {
			names = append(names, n)
		}
	}
	m.mu.Unlock()
	for _, n := range names {
		m.ClosePort(owner, n)
	}
}
