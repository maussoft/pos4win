package server

import (
	"context"
	"encoding/json"
	"time"

	"github.com/coder/websocket"
)

// refuse answers every call with the reason for 10 seconds, so the page can
// show it, then closes the connection.
func refuse(ctx context.Context, c *websocket.Conn, write func([]byte) error, reason error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		_, msg, err := c.Read(ctx)
		if err != nil {
			c.Close(websocket.StatusPolicyViolation, truncate(reason.Error(), 120))
			return
		}
		var req struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(msg, &req) == nil && len(req.ID) > 0 {
			b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32001, "message": reason.Error()}})
			write(b)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
