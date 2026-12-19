// Package question discovers authored Markdown questions and checks typed
// feedback against their exact source evidence. It never opens a document.
package question

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/markdown"
)

const (
	Complete    = "complete"
	Incomplete  = "incomplete"
	Unsupported = "unsupported"

	MaxSourceBytes = 16 << 20
	MaxQuestions   = 64
	MaxQuoteBytes  = 8192
	MaxOptions     = 32
	maxTotalBytes  = 128 << 10

	info = "doct-question"
)

type Inventory struct {
	QuestionScan string     `json:"question_scan"`
	Questions    []Question `json:"questions"`
}

type Question struct {
	Version   int      `json:"version"`
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Prompt    string   `json:"prompt"`
	Options   []Option `json:"options,omitempty"`
	Type      string   `json:"type,omitempty"`
	Min       *int     `json:"min,omitempty"`
	Max       *int     `json:"max,omitempty"`
	Recommend *Value   `json:"recommend,omitempty"`
	Start     int      `json:"start"`
	End       int      `json:"end"`
	Quote     string   `json:"quote"`
	Digest    string   `json:"digest"`
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Scan returns only unambiguous questions. Even an invalid or unclosed
// candidate can claim an ID, but a truncated scan cannot establish any ID.
func Scan(path string, source []byte) Inventory {
	if !markdown.IsDocument(path) {
		return Inventory{Unsupported, []Question{}}
	}
	incomplete := Inventory{Incomplete, []Question{}}
	if len(source) > MaxSourceBytes {
		return incomplete
	}
	questions := []Question{}
	claims := make(map[string]int)
	count, total := 0, 0
	for f := range markdown.TopLevelFences(source) {
		word := f.Info
		if i := bytes.IndexAny(word, " \t"); i >= 0 {
			word = word[:i]
		}
		// EqualFold alone would also match non-ASCII equivalents.
		if len(word) != len(info) || !bytes.EqualFold(word, []byte(info)) {
			continue
		}
		count++
		size := f.End - f.Start
		total += size
		if f.End < 0 || count > MaxQuestions || size > MaxQuoteBytes || total > maxTotalBytes {
			return incomplete
		}
		quote := string(source[f.Start:f.End])
		for line := range strings.Lines(quote) {
			if id := claim(line); id != "" {
				claims[id]++
			}
		}
		if f.Closed && string(f.Info) == info {
			if q, ok := definition(quote, f.Start); ok {
				questions = append(questions, q)
			}
		}
	}
	questions = slices.DeleteFunc(questions, func(q Question) bool { return claims[q.ID] != 1 })
	return Inventory{Complete, questions}
}

// The relaxed grammar is for exclusion only, never admission.
func claim(line string) string {
	key, value, ok := strings.Cut(line, ":")
	if !ok || !strings.EqualFold(strings.Trim(key, " \t"), "id") {
		return ""
	}
	if raw, newline := strings.CutSuffix(value, "\n"); newline {
		value = strings.TrimSuffix(raw, "\r")
	}
	value = strings.TrimLeft(value, " \t")
	if i := strings.IndexAny(value, " \t"); i >= 0 {
		value = value[:i]
	}
	if len(value) > 48 || strings.IndexFunc(value, func(r rune) bool { return r > 127 }) >= 0 {
		return ""
	}
	id := strings.ToLower(value)
	if !validID(id) {
		return ""
	}
	return id
}

// Parse checks exactly one original fence, independent of today's source.
// The quote starts with the marker, not its indentation, and ends before
// the closing line separator. Document-wide eligibility still requires Scan.
func Parse(quote string) (Question, error) {
	if len(quote) <= MaxQuoteBytes && (strings.HasPrefix(quote, "```") || strings.HasPrefix(quote, "~~~")) {
		for f := range markdown.TopLevelFences([]byte(quote)) {
			if f.Closed && f.Start == 0 && f.End == len(quote) && string(f.Info) == info {
				if q, ok := definition(quote, 0); ok {
					return q, nil
				}
			}
			break
		}
	}
	return Question{}, errors.New("invalid original question fence")
}

// Read physical lines, not Goldmark's indentation-adjusted code contents.
type fields string

func (f *fields) take(name string) string {
	line, rest, _ := strings.Cut(string(*f), "\n")
	*f = fields(rest)
	value, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), name+": ")
	if !ok {
		return ""
	}
	return value
}

func definition(quote string, start int) (Question, bool) {
	_, body, _ := strings.Cut(quote, "\n")
	last := strings.LastIndexByte(body, '\n')
	if last < 0 || strings.ContainsAny(body[last+1:], "\r\v\f") {
		return Question{}, false
	}
	f := fields(body[:last+1])
	if f.take("version") != "1" {
		return Question{}, false
	}
	q := Question{Version: 1, ID: f.take("id"), Kind: f.take("kind"), Prompt: f.take("prompt")}
	if !validID(q.ID) || !validText(q.Prompt, 1024) {
		return Question{}, false
	}
	switch q.Kind {
	case "single", "multiple", "rank", "checklist":
		for strings.HasPrefix(string(f), "option: ") {
			id, label, _ := strings.Cut(f.take("option"), " ")
			if len(q.Options) == MaxOptions || !validID(id) || !validText(label, 256) || q.optionIndex(id) >= 0 {
				return Question{}, false
			}
			q.Options = append(q.Options, Option{id, label})
		}
		if len(q.Options) == 0 || len(q.Options) == 1 && q.Kind != "checklist" {
			return Question{}, false
		}
	case "parameter":
		q.Type = f.take("type")
		switch q.Type {
		case "integer":
			lo, errLo := ParseInteger(f.take("min"))
			hi, errHi := ParseInteger(f.take("max"))
			if errLo != nil || errHi != nil || lo > hi {
				return Question{}, false
			}
			q.Min, q.Max = &lo, &hi
		case "text":
		default:
			return Question{}, false
		}
	case "approve", "clarify":
	default:
		return Question{}, false
	}
	if f != "" {
		v := q.recommendation(f.take("recommend"))
		if f != "" || q.ValidateValue(v) != nil {
			return Question{}, false
		}
		q.Recommend = &v
	}
	q.Start, q.End, q.Quote = start, start+len(quote), quote
	q.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(quote)))
	return q, true
}

func (q *Question) recommendation(s string) Value {
	switch q.Kind {
	case "approve":
		if s == "yes" || s == "no" {
			return Value{s == "yes"}
		}
	case "multiple", "rank", "checklist":
		if s == "[]" {
			return Value{[]string{}}
		}
		return Value{strings.SplitN(s, ", ", MaxOptions+1)}
	case "parameter":
		if q.Type == "integer" {
			n, err := ParseInteger(s)
			if err != nil {
				return Value{}
			}
			return Value{n}
		}
	}
	return Value{s}
}
