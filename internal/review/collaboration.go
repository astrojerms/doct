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

const (
	handlePattern = `[A-Za-z0-9_][A-Za-z0-9_.-]*`
	localMarks    = "!#$%&'*+/=?^`{|}~"
	formatMarks   = "*~`'"
)

var (
	handle       = regexp.MustCompile(`^` + handlePattern + `$`)
	handlePrefix = regexp.MustCompile(`^` + handlePattern)
	quotedSpan   = regexp.MustCompile(`^"(?:[^"\\\r\n]|\\[^\r\n])*"`)
	domainSuffix = regexp.MustCompile(`^@` + addressDomain)
	angleAddress = regexp.MustCompile(`^<[A-Za-z0-9.` + regexp.QuoteMeta(localMarks) + `-]+@` + addressDomain + `>`)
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
	closingQuote := -1
	// Only defer candidates whose leading marks could be an email local
	// part. Adjacent runs of different marks are independent, as in **`text`**.
	pending := make(map[string]bool)
	for i := 0; i < len(body); i++ {
		if len(pending) != 0 && strings.IndexByte(formatMarks, body[i]) >= 0 {
			end := i + 1
			for end < len(body) && body[end] == body[i] {
				end++
			}
			marks := body[i:end]
			left, _ := utf8.DecodeLastRuneInString(body[:i])
			right, _ := utf8.DecodeRuneInString(body[end:])
			if pending[marks] && !unicode.IsSpace(left) && !wordRune(right) {
				return true
			}
			// A fresh opener supersedes an unpaired local part. Intraword
			// marks (like the apostrophe in don't) do neither.
			if !wordRune(left) && !unicode.IsSpace(right) {
				delete(pending, marks)
			}
			i = end - 1
			continue
		}
		switch body[i] {
		case '\r', '\n':
			if len(pending) != 0 {
				pending = make(map[string]bool)
			}
		case '<':
			if address := angleAddress.FindString(body[i:]); address != "" {
				i += len(address) - 1
			}
		case '\\':
			// Match quotedSpan's escape parity without retrying at escaped quotes.
			if i+1 < len(body) && (body[i+1] == '"' || body[i+1] == '\\') {
				i++
			}
		case '"':
			left, _ := utf8.DecodeLastRuneInString(body[:i])
			if i == closingQuote || wordRune(left) { // Also ignore inch marks like 5".
				continue
			}
			// Reserve the next unescaped quote even for ordinary prose.
			// Scan its contents for mentions unless the pair forms an address.
			if span := quotedSpan.FindString(body[i:]); span != "" {
				closingQuote = i + len(span) - 1
				if domain := domainSuffix.FindString(body[closingQuote+1:]); domain != "" {
					tokenEnd = closingQuote + 1 + len(domain)
					i = tokenEnd - 1
				}
			}
		case '@':
			token := handlePrefix.FindString(body[i+1:])
			if token == "" {
				continue
			}
			end := i + 1 + len(token)
			if token == name {
				right, _ := utf8.DecodeRuneInString(body[end:])
				if mentionBoundary(right) && mentionStart(body, tokenEnd, i, pending) {
					return true
				}
			}
			tokenEnd = end
			i = end - 1
		}
	}
	return false
}

func mentionStart(body string, tokenEnd, at int, pending map[string]bool) bool {
	// These punctuation marks can form an entire email local part, as
	// in <+@sam.dev>. Between two @tokens they instead separate handles.
	start := at
	for start > tokenEnd && strings.IndexByte(localMarks, body[start-1]) >= 0 {
		start--
	}
	if tokenEnd > 0 && start == tokenEnd {
		return start < at
	}
	left, _ := utf8.DecodeLastRuneInString(body[:start])
	if !mentionBoundary(left) {
		return false
	}
	if start == at {
		return true
	}
	if strings.Trim(body[start:at], formatMarks) == "" {
		// Only the innermost run touches the handle. The entire prefix
		// still has to pass the email and word boundary checks above.
		inner := at - 1
		for inner > start && body[inner-1] == body[inner] {
			inner--
		}
		pending[body[inner:at]] = true
	}
	return false
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func mentionBoundary(r rune) bool {
	return !strings.ContainsRune("@_.-", r) && !wordRune(r)
}
