package serial

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Data is bytes for a port: {"text": "..."} (encoded with the port's code
// page) or {"base64": "..."}.
type Data struct {
	Text   *string `json:"text,omitempty"`
	Base64 *string `json:"base64,omitempty"`
}

func (d Data) bytes(enc *Encoder) ([]byte, error) {
	switch {
	case d.Text != nil && d.Base64 != nil:
		return nil, errors.New("give text or base64, not both")
	case d.Text != nil:
		return enc.Encode(*d.Text)
	case d.Base64 != nil:
		b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.Join(strings.Fields(*d.Base64), ""), "="))
		if err != nil {
			return nil, fmt.Errorf("invalid base64: %v", err)
		}
		return b, nil
	}
	return nil, errors.New("no text or base64")
}
