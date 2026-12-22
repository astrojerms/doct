package technical

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// OpenAPI needs ordered, exact JSON member spans. Unmarshaling into a map
// would lose the spans, source order and evidence of duplicate keys.
type openAPIJSON struct {
	tag        byte
	start, end int
	text       string
	members    []openAPIJSONMember
}

type openAPIJSONMember struct {
	name  string
	start int
	value openAPIJSON
}

func (v openAPIJSON) find(name string) (openAPIJSON, bool) {
	for _, m := range v.members {
		if m.name == name {
			return m.value, true
		}
	}
	return openAPIJSON{}, false
}

type openAPIJSONReader struct {
	source string
	dec    *json.Decoder
	prefix int // A synthetic opening brace for standalone member evidence.
	size   int
}

func readOpenAPIJSON(source string, member bool) (openAPIJSON, error) {
	r := openAPIJSONReader{source: source, size: len(source)}
	var input io.Reader = strings.NewReader(source)
	if member {
		r.prefix = 1
		r.size += 2
		input = io.MultiReader(strings.NewReader("{"), input, strings.NewReader("}"))
	}
	r.dec = json.NewDecoder(input)
	r.dec.UseNumber()
	v, err := r.value(0, 0)
	if err != nil {
		return openAPIJSON{}, err
	}
	if _, err := r.dec.Token(); err != io.EOF {
		return openAPIJSON{}, ErrUnsupported
	}
	return v, nil
}

func (r openAPIJSONReader) byteAt(i int) byte {
	switch {
	case i < r.prefix:
		return '{'
	case i >= r.prefix+len(r.source):
		return '}'
	default:
		return r.source[i-r.prefix]
	}
}

func (r openAPIJSONReader) start(separator byte) int {
	i := int(r.dec.InputOffset())
	for i < r.size {
		switch c := r.byteAt(i); c {
		case ' ', '\t', '\r', '\n':
		default:
			if c != separator || separator == 0 {
				return i
			}
			separator = 0
		}
		i++
	}
	return i
}

func (r openAPIJSONReader) validString(start int, decoded string) bool {
	return validJSONString(r.source[start-r.prefix:int(r.dec.InputOffset())-r.prefix], decoded)
}

// encoding/json replaces unpaired surrogates with U+FFFD. Reject those
// instead of giving two different authored strings the same identity.
// raw ends at the decoded string token and may include a leading separator
// or whitespace consumed by the decoder.
func validJSONString(raw, decoded string) bool {
	if !strings.ContainsRune(decoded, unicode.ReplacementChar) {
		return true
	}
	raw = strings.TrimLeft(raw, " \t\r\n,:")
	for i := 1; i < len(raw)-1; i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if raw[i] != 'u' {
			continue
		}
		cp, _ := strconv.ParseUint(raw[i+1:i+5], 16, 16) // Decoder checked the escape.
		i += 4
		switch {
		case cp >= 0xDC00 && cp <= 0xDFFF:
			return false
		case cp >= 0xD800 && cp <= 0xDBFF:
			if i+6 >= len(raw)-1 || raw[i+1:i+3] != `\u` {
				return false
			}
			low, _ := strconv.ParseUint(raw[i+3:i+7], 16, 16)
			if low < 0xDC00 || low > 0xDFFF {
				return false
			}
			i += 6
		}
	}
	return true
}

func (r openAPIJSONReader) value(depth int, separator byte) (openAPIJSON, error) {
	v := openAPIJSON{start: r.start(separator)}
	token, err := r.dec.Token()
	if err != nil || v.start >= r.size {
		return openAPIJSON{}, ErrUnsupported
	}
	v.tag = r.byteAt(v.start)
	switch token := token.(type) {
	case string:
		if !r.validString(v.start, token) {
			return openAPIJSON{}, ErrUnsupported
		}
		v.text = token
	case json.Delim:
		if depth >= MaxDepth {
			return openAPIJSON{}, ErrLimit
		}
		switch token {
		case '{':
			var seen map[string]struct{}
			for r.dec.More() {
				start := r.start(',')
				key, err := r.dec.Token()
				name, ok := key.(string)
				if err != nil || !ok || !r.validString(start, name) {
					return openAPIJSON{}, ErrUnsupported
				}
				// Refuse references and external example values even in
				// otherwise opaque metadata or example payloads.
				switch name {
				case "$ref", "$dynamicRef", "$recursiveRef", "externalValue":
					return openAPIJSON{}, ErrUnsupported
				}
				if _, exists := seen[name]; exists {
					return openAPIJSON{}, ErrUnsupported
				}
				if seen == nil {
					seen = make(map[string]struct{})
				}
				seen[name] = struct{}{}
				value, err := r.value(depth+1, ':')
				if err != nil {
					return openAPIJSON{}, err
				}
				v.members = append(v.members, openAPIJSONMember{name: name, start: start, value: value})
			}
		case '[':
			for r.dec.More() {
				if _, err := r.value(depth+1, ','); err != nil {
					return openAPIJSON{}, err
				}
			}
		default:
			return openAPIJSON{}, ErrUnsupported
		}
		if end, err := r.dec.Token(); err != nil || (token == '{' && end != json.Delim('}')) || (token == '[' && end != json.Delim(']')) {
			return openAPIJSON{}, ErrUnsupported
		}
	}
	v.end = int(r.dec.InputOffset())
	return v, nil
}
