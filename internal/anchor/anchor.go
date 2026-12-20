// Package anchor selects and relocates passages in UTF-8 Markdown source.
package anchor

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"iter"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Anchor records the original selection, not the last place it was found.
// Before and After count bytes around Quote included in the Context digest.
// An empty digest permits attachment only on the original revision.
type Anchor struct {
	Revision string `json:"revision"`
	Start    int    `json:"start"`
	Quote    string `json:"quote"`
	Before   int    `json:"before,omitempty"`
	After    int    `json:"after,omitempty"`
	Context  string `json:"context,omitempty"`
}

// Location has a half-open byte range only when attached.
type Location struct {
	State  string `json:"state"`
	Start  *int   `json:"start,omitempty"`
	End    *int   `json:"end,omitempty"`
	Reason string `json:"reason,omitempty"`
}

const contextBytes = 32

// Validate checks the structure of stored evidence without the original file.
func (a Anchor) Validate() error {
	if a.Revision == "" || !utf8.ValidString(a.Revision) {
		return errors.New("expected a nonempty UTF-8 revision")
	}
	if a.Quote == "" || !utf8.ValidString(a.Quote) {
		return errors.New("expected a nonempty UTF-8 quote")
	}
	if a.Before < 0 || a.Before > contextBytes || a.After < 0 || a.After > contextBytes ||
		a.Start < a.Before || a.Start > math.MaxInt-len(a.Quote)-a.After {
		return errors.New("invalid anchor byte range")
	}
	if a.Before+a.After == 0 {
		if a.Context != "" {
			return errors.New("context digest without surrounding bytes")
		}
	} else if len(a.Context) != 2*sha256.Size || strings.Trim(a.Context, "0123456789abcdef") != "" {
		return errors.New("invalid anchor context digest")
	}
	return nil
}

// Select requires an exact source quote and, for repeated quotes, an explicit
// zero-based byte start. Callers supply the revision of the given snapshot.
func Select(source []byte, revision, quote string, start *int) (Anchor, error) {
	a := Anchor{Revision: revision, Quote: quote}
	if err := a.Validate(); err != nil {
		return Anchor{}, err
	}
	if !utf8.Valid(source) {
		return Anchor{}, errors.New("source is not valid UTF-8")
	}
	text := []byte(quote)
	first, multiple := matches(source, text)
	if first < 0 {
		return Anchor{}, errors.New("quote not found in source")
	}
	a.Start = first
	if start != nil {
		if *start < 0 || *start > len(source)-len(text) || !bytes.HasPrefix(source[*start:], text) {
			return Anchor{}, fmt.Errorf("quote does not match at byte start %d", *start)
		}
		a.Start = *start
	} else if multiple {
		return Anchor{}, ambiguousQuote(source, text, first)
	}
	// If another copy already existed, even a unique future match with
	// identical neighbors could be the survivor of a deletion.
	if !multiple {
		a.captureContext(source)
	}
	return a, nil
}

func matches(source, quote []byte) (int, bool) {
	first := bytes.Index(source, quote)
	// Advance by one byte, not the quote length: occurrences can overlap.
	return first, first >= 0 && bytes.Contains(source[first+1:], quote)
}

// ExactStarts yields overlapping byte starts at or after from. A candidate
// alone is not enough evidence for Locate to move a discussion.
func ExactStarts(source, quote string, from int) iter.Seq[int] {
	return exactStarts(source, quote, from, strings.Index)
}

// Use the snapshot's native representation without copying the document.
func exactStarts[S string | []byte](source, quote S, from int, index func(S, S) int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for pos := from; pos >= 0 && len(quote) > 0 && pos <= len(source)-len(quote); {
			next := index(source[pos:], quote)
			if next < 0 || !yield(pos+next) {
				return
			}
			pos += next + 1
		}
	}
}

func ambiguousQuote(source, quote []byte, first int) error {
	starts := []int{first}
	for start := range exactStarts(source, quote, first+1, bytes.Index) {
		if len(starts) == 8 {
			return fmt.Errorf("ambiguous quote: specify a byte start (first matches: %v)", starts)
		}
		starts = append(starts, start)
	}
	return fmt.Errorf("ambiguous quote: specify a byte start from %v", starts)
}

func (a *Anchor) captureContext(source []byte) {
	end := a.Start + len(a.Quote)
	left := source[max(0, a.Start-contextBytes):a.Start]
	right := source[end:][:min(contextBytes, len(source)-end)]
	// Prefer neighbors on the same line so a paragraph can move intact.
	// For a whole line, fall back to the surrounding lines.
	prefix := left[bytes.LastIndexByte(left, '\n')+1:]
	suffix, _, _ := bytes.Cut(right, []byte{'\n'})
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	if bytes.ContainsFunc(prefix, word) || bytes.ContainsFunc(suffix, word) {
		left, right = prefix, suffix
	} else if !bytes.ContainsFunc(left, word) && !bytes.ContainsFunc(right, word) {
		return // Punctuation and whitespace alone are weak evidence.
	}
	a.Before, a.After = len(left), len(right)
	a.Context = a.digest(source, a.Start)
}

func (a Anchor) digest(source []byte, start int) string {
	window := source[start-a.Before : start+len(a.Quote)+a.After]
	return fmt.Sprintf("%x", sha256.Sum256(window))
}

// Locate uses only the original evidence and the supplied snapshot. A match
// in a different revision must be unique and retain the full context window.
func (a Anchor) Locate(source []byte, revision string) Location {
	lost := Location{State: "detached"}
	if a.Validate() != nil || revision == "" {
		return lost
	}
	start := a.Start
	quote := []byte(a.Quote)
	if revision == a.Revision {
		if start > len(source)-len(quote) || !bytes.HasPrefix(source[start:], quote) {
			return lost
		}
	} else {
		first, multiple := matches(source, quote)
		if multiple {
			return Location{State: "ambiguous"}
		}
		if first < a.Before || first > len(source)-len(quote)-a.After ||
			a.Context == "" || a.digest(source, first) != a.Context {
			return lost
		}
		start = first
	}
	end := start + len(quote)
	return Location{State: "attached", Start: &start, End: &end}
}
