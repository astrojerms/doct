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

const handlePattern = `[A-Za-z0-9_][A-Za-z0-9_.-]*`

var (
	handle        = regexp.MustCompile(`^` + handlePattern + `$`)
	handlePrefix  = regexp.MustCompile(`^` + handlePattern)
	quotedAddress = regexp.MustCompile(`^"(?:[^"\\\r\n]|\\[^\r\n])*"@` + handlePattern)
)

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
		if mentionsHandle(t.Messages[i].Body, name) {
			return true
		}
	}
	return false
}

func mentionsHandle(body, name string) bool {
	var tokenEnd int
	var inProseQuote bool
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '\r', '\n':
			inProseQuote = false
		case '\\':
			// Skip escaped quotes and paired backslashes, just as the
			// address pattern does. No escaped quote retries a lookahead.
			if i+1 < len(body) && (body[i+1] == '"' || body[i+1] == '\\') {
				i++
			}
		case '"':
			if !quotedAddressStart(body, i, inProseQuote) {
				inProseQuote = false
				continue
			}
			// Look only as far as the next unescaped quote and domain.
			// A prose quote never hides mentions inside it.
			address := quotedAddress.FindString(body[i:])
			inProseQuote = address == ""
			if address != "" {
				tokenEnd = i + len(address)
				i = tokenEnd - 1
			}
		case '@':
			token := handlePrefix.FindString(body[i+1:])
			if token == "" {
				continue
			}
			end := i + 1 + len(token)
			if token == name {
				right, _ := utf8.DecodeRuneInString(body[end:])
				if mentionBoundary(right) && mentionStart(body, tokenEnd, i, end) {
					return true
				}
			}
			tokenEnd = end
			i = end - 1
		}
	}
	return false
}

func quotedAddressStart(body string, i int, inProseQuote bool) bool {
	left, _ := utf8.DecodeLastRuneInString(body[:i])
	if wordRune(left) { // Includes inch marks like 5" after a number.
		return false
	}
	if !inProseQuote {
		return true
	}
	// Between delimiters, prefer closing prose (`"yes!", then "@sam"`)
	// unless the quote starts a word or opens a new token after space.
	right, _ := utf8.DecodeRuneInString(body[i+1:])
	return wordRune(right) || unicode.IsSpace(left) && !unicode.IsSpace(right)
}

func mentionStart(body string, tokenEnd, at, end int) bool {
	// These punctuation marks can form an entire email local part, as
	// in <+@sam.dev>. Between two @tokens they instead separate handles.
	start := at
	for start > tokenEnd && strings.IndexByte("!#$%&'*+/=?^`{|}~", body[start-1]) >= 0 {
		start--
	}
	if tokenEnd > 0 && start == tokenEnd {
		return start < at
	}
	left, _ := utf8.DecodeLastRuneInString(body[:start])
	if !mentionBoundary(left) {
		return false
	}
	// Treat paired formatting such as **@sam** as prose, not an address.
	marks := body[start:at]
	return marks == "" || strings.Trim(marks, "*~`'") == "" && strings.HasPrefix(body[end:], marks)
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func mentionBoundary(r rune) bool {
	return !strings.ContainsRune("@_.-", r) && !wordRune(r)
}
