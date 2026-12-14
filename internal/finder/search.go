package finder

import (
	"iter"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Filter intersects a literal query with exact, case-sensitive thread filters.
// Empty fields impose no restriction on discussions.
type Filter struct {
	Query, Author, Assignee, Status string
}

func (f Filter) threadsOnly() bool {
	return f.Author != "" || f.Assignee != "" || f.Status != ""
}

// Authorship is a thread criterion: the matching text can be in another
// participant's reply, or in a quote rather than a message.
func (f Filter) accepts(t *session.Thread) bool {
	if t.Hidden() || f.Status != "" && f.Status != t.Status || f.Assignee != "" && f.Assignee != t.Assignee {
		return false
	}
	if f.Author == "" || t.Author == f.Author {
		return true
	}
	for i := range t.Messages {
		msg := &t.Messages[i]
		if !msg.Deleted && msg.Author == f.Author {
			return true
		}
	}
	return false
}

// Matcher reuses one compiled query across an interactive client's thread list.
type Matcher struct {
	filter Filter
	query  literal
}

func New(f Filter) Matcher {
	return Matcher{f, compile(f.Query)}
}

// Matches tests a single thread. For multiple threads, reuse a Matcher.
func Matches(t *session.Thread, f Filter) bool {
	return New(f).Matches(t)
}

func (m Matcher) Matches(t *session.Thread) bool {
	return m.match(t, nil)
}

// FirstMessage returns the index of the first matching body in a selected
// thread, or -1. Without a query only messages by the requested author match.
func (m Matcher) FirstMessage(t *session.Thread) int {
	for i := range m.Messages(t) {
		return i
	}
	return -1
}

// Messages yields the index and first matching byte range of each matching
// message in a selected thread. Author-only matches have a zero Span.
func (m Matcher) Messages(t *session.Thread) iter.Seq2[int, Span] {
	return func(yield func(int, Span) bool) {
		if t.Hidden() || len(m.query) == 0 && m.filter.Author == "" {
			return
		}
		for i := range t.Messages {
			msg := &t.Messages[i]
			if msg.Deleted {
				continue
			}
			if len(m.query) == 0 {
				if msg.Author == m.filter.Author && !yield(i, Span{}) {
					return
				}
				continue
			}
			for span := range m.query.spans(msg.Body) {
				if !yield(i, span) {
					return
				}
				break // one result per message, even with repeated text
			}
		}
	}
}

// A nil hit requests only a decision, not snippets or message records.
func (m Matcher) match(t *session.Thread, hit *ThreadHit) bool {
	if !m.filter.accepts(t) {
		return false
	}
	if hit == nil && len(m.query) == 0 {
		return true
	}
	for i, span := range m.Messages(t) {
		if hit == nil {
			return true
		}
		msg := &t.Messages[i]
		if len(hit.Messages) == 0 {
			hit.Snippet = snippet(msg.Body, span)
		}
		hit.Messages = append(hit.Messages, *msg)
	}
	if hit != nil && len(hit.Messages) > 0 {
		return true
	}
	if len(m.query) == 0 {
		hit.Snippet = snippet(t.Anchor.Quote, Span{})
		return true
	}
	for _, quote := range [...]string{t.Anchor.Quote, t.OriginalQuote} {
		for span := range m.query.spans(quote) {
			if hit != nil {
				hit.Snippet = snippet(quote, span)
			}
			return true
		}
		if t.Anchor.Quote == t.OriginalQuote {
			break
		}
	}
	return false
}

// Result contains only public matches from the supplied snapshot, in source
// and review order respectively. Placement is copied, never inferred from text.
type Result struct {
	Path       string      `json:"path"`
	Revision   string      `json:"revision"`
	DocumentID string      `json:"document_id"`
	Source     []SourceHit `json:"source"`
	Threads    []ThreadHit `json:"threads"`
}

type SourceHit struct {
	Span
	Snippet string `json:"snippet"`
}

type ThreadHit struct {
	ID            string           `json:"id"`
	Author        string           `json:"author"`
	Assignee      string           `json:"assignee,omitempty"`
	Status        string           `json:"status"`
	Quote         string           `json:"quote"`
	OriginalQuote string           `json:"original_quote"`
	Unhighlighted bool             `json:"unhighlighted,omitempty"`
	Location      anchor.Location  `json:"location"`
	Snippet       string           `json:"snippet"`
	Messages      []review.Message `json:"messages"`
}

func Search(v session.View, f Filter) Result {
	result := Result{
		Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID,
		Source: []SourceHit{}, Threads: []ThreadHit{},
	}
	m := New(f)
	if !f.threadsOnly() {
		for span := range m.query.spans(v.Markdown) {
			result.Source = append(result.Source, SourceHit{span, snippet(v.Markdown, span)})
		}
	}
	for i := range v.Threads {
		t := &v.Threads[i]
		hit := ThreadHit{Messages: []review.Message{}}
		if !m.match(t, &hit) {
			continue
		}
		hit.ID, hit.Author, hit.Assignee, hit.Status = t.ID, t.Author, t.Assignee, t.Status
		hit.Quote, hit.OriginalQuote = t.Anchor.Quote, t.OriginalQuote
		hit.Unhighlighted, hit.Location = t.Unhighlighted, t.Location
		result.Threads = append(result.Threads, hit)
	}
	return result
}

// Keep the exact match with up to 32 bytes of context on each side, without
// splitting a UTF-8 character. A filter-only result previews the beginning.
func snippet(text string, span Span) string {
	const context = 32
	start := max(0, span.Start-context)
	end := span.End + min(context, len(text)-span.End)
	for start < span.Start && !utf8.RuneStart(text[start]) {
		start++
	}
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[start:end]
}
