package review

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
)

// Suggestion retains its own selection even if the thread is later reattached.
type Suggestion struct {
	ID          string        `json:"id"`
	Author      string        `json:"author"`
	CreatedAt   time.Time     `json:"created_at"`
	Anchor      anchor.Anchor `json:"anchor"`
	Replacement string        `json:"replacement"`
	Status      string        `json:"status"`
}

func validateEdit(a anchor.Anchor, replacement string) error {
	if err := validateAnchor(a); err != nil {
		return err
	}
	if !utf8.ValidString(replacement) {
		return errors.New("expected a UTF-8 replacement")
	}
	if replacement == a.Quote {
		return errors.New("replacement would not change the selected passage")
	}
	return nil
}

// Suggest records a fresh selection made at the thread's current location.
// An empty replacement proposes deletion. The pointer is valid until the next Suggest.
func (t *Thread) Suggest(a anchor.Anchor, author, replacement string) (*Suggestion, error) {
	if t.Status != "open" {
		return nil, errors.New("reopen the resolved thread before suggesting an edit")
	}
	if !validText(author) {
		return nil, errors.New("expected a nonblank UTF-8 author")
	}
	if err := validateEdit(a, replacement); err != nil {
		return nil, err
	}
	if a.Quote != t.Anchor.Quote || (a.Revision == t.Anchor.Revision && a.Start != t.Anchor.Start) {
		return nil, errors.New("suggestion does not match the thread selection")
	}
	t.Suggestions = append(t.Suggestions, Suggestion{
		ID: rand.Text(), Author: author, CreatedAt: time.Now().UTC(),
		Anchor: a, Replacement: replacement, Status: "pending",
	})
	return &t.Suggestions[len(t.Suggestions)-1], nil
}

// Suggestion looks up a proposal by its own ID, regardless of status.
func (f *File) Suggestion(id string) (*Thread, *Suggestion, error) {
	if !validText(id) {
		return nil, nil, errors.New("expected a nonblank UTF-8 suggestion ID")
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		for j := range t.Suggestions {
			if t.Suggestions[j].ID == id {
				return t, &t.Suggestions[j], nil
			}
		}
	}
	return nil, nil, fmt.Errorf("suggestion %q not found", id)
}

func (s *Suggestion) Reject() error {
	if s.Status != "pending" {
		return fmt.Errorf("suggestion %q is not pending", s.ID)
	}
	s.Status = "rejected"
	return nil
}

// Diff marks every line, including the empty line after a final newline.
func (s Suggestion) Diff() string {
	var b strings.Builder
	write := func(prefix, text string) {
		for line := range strings.SplitSeq(text, "\n") {
			if b.Len() != 0 {
				b.WriteByte('\n')
			}
			b.WriteString(prefix)
			b.WriteString(line)
		}
	}
	write("- ", s.Anchor.Quote)
	if s.Replacement != "" {
		write("+ ", s.Replacement)
	}
	return b.String()
}

var handle = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// ValidHandle checks an assignment or mention, not a display author.
func ValidHandle(name string) bool {
	return handle.MatchString(name)
}

// Assign clears the assignment when name is empty.
func (t *Thread) Assign(name string) error {
	if name != "" && !ValidHandle(name) {
		return errors.New("expected a valid assignee handle")
	}
	t.Assignee = name
	return nil
}

// Inbox returns each matching open thread once, in discussion order.
func Inbox(threads []Thread, name string) []Thread {
	matches := []Thread{}
	if !ValidHandle(name) {
		return matches
	}
	for i := range threads {
		t := &threads[i]
		if t.Status == "open" && (t.Assignee == name || t.mentions(name)) {
			matches = append(matches, *t)
		}
	}
	return matches
}

func (t *Thread) mentions(name string) bool {
	for i := range t.Messages {
		body := t.Messages[i].Body
		for j, r := range body {
			if r != '@' {
				continue
			}
			rest, ok := strings.CutPrefix(body[j+1:], name)
			if !ok {
				continue
			}
			// Look past punctuation that may end an email's local part.
			prefix := strings.TrimRight(body[:j], "\"!#$%&'*+/=?^`{|}~")
			left, _ := utf8.DecodeLastRuneInString(prefix)
			right, _ := utf8.DecodeRuneInString(rest)
			if mentionBoundary(left) && mentionBoundary(right) {
				return true
			}
		}
	}
	return false
}

func mentionBoundary(r rune) bool {
	return !strings.ContainsRune("@_.-", r) && !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
}
