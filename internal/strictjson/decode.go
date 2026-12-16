// Package strictjson decodes doct's storage and API records without silently
// replacing text, merging duplicate fields or accepting unknown fields.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Decode reads one record with lowercase snake_case keys and no nulls.
// An optional check sees each primitive value and each object's set of keys
// (map[string]bool) under the corresponding field name.
func Decode(data []byte, dst any, check func(field string, value any) error) error {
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
	return checkFields(json.NewDecoder(bytes.NewReader(data)), "", check)
}

// encoding/json accepts duplicate and case-folded keys and converts null to
// zero values. Check these before an update can silently erase information.
func checkFields(dec *json.Decoder, field string, check func(string, any) error) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	switch token {
	case nil:
		return fmt.Errorf("unexpected null in %q", field)
	case json.Delim('['):
		for dec.More() {
			if err := checkFields(dec, field, check); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	case json.Delim('{'):
		seen := make(map[string]bool)
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name := key.(string)
			if name == "" || name[0] >= '0' && name[0] <= '9' || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz_0123456789") != "" {
				return fmt.Errorf("unsupported field %q", name)
			}
			if seen[name] {
				return fmt.Errorf("duplicate field %q", name)
			}
			seen[name] = true
			if err := checkFields(dec, name, check); err != nil {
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
