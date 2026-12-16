package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"sync"
)

// Session is one WebSocket connection from one page.
type Session struct {
	ID     string
	Origin string // value of the Origin header, "" for non-browser clients

	ctx    context.Context
	cancel context.CancelFunc
	write  func([]byte) error

	mu      sync.Mutex
	closers []func()

	// queue runs ordered calls one by one, in arrival order.
	queueOnce sync.Once
	queue     chan func()
}

// NewSession wraps a connection. write must be safe for concurrent use.
func NewSession(parent context.Context, id, origin string, write func([]byte) error) *Session {
	ctx, cancel := context.WithCancel(parent)
	return &Session{ID: id, Origin: origin, ctx: ctx, cancel: cancel, write: write}
}

// Context is cancelled when the connection closes.
func (s *Session) Context() context.Context { return s.ctx }

// OnClose registers cleanup (closing ports, stopping watchers).
func (s *Session) OnClose(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closers = append(s.closers, f)
}

// Close runs the cleanup functions in reverse order. Safe to call twice.
func (s *Session) Close() {
	s.cancel()
	s.mu.Lock()
	closers := s.closers
	s.closers = nil
	s.mu.Unlock()
	for i := len(closers) - 1; i >= 0; i-- {
		closers[i]()
	}
}

// Emit pushes an event to the page.
func (s *Session) Emit(event string, payload any) {
	s.send(notification{JSONRPC: "2.0", Method: event, Params: payload})
}

func (s *Session) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("session %s: encode: %v", s.ID, err)
		return
	}
	if s.ctx.Err() != nil {
		return
	}
	if err := s.write(b); err != nil {
		log.Printf("session %s: write: %v", s.ID, err)
	}
}

// enqueue runs f after earlier enqueued work of this session.
func (s *Session) enqueue(f func()) {
	s.queueOnce.Do(func() {
		s.queue = make(chan func(), 1024)
		go func() {
			for {
				select {
				case f := <-s.queue:
					f()
				case <-s.ctx.Done():
					return
				}
			}
		}()
	})
	select {
	case s.queue <- f:
	case <-s.ctx.Done():
	}
}

// Handler implements one method. params is nil when absent.
type Handler func(s *Session, params json.RawMessage) (any, error)

// Router dispatches calls to handlers.
type Router struct {
	handlers map[string]Handler
	ordered  map[string]bool
}

func NewRouter() *Router { return &Router{handlers: map[string]Handler{}, ordered: map[string]bool{}} }

// Handle registers a method that may run concurrently with others.
func (r *Router) Handle(method string, h Handler) { r.handlers[method] = h }

// HandleOrdered registers a method whose output order matters (receipts,
// bytes to a device, file writes): its calls run one at a time per session,
// in arrival order.
func (r *Router) HandleOrdered(method string, h Handler) {
	r.handlers[method] = h
	r.ordered[method] = true
}

// Serve handles one inbound text message. It must be called from a single
// reader goroutine so arrival order is known.
func (r *Router) Serve(s *Session, msg []byte) {
	var req request
	if err := json.Unmarshal(msg, &req); err != nil {
		s.send(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, "invalid JSON"}})
		return
	}
	if len(req.ID) == 0 {
		return // a notification from the page: nothing expects an answer
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		s.send(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{codeInvalidRequest, "invalid request"}})
		return
	}
	if r.ordered[req.Method] {
		s.enqueue(func() { r.dispatch(s, req) })
		return
	}
	go r.dispatch(s, req)
}

func (r *Router) dispatch(s *Session, req request) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("panic in %s: %v\n%s", req.Method, p, debug.Stack())
			s.send(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{codeFailed, "internal error in " + req.Method}})
		}
	}()
	h, ok := r.handlers[req.Method]
	if !ok {
		s.send(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{codeMethodNotFound, "unknown method " + req.Method}})
		return
	}
	params := req.Params
	if string(params) == "null" {
		params = nil
	}
	result, err := h(s, params)
	if err != nil {
		code := codeFailed
		var pe paramsError
		if errors.As(err, &pe) {
			code = codeInvalidParams
		}
		s.send(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{code, err.Error()}})
		return
	}
	s.send(response{JSONRPC: "2.0", ID: req.ID, Result: result})
}

type paramsError struct{ error }

// decode unmarshals params into v; absent params leave v untouched.
func decode(params json.RawMessage, v any) error {
	if len(params) == 0 {
		return nil
	}
	if err := json.Unmarshal(params, v); err != nil {
		return paramsError{fmt.Errorf("invalid parameters: %v", err)}
	}
	return nil
}
