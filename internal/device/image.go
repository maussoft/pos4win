package device

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"  // register decoders
	_ "image/jpeg" //
	_ "image/png"  //
	"strings"

	_ "golang.org/x/image/bmp" //
)

// DecodeImage decodes a base64 PNG, JPEG, GIF or BMP.
func DecodeImage(b64 string) (image.Image, error) {
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.Join(strings.Fields(b64), ""), "="))
	if err != nil {
		return nil, fmt.Errorf("invalid base64: %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("decoding image: %v", err)
	}
	return img, nil
}
