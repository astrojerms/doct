package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

func decodeFile(data []byte) (File, error) {
	var file File
	if !utf8.Valid(data) {
		return File{}, errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return File{}, err
	}
	if len(bytes.Trim(data[dec.InputOffset():], " \t\r\n")) != 0 {
		return File{}, errors.New("unexpected data after review JSON")
	}
	if !validSurrogates(data) {
		return File{}, errors.New("invalid Unicode surrogate escape")
	}
	if err := checkFields(json.NewDecoder(bytes.NewReader(data)), ""); err != nil {
		return File{}, err
	}
	return file, file.Validate()
}

// time.Time also accepts non-RFC3339 separators and silently truncates
// fractional seconds past nanoseconds. Don't rewrite such timestamps.
var storedTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?(Z|[+-]00:00)$`)

// encoding/json accepts duplicate and case-folded keys and converts null to
// zero values. Check these before an update can silently erase information.
func checkFields(dec *json.Decoder, field string) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	switch token {
	case nil:
		return fmt.Errorf("unexpected null in %q", field)
	case json.Delim('['):
		for dec.More() {
			if err := checkFields(dec, field); err != nil {
				return err
			}
		}
	case json.Delim('{'):
		seen := make(map[string]bool)
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name := key.(string)
			if strings.Trim(name, "abcdefghijklmnopqrstuvwxyz_") != "" {
				return fmt.Errorf("unsupported field %q", name)
			}
			if seen[name] {
				return fmt.Errorf("duplicate field %q", name)
			}
			seen[name] = true
			if err := checkFields(dec, name); err != nil {
				return err
			}
		}
		// Zero is a valid offset; a missing one must not select byte zero.
		if field == "anchor" && !seen["start"] {
			return errors.New("missing anchor start")
		}
	default:
		if field == "created_at" && !storedTime.MatchString(token.(string)) {
			return errors.New("expected RFC3339 UTC creation time with at most nanosecond precision")
		}
		return nil
	}
	_, err = dec.Token()
	return err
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
