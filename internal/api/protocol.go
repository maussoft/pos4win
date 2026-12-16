// Package api is the pos4win API: JSON-RPC 2.0 over a WebSocket, spoken by
// web/pos4win.js. See docs/API.md.
package api

import "encoding/json"

// request is a JSON-RPC call. Calls from pages always carry an id.
type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
	Error   *rpcError       `json:"error,omitempty"`
}

// MarshalJSON leaves out "result" on errors, as JSON-RPC requires.
func (r response) MarshalJSON() ([]byte, error) {
	if r.Error != nil {
		return json.Marshal(struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Error   *rpcError       `json:"error"`
		}{r.JSONRPC, r.ID, r.Error})
	}
	type plain response
	return json.Marshal(plain(r))
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeFailed         = -32000 // the call ran and failed
)

// notification is an event pushed to the page.
type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// Event names (notification methods).
const (
	EventPrinter = "printer" // status of a watched printer or one of its jobs
	EventSerial  = "serial"  // data from, or an error on, a serial port
)
