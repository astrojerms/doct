package question

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/strictjson"
)

type Answer struct {
	QuestionID string `json:"question_id"`
	Digest     string `json:"digest"`
	Kind       string `json:"kind"`
	Value      Value  `json:"value"`
}

// Value is a JSON string, int, bool or non-nil []string. The zero value is
// invalid, unlike false, 0 and [] which represent explicit decisions.
type Value struct {
	Data any
}

func validID(s string) bool {
	if len(s) == 0 || len(s) > 48 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func validText(s string, limit int) bool {
	if len(s) == 0 || len(s) > limit || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return true
}

// ParseInteger accepts only the canonical signed 32-bit decimal spelling.
func ParseInteger(text string) (int, error) {
	n, err := strconv.ParseInt(text, 10, 32)
	if err != nil || strconv.FormatInt(n, 10) != text {
		return 0, errors.New("expected a signed 32-bit integer without a plus sign, leading zeros or negative zero")
	}
	return int(n), nil
}

// Check every rule independent of the original definition, including for
// standalone JSON values (kind == ""). Never infer a parameter's type.
func (v Value) valid(kind string) bool {
	switch x := v.Data.(type) {
	case bool:
		return kind == "" || kind == "approve"
	case int:
		return (kind == "" || kind == "parameter") && x >= math.MinInt32 && x <= math.MaxInt32
	case string:
		switch kind {
		case "single":
			return validID(x)
		case "parameter":
			return validText(x, 1024)
		case "", "clarify":
			return validText(x, 4096)
		}
	case []string:
		if x == nil || len(x) > MaxOptions {
			return false
		}
		switch kind {
		case "", "checklist":
		case "multiple", "rank":
			if len(x) == 0 || kind == "rank" && len(x) < 2 {
				return false
			}
		default:
			return false
		}
		for i, id := range x {
			if !validID(id) || slices.Contains(x[:i], id) {
				return false
			}
		}
		return true
	}
	return false
}

var errValue = errors.New("invalid question value")

func (v *Value) UnmarshalJSON(data []byte) error {
	var decoded Value
	switch data[0] {
	case '"':
		var s string
		if err := strictjson.Decode(data, &s, nil); err != nil {
			return errValue
		}
		decoded.Data = s
	case '[':
		var ids []string
		count := 0
		check := strictjson.Preflight{MaxDepth: 1, Record: func(string) error {
			count++
			if count > MaxOptions {
				return errValue
			}
			return nil
		}}
		if err := check.Decode(data, &ids, nil); err != nil {
			return errValue
		}
		decoded.Data = ids
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(data, &b); err != nil {
			return errValue
		}
		decoded.Data = b
	default:
		n, err := ParseInteger(string(data))
		if err != nil {
			return errValue
		}
		decoded.Data = n
	}
	if !decoded.valid("") {
		return errValue
	}
	*v = decoded
	return nil
}

// MarshalJSON also supplies the literal compact value for passive displays.
func (v Value) MarshalJSON() ([]byte, error) {
	if !v.valid("") {
		return nil, errValue
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v.Data); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func (a *Answer) UnmarshalJSON(data []byte) error {
	type wire Answer
	var decoded wire
	if err := strictjson.Decode(data, &decoded, nil); err != nil {
		return errors.New("invalid answer encoding")
	}
	digest, ok := strings.CutPrefix(decoded.Digest, "sha256:")
	if !ok || len(digest) != 2*sha256.Size || strings.Trim(digest, "0123456789abcdef") != "" ||
		!validID(decoded.QuestionID) || decoded.Kind == "" || !decoded.Value.valid(decoded.Kind) {
		return errors.New("invalid answer")
	}
	*a = Answer(decoded)
	return nil
}

func (q *Question) optionIndex(id string) int {
	return slices.IndexFunc(q.Options, func(o Option) bool { return o.ID == id })
}

// ValidateValue checks a recommendation or an answer without changing it.
func (q Question) ValidateValue(value Value) error {
	if q.Kind == "" || !value.valid(q.Kind) {
		return errValue
	}
	switch q.Kind {
	case "single":
		if q.optionIndex(value.Data.(string)) < 0 {
			return errors.New("select a listed option")
		}
	case "multiple", "rank", "checklist":
		ids := value.Data.([]string)
		if q.Kind == "rank" && len(ids) != len(q.Options) {
			return errors.New("rank every option exactly once")
		}
		prev := -1
		for _, id := range ids {
			i := q.optionIndex(id)
			if i < 0 || q.Kind != "rank" && i <= prev {
				return errors.New("invalid selection or option order")
			}
			prev = i
		}
	case "parameter":
		switch x := value.Data.(type) {
		case int:
			if q.Type != "integer" || q.Min == nil || q.Max == nil || x < *q.Min || x > *q.Max {
				return errors.New("integer outside the question bounds")
			}
		case string:
			if q.Type != "text" {
				return errors.New("expected an integer")
			}
		}
	}
	return nil
}

func (q Question) ValidateAnswer(answer *Answer) error {
	if answer == nil || answer.QuestionID != q.ID || answer.Digest != q.Digest || answer.Kind != q.Kind {
		return errors.New("answer does not match question")
	}
	return q.ValidateValue(answer.Value)
}

// ValidateOriginal checks retained evidence when only the original quote is available.
func ValidateOriginal(quote string, answer *Answer) error {
	q, err := Parse(quote)
	if err != nil {
		return err
	}
	return q.ValidateAnswer(answer)
}

// ValidateAnswer checks the exact occurrence. The caller must also bind
// the inventory to the reviewed document and revision.
func (i Inventory) ValidateAnswer(start int, quote string, answer *Answer) error {
	if i.QuestionScan != Complete {
		return errors.New("question inventory unavailable")
	}
	for j := range i.Questions {
		q := &i.Questions[j]
		if q.Start == start && q.Quote == quote {
			return q.ValidateAnswer(answer)
		}
	}
	return errors.New("selection is not an eligible question")
}

var summaryEscapes = strings.NewReplacer("`", `\u0060`, "@", `\u0040`)

// Summary supplies a Markdown body for a verified answer without an explanation.
func (a Answer) Summary() string {
	value, err := a.Value.MarshalJSON()
	if err != nil {
		return ""
	}
	return fmt.Sprintf("Answer to `%s` (%s): `%s`", a.QuestionID, a.Kind, summaryEscapes.Replace(string(value)))
}
