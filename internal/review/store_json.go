package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/astrojerms/doct/internal/strictjson"
)

// Limit untrusted inputs from archives and Git, not local edits or the
// combined history produced by a successful merge.
const (
	MaxSharedBytes   = 16 << 20
	MaxSharedRecords = 32_768
)

// DecodeShared checks resource limits before decoding an incoming sidecar.
func DecodeShared(data []byte) (File, error) {
	if len(data) > MaxSharedBytes {
		return File{}, fmt.Errorf("review exceeds %d byte limit", MaxSharedBytes)
	}
	if err := checkSharedRecords(data); err != nil {
		return File{}, err
	}
	return Decode(data)
}

// Every array in a review holds threads, messages or suggestions. Count
// elements across all of them before Decode can grow typed slices, even for
// nulls, malformed records and duplicate or case-folded field names.
func checkSharedRecords(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	// Deepest v1 container: review.threads[].suggestions[].anchor.
	var array [6]bool
	var depth, records int
	for {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		if token == json.Delim(']') || token == json.Delim('}') {
			depth--
		} else {
			if depth > 0 && array[depth-1] {
				records++
				if records > MaxSharedRecords {
					return fmt.Errorf("review exceeds %d record limit", MaxSharedRecords)
				}
			}
			if token == json.Delim('[') || token == json.Delim('{') {
				if depth == len(array) {
					return errors.New("review nested too deeply")
				}
				array[depth] = token == json.Delim('[')
				depth++
			}
		}
		if depth == 0 {
			return nil
		}
	}
}

// Decode validates an exact sidecar snapshot using the same rules as Load.
func Decode(data []byte) (File, error) {
	var file File
	if err := strictjson.Decode(data, &file, checkStoredField); err != nil {
		return File{}, err
	}
	return file, file.Validate()
}

// time.Time also accepts non-RFC3339 separators and silently truncates
// fractional seconds past nanoseconds. Don't rewrite such timestamps.
var storedTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?(Z|[+-]00:00)$`)

func checkStoredField(field string, value any) error {
	switch field {
	case "assignee":
		if value.(string) == "" {
			return errors.New("expected a nonempty assignee")
		}
	case "suggestions":
		// Only an explicit empty replacement may request a deletion.
		if !value.(map[string]bool)["replacement"] {
			return errors.New("missing suggestion replacement")
		}
	case "anchor":
		// Zero is a valid offset; a missing one must not select byte zero.
		if !value.(map[string]bool)["start"] {
			return errors.New("missing anchor start")
		}
	case "created_at":
		if !storedTime.MatchString(value.(string)) {
			return errors.New("expected RFC3339 UTC creation time with at most nanosecond precision")
		}
	}
	return nil
}
