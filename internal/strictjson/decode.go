// Package strictjson decodes doct's storage and API records without silently
// replacing text, merging duplicate fields or accepting unknown fields.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Decode reads one record with lowercase snake_case keys and no nulls.
// An optional check sees each primitive value and each object's set of keys
// (map[string]bool) under the corresponding field name.
func Decode(data []byte, dst any, check func(field string, value any) error) error {
	if err := decode(data, dst); err != nil {
		return err
	}
	return Preflight{}.Check(data, check)
}

// Preflight checks projected records before decoding can grow typed slices
// and maps. Only the named map fields use opaque, nonblank IDs as keys.
// Record sees each array entry and ID map entry under its schema field name.
type Preflight struct {
	IDMaps    []string
	Record    func(field string) error
	MaxDepth  int
	MaxFields int // per object, excluding ID maps
}

// Decode applies the same rules as Decode, but check runs before type
// checking. It must handle unexpected types and cannot consult dst.
func (p Preflight) Decode(data []byte, dst any, check func(field string, value any) error) error {
	if err := p.Check(data, check); err != nil {
		return err
	}
	return decode(data, dst)
}

// Check walks the fields without decoding into a destination. Use it after
// json.Unmarshal when older responses can include additional fields.
func (p Preflight) Check(data []byte, check func(field string, value any) error) error {
	return p.checkFields(json.NewDecoder(bytes.NewReader(data)), "", check, 0)
}

func decode(data []byte, dst any) error {
	if !utf8.Valid(data) {
		return errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if len(bytes.Trim(data[dec.InputOffset():], " \t\r\n")) != 0 {
		return errors.New("unexpected data after JSON")
	}
	if !validSurrogates(data) {
		return errors.New("invalid Unicode surrogate escape")
	}
	return nil
}

// encoding/json accepts duplicate and case-folded keys and converts null to
// zero values. Check these before an update can silently erase information.
func (p Preflight) checkFields(dec *json.Decoder, field string, check func(string, any) error, depth int) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if p.MaxDepth != 0 && depth >= p.MaxDepth && (token == json.Delim('[') || token == json.Delim('{')) {
		return errors.New("JSON nested too deeply")
	}
	switch token {
	case nil:
		return fmt.Errorf("unexpected null in %q", field)
	case json.Delim('['):
		for dec.More() {
			if p.Record != nil {
				if err := p.Record(field); err != nil {
					return err
				}
			}
			if err := p.checkFields(dec, field, check, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	case json.Delim('{'):
		seen := make(map[string]bool)
		ids := slices.Contains(p.IDMaps, field)
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name := key.(string)
			if seen[name] {
				return fmt.Errorf("duplicate field %q", name)
			}
			// Don't grow the duplicate-key table without bound on unknown
			// fields before the typed decoder can reject them.
			if !ids && p.MaxFields != 0 && len(seen) >= p.MaxFields {
				return errors.New("too many object fields")
			}
			seen[name] = true
			if ids {
				if strings.TrimSpace(name) == "" {
					return errors.New("blank ID")
				}
				if p.Record != nil {
					if err := p.Record(field); err != nil {
						return err
					}
				}
				// IDs (including "host" or "sha256") aren't schema fields.
				name = field
			} else if name == "" || name[0] >= '0' && name[0] <= '9' || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz_0123456789") != "" {
				return fmt.Errorf("unsupported field %q", name)
			}
			if err := p.checkFields(dec, name, check, depth+1); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
		token = seen
	}
	if check != nil {
		return check(field, token)
	}
	return nil
}

// JSON syntax is already valid. Reject unpaired UTF-16 escapes rather than
// letting encoding/json replace them with U+FFFD, which is itself valid text.
func validSurrogates(data []byte) bool {
	for {
		i := bytes.IndexByte(data, '\\')
		if i < 0 {
			return true
		}
		data = data[i+1:]
		if data[0] != 'u' {
			data = data[1:]
			continue
		}
		first, _ := strconv.ParseUint(string(data[1:5]), 16, 16)
		data = data[5:]
		if !utf16.IsSurrogate(rune(first)) {
			continue
		}
		if len(data) < 6 || !bytes.HasPrefix(data, []byte(`\u`)) {
			return false
		}
		second, _ := strconv.ParseUint(string(data[2:6]), 16, 16)
		if utf16.DecodeRune(rune(first), rune(second)) == utf8.RuneError {
			return false
		}
		data = data[6:]
	}
}
