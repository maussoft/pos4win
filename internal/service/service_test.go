package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/maussoft/pos4win/internal/config"
)

func startApp(t *testing.T) (*Service, string, context.Context) {
	t.Helper()
	cfg := config.Default()
	cfg.Port = 0
	cfg.DataDir = t.TempDir()
	app, err := New(cfg, "test", []string{"Receipt Printer"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { app.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return app, app.Addr(), ctx
}

type client struct {
	t *testing.T
	c *websocket.Conn
}

func dial(t *testing.T, ctx context.Context, addr, origin string) *client {
	t.Helper()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	c, _, err := websocket.Dial(ctx, "ws://"+addr+"/", &websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return &client{t, c}
}

func (cl *client) send(v any) {
	b, _ := json.Marshal(v)
	if err := cl.c.Write(context.Background(), websocket.MessageText, b); err != nil {
		cl.t.Fatal(err)
	}
}

func (cl *client) read() map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, b, err := cl.c.Read(ctx)
	if err != nil {
		cl.t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(b, &m)
	return m
}

// call sends a request and returns the matching response, skipping events.
func (cl *client) call(method string, params any) map[string]any {
	id := fmt.Sprintf("c%d", time.Now().UnixNano())
	cl.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	for {
		if m := cl.read(); m["id"] == id {
			return m
		}
	}
}

func errMsg(m map[string]any) string {
	if e, ok := m["error"].(map[string]any); ok {
		return fmt.Sprint(e["message"])
	}
	return ""
}

func testPNG(t *testing.T, w, h int) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func jobs(t *testing.T, app *Service) []string {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Join(app.Config.DataDir, "virtual-printers", "Receipt Printer"))
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

func TestHostHeaderAndScripts(t *testing.T) {
	_, addr, _ := startApp(t)
	req, _ := http.NewRequest("GET", "http://"+addr+"/", nil)
	req.Host = "attacker.example:19100" // DNS rebinding
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("rebinding host got %d", resp.StatusCode)
	}
	for _, p := range []string{"/pos4win.js", "/pos4win-loader.js"} {
		resp, err := http.Get("http://" + addr + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "no-cache") ||
			!strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
			t.Errorf("%s: %d %v", p, resp.StatusCode, resp.Header)
		}
	}
}

func TestAPI(t *testing.T) {
	app, addr, ctx := startApp(t)
	cl := dial(t, ctx, addr, "https://shop.example")

	v := cl.call("version", nil)
	if r, _ := v["result"].(map[string]any); r["version"] != "test" || r["api"] != 1.0 {
		t.Fatalf("version = %v", v)
	}
	list := cl.call("printers.list", nil)
	if ps, _ := list["result"].([]any); len(ps) != 1 || ps[0].(map[string]any)["name"] != "Receipt Printer" {
		t.Fatalf("printers.list = %v", list)
	}
	if m := cl.call("nope", nil); m["error"].(map[string]any)["code"] != -32601.0 {
		t.Fatalf("unknown method = %v", m)
	}
	img := testPNG(t, 8, 4)
	if m := cl.call("print", map[string]any{"printer": "Receipt Printer", "images": []string{img, img}, "copies": 2}); errMsg(m) != "" {
		t.Fatalf("print = %v", m)
	}
	if j := jobs(t, app); len(j) != 4 || !strings.HasSuffix(j[0], ".png") {
		t.Fatalf("jobs = %v", j)
	}
	for _, bad := range []map[string]any{
		{"images": []string{img}},
		{"printer": "Receipt Printer"},
		{"printer": "Receipt Printer", "images": []string{"bm90IGFuIGltYWdl"}},
		{"printer": "Receipt Printer", "images": []string{img}, "units": "cubits"},
		{"printer": "Nope", "images": []string{img}},
	} {
		if m := cl.call("print", bad); errMsg(m) == "" {
			t.Errorf("print %v accepted", bad)
		}
	}
	// printRaw passes bytes through unchanged, cash drawer kick included.
	kick := []byte{0x1B, 0x70, 0x00, 0x19, 0xFA}
	if m := cl.call("printRaw", map[string]any{"printer": "Receipt Printer", "base64": base64.StdEncoding.EncodeToString(kick)}); errMsg(m) != "" {
		t.Fatalf("printRaw = %v", m)
	}
	j := jobs(t, app)
	b, _ := os.ReadFile(filepath.Join(app.Config.DataDir, "virtual-printers", "Receipt Printer", j[len(j)-1]))
	if !bytes.Equal(b, kick) {
		t.Fatalf("raw job = %x", b)
	}
	for _, bad := range []map[string]any{{"base64": "G3A="}, {"printer": "Receipt Printer", "base64": "!!"},
		{"printer": "Receipt Printer", "base64": ""}, {"printer": "Nope", "base64": "G3A="}} {
		if m := cl.call("printRaw", bad); errMsg(m) == "" {
			t.Errorf("printRaw %v accepted", bad)
		}
	}
	// Removed parts of the API stay removed.
	for _, gone := range []string{"printImage", "socket.open", "file.read", "usb.listDevices"} {
		if m := cl.call(gone, nil); m["error"] == nil {
			t.Errorf("%s exists", gone)
		}
	}

	cl.call("printers.watch", nil)
	for {
		m := cl.read()
		if m["method"] == "printer" {
			p := m["params"].(map[string]any)
			if p["printer"] != "Receipt Printer" || p["statusText"] != "OK" {
				t.Fatalf("event = %v", m)
			}
			break
		}
	}
}

func TestPairing(t *testing.T) {
	app, addr, ctx := startApp(t)
	dial(t, ctx, addr, "https://shop.example").call("version", nil)
	for origin, want := range map[string]string{
		"https://evil.example": "paired with another site",
		"http://shop.example":  "secure context",
	} {
		if msg := errMsg(dial(t, ctx, addr, origin).call("version", nil)); !strings.Contains(msg, want) {
			t.Errorf("%s: %q", origin, msg)
		}
	}
	if p := app.Policy.Pinned(); len(p) != 1 || p[0] != "https://shop.example" {
		t.Fatalf("pinned %v", p)
	}
}

func TestPreflightDoesNotPair(t *testing.T) {
	app, addr, _ := startApp(t)
	req, _ := http.NewRequest("OPTIONS", "http://"+addr+"/", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "GET")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || len(app.Policy.Pinned()) != 0 {
		t.Fatalf("preflight: %d, pinned %v", resp.StatusCode, app.Policy.Pinned())
	}
}

func TestPrintOrder(t *testing.T) {
	app, addr, ctx := startApp(t)
	cl := dial(t, ctx, addr, "")
	// Fire prints of different sizes without waiting; they must land in order.
	for i := 0; i < 10; i++ {
		cl.send(map[string]any{"jsonrpc": "2.0", "id": i, "method": "print", "params": map[string]any{
			"printer": "Receipt Printer", "images": []string{testPNG(t, 1+i, 1+(10-i)*50)}}})
	}
	for got := 0; got < 10; {
		if m := cl.read(); m["id"] != nil {
			if errMsg(m) != "" {
				t.Fatal(m)
			}
			got++
		}
	}
	dir := filepath.Join(app.Config.DataDir, "virtual-printers", "Receipt Printer")
	for i, j := range jobs(t, app) {
		f, _ := os.Open(filepath.Join(dir, j))
		c, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || c.Width != 1+i {
			t.Fatalf("job %d has width %d", i, c.Width)
		}
	}
}

func TestExampleNeedsNoPairing(t *testing.T) {
	app, addr, ctx := startApp(t)
	for _, p := range []string{"/example", "/example.js"} {
		resp, err := http.Get("http://" + addr + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", p, resp.StatusCode)
		}
	}
	// The tray's own page connects without pairing; the next site still pairs.
	if msg := errMsg(dial(t, ctx, addr, "http://"+addr).call("version", nil)); msg != "" {
		t.Fatalf("example page refused: %s", msg)
	}
	if len(app.Policy.Pinned()) != 0 {
		t.Fatalf("example page paired: %v", app.Policy.Pinned())
	}
	dial(t, ctx, addr, "https://shop.example").call("version", nil)
	if p := app.Policy.Pinned(); len(p) != 1 || p[0] != "https://shop.example" {
		t.Fatalf("pinned %v", p)
	}
	// Another local port is another site.
	if msg := errMsg(dial(t, ctx, addr, "http://localhost:1").call("version", nil)); msg == "" {
		t.Fatal("other localhost port admitted after pairing")
	}
}
