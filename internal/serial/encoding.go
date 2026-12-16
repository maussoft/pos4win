package serial

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/unicode"
)

// Encoder converts text to and from the bytes of a code page.
type Encoder struct {
	name string
	enc  encoding.Encoding // nil: default rule, see Encode
}

var (
	cpNum   = regexp.MustCompile(`^(?:cp|ibm|ms|windows|win)[-_]?(\d{3,4})$`)
	isoName = regexp.MustCompile(`^iso[-_]?8859[-_]?(\d{1,2})$`)
)

// NewEncoder resolves a Java-style or IANA charset name such as "UTF-8",
// "Cp1252", "CP437", "IBM850", "ISO-8859-15" or "windows-1253". An empty
// name selects the default rule.
func NewEncoder(name string) (*Encoder, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return &Encoder{}, nil
	}
	switch n {
	case "utf-8", "utf8":
		return &Encoder{name: name, enc: unicode.UTF8}, nil
	case "utf-16", "utf16":
		return &Encoder{name: name, enc: unicode.UTF16(unicode.BigEndian, unicode.UseBOM)}, nil
	case "utf-16le", "unicodelittleunmarked":
		return &Encoder{name: name, enc: unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)}, nil
	case "utf-16be", "unicodebigunmarked":
		return &Encoder{name: name, enc: unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)}, nil
	}
	candidates := []string{n}
	if m := cpNum.FindStringSubmatch(n); m != nil {
		num := m[1]
		if strings.HasPrefix(num, "125") {
			candidates = append(candidates, "windows-"+num)
		}
		candidates = append(candidates, "ibm"+num, "cp"+num, "windows-"+num)
	}
	if m := isoName.FindStringSubmatch(n); m != nil {
		candidates = append(candidates, "iso-8859-"+m[1])
	}
	for _, c := range candidates {
		if e := extra[c]; e != nil {
			return &Encoder{name: name, enc: e}, nil
		}
		if e, err := ianaindex.IANA.Encoding(c); err == nil && e != nil {
			return &Encoder{name: name, enc: e}, nil
		}
	}
	return nil, fmt.Errorf("unsupported encoding %q", name)
}

// Code pages common on receipt printers that IANA lacks aliases for.
var extra = map[string]encoding.Encoding{
	"ibm437": charmap.CodePage437, "cp437": charmap.CodePage437,
	"ibm850": charmap.CodePage850, "cp850": charmap.CodePage850,
	"ibm852": charmap.CodePage852, "cp852": charmap.CodePage852,
	"ibm855": charmap.CodePage855, "cp855": charmap.CodePage855,
	"ibm858": charmap.CodePage858, "cp858": charmap.CodePage858,
	"ibm860": charmap.CodePage860, "cp860": charmap.CodePage860,
	"ibm862": charmap.CodePage862, "cp862": charmap.CodePage862,
	"ibm863": charmap.CodePage863, "cp863": charmap.CodePage863,
	"ibm865": charmap.CodePage865, "cp865": charmap.CodePage865,
	"ibm866": charmap.CodePage866, "cp866": charmap.CodePage866,
	"windows-874": charmap.Windows874, "cp874": charmap.Windows874,
}

// Encode converts s. With no encoding configured, text whose characters all
// fit in one byte (the usual "\x1B\x40" style command strings) is sent byte
// for byte (ISO-8859-1); anything else is sent as UTF-8. Characters missing
// from a configured code page become '?'.
func (e *Encoder) Encode(s string) ([]byte, error) {
	if e == nil || e.enc == nil {
		out := make([]byte, 0, len(s))
		for _, r := range s {
			if r > 0xFF {
				return []byte(s), nil
			}
			out = append(out, byte(r))
		}
		if !utf8.ValidString(s) {
			return []byte(s), nil
		}
		return out, nil
	}
	if cm, ok := e.enc.(*charmap.Charmap); ok {
		// Per rune, so unmappable characters become '?' rather than the
		// code page's SUB control byte, which printers may act on.
		out := make([]byte, 0, len(s))
		for _, r := range s {
			if c, ok := cm.EncodeRune(r); ok {
				out = append(out, c)
			} else {
				out = append(out, '?')
			}
		}
		return out, nil
	}
	b, err := encoding.ReplaceUnsupported(e.enc.NewEncoder()).Bytes([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("encoding to %s: %v", e.name, err)
	}
	return b, nil
}

// Decode converts received device bytes to text. Without a configured
// encoding, valid UTF-8 is kept and anything else is read as ISO-8859-1 so
// binary bytes survive the trip to JavaScript.
func (e *Encoder) Decode(b []byte) string {
	if e != nil && e.enc != nil {
		if s, err := e.enc.NewDecoder().Bytes(b); err == nil {
			return string(s)
		}
	}
	if utf8.Valid(b) {
		return string(b)
	}
	s, _ := charmap.ISO8859_1.NewDecoder().Bytes(b)
	return string(s)
}
