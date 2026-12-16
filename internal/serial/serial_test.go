package serial

import (
	"io"
	"sync"
	"testing"
	"time"
)

// pipePort is an in-memory serial device.
type pipePort struct {
	r      *io.PipeReader
	mu     sync.Mutex
	writes []byte
}

func (p *pipePort) Read(b []byte) (int, error) { return p.r.Read(b) }
func (p *pipePort) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writes = append(p.writes, b...)
	return len(b), nil
}
func (p *pipePort) Close() error { p.r.Close(); return nil }

func TestManager(t *testing.T) {
	r, w := io.Pipe()
	dev := &pipePort{r: r}
	m := &Manager{Open: func(string, Options) (Port, error) { return dev, nil }}
	events := make(chan Event, 4)
	opts := Options{Encoding: "CP437"}
	if err := m.OpenPort("s1", "COM3", opts, func(e Event) { events <- e }); err != nil {
		t.Fatal(err)
	}
	if err := m.OpenPort("s2", "com3", opts, nil); err == nil {
		t.Fatal("second open of the same port allowed")
	}
	text := "W\r"
	if err := m.Write("s2", "COM3", Data{Text: &text}); err != ErrNotOpen {
		t.Fatalf("other session could write: %v", err)
	}
	if err := m.Write("s1", "COM3", Data{Text: &text}); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("12.5 \x82"))
	select {
	case e := <-events:
		if e.Port != "COM3" || e.Text != "12.5 é" || e.Base64 != "MTIuNSCC" {
			t.Fatalf("event = %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	m.CloseAll("s1")
	if err := m.Write("s1", "COM3", Data{Text: &text}); err != ErrNotOpen {
		t.Fatalf("write after close: %v", err)
	}
	select {
	case e := <-events:
		t.Fatalf("error event after deliberate close: %+v", e)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestEncoder(t *testing.T) {
	def, _ := NewEncoder("")
	if b, _ := def.Encode("\x1B@\xE9"); string(b) != "\x1B@\xE9" {
		t.Errorf("default single-byte = %x", b)
	}
	if b, _ := def.Encode("€"); string(b) != "€" {
		t.Errorf("default UTF-8 = %x", b)
	}
	for name, want := range map[string]string{
		"CP437": "\x82", "IBM437": "\x82", "cp850": "\x82",
		"Cp1252": "\xE9", "windows-1252": "\xE9", "ISO-8859-1": "\xE9", "UTF-8": "é",
	} {
		e, err := NewEncoder(name)
		if err != nil {
			t.Errorf("NewEncoder(%q): %v", name, err)
			continue
		}
		if b, _ := e.Encode("é"); string(b) != want {
			t.Errorf("%s: é = %x, want %x", name, b, want)
		}
	}
	greek, _ := NewEncoder("CP1253")
	if b, _ := greek.Encode("Σ中"); string(b) != "\xD3?" {
		t.Errorf("CP1253 = %x", b)
	}
	if _, err := NewEncoder("klingon"); err == nil {
		t.Error("unknown encoding accepted")
	}
	if _, err := (Data{}).bytes(def); err == nil {
		t.Error("empty data accepted")
	}
}
