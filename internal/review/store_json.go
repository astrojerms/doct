package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/astrojerms/doct/internal/strictjson"
)

// Bound incoming shared reviews and writes in workspaces and managed
// presentations. Other single-file edits and merge outputs remain unbounded.
const (
	MaxSharedBytes   = 16 << 20
	MaxSharedRecords = 32_768
)

// DecodeShared checks resource limits before decoding an incoming sidecar.
func DecodeShared(data []byte) (File, error) {
	if err := checkSharedLimits(data); err != nil {
		return File{}, err
	}
	return Decode(data)
}

func checkSharedLimits(data []byte) error {
	if len(data) > MaxSharedBytes {
		return fmt.Errorf("review exceeds %d byte limit", MaxSharedBytes)
	}
	return CheckRecordLimit(data, MaxSharedRecords)
}

// CheckRecordLimit preflights a review or projected response before decoding
// can grow typed slices. Count all array entries, even nulls, malformed
// records and entries under duplicate or case-folded field names. Callers
// still validate the complete JSON value and its schema when decoding.
func CheckRecordLimit(data []byte, limit int) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	// An answer value array in a saved thread or a prior message reaches eight.
	var array [8]bool
	var depth, records int
	for {
		token, err := dec.Token()
		if err != nil {
			return errors.New("malformed review JSON")
		}
		if token == json.Delim(']') || token == json.Delim('}') {
			depth--
		} else {
			if depth > 0 && array[depth-1] {
				records++
				if records > limit {
					return fmt.Errorf("review exceeds %d record limit", limit)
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

// Decode validates a sidecar without its document, as needed for Git merges.
// Call ValidateSource as well when the source is available.
func Decode(data []byte) (File, error) {
	var file File
	if err := strictjson.Decode(data, &file, checkStoredField); err != nil {
		// Decode errors can quote untrusted keys or private recovery values.
		return File{}, errors.New("malformed review JSON or unsupported field")
	}
	return file, file.Validate()
}

// time.Time also accepts non-RFC3339 separators and silently truncates
// fractional seconds past nanoseconds. Don't rewrite such timestamps.
var storedTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?(Z|[+-]00:00)$`)

func checkStoredField(field string, value any) error {
	switch field {
	case "threads":
		keys := value.(map[string]bool)
		if keys["deleted"] && (len(keys) != 3 || !keys["id"] || !keys["created_at"]) {
			return errors.New("unexpected data on deleted thread")
		}
	case "messages", "prior":
		if !value.(map[string]bool)["body"] {
			return errors.New("missing message body")
		}
	case "deleted", "unhighlighted", "own", "agent", "finish":
		if value != true {
			return errors.New("expected a true marker")
		}
	case "edited_by", "owner", "origin", "nonce", "snapshot", "decision", "current", "target_digest", "answer_digest", "applied_revision", "suggestion_id":
		if value == "" {
			return errors.New("empty history field")
		}
	case "assignee", "note":
		if value.(string) == "" {
			return errors.New("expected nonempty text")
		}
	case "items":
		keys := value.(map[string]bool)
		if !keys["start"] || !keys["section_start"] {
			return errors.New("missing delivery offset")
		}
	case "replies":
		if !value.(map[string]bool)["index"] {
			return errors.New("missing delivery reply index")
		}
	case "suggestions":
		// Only an explicit empty replacement may request a deletion.
		if !value.(map[string]bool)["replacement"] {
			return errors.New("missing suggestion replacement")
		}
	case "anchor", "request":
		// Zero is a valid offset; a missing one must not select byte zero.
		if !value.(map[string]bool)["start"] {
			return errors.New("missing anchor start")
		}
	case "created_at", "edited_at":
		if !storedTime.MatchString(value.(string)) {
			return errors.New("expected RFC3339 UTC time with at most nanosecond precision")
		}
	}
	return nil
}
