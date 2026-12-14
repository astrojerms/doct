package review

import (
	"errors"
	"regexp"

	"github.com/astrojerms/doct/internal/strictjson"
)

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
