// Package catalog queries current, authorized workspace views. It owns no
// project handles, transport, cache or selected document.
package catalog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const (
	PageSize        = 200
	MaxFieldBytes   = 4096
	MaxSnippetBytes = 256
)

var ErrInvalidQuery = errors.New("invalid workspace query")

type Query struct {
	Op       string   `json:"op"`
	Query    string   `json:"query,omitempty"`
	Author   string   `json:"author,omitempty"`
	Assignee string   `json:"assignee,omitempty"`
	Status   string   `json:"status,omitempty"`
	As       string   `json:"as,omitempty"`
	Offset   int      `json:"offset,omitempty"`
	Allow    []string `json:"allow,omitempty"`
}

// Validate checks syntax, not the caller's authority. Validate before JSON
// encoding: an explicitly empty allowlist must never become an omitted one.
func (q Query) Validate() error {
	_, err := q.scope()
	return err
}

func (q Query) scope() (map[string]bool, error) {
	for _, value := range [...]string{q.Query, q.Author, q.Assignee, q.Status, q.As} {
		if len(value) > MaxFieldBytes || !utf8.ValidString(value) {
			return nil, ErrInvalidQuery
		}
	}
	filters := q.Query != "" || q.Author != "" || q.Assignee != "" || q.Status != ""
	if q.Offset < 0 || q.Op != "search" && filters || q.Op != "inbox" && q.As != "" {
		return nil, ErrInvalidQuery
	}
	switch q.Op {
	case "list":
		if q.Offset != 0 {
			return nil, ErrInvalidQuery
		}
	case "search":
		if q.Author != "" && strings.TrimSpace(q.Author) == "" ||
			q.Assignee != "" && !review.ValidHandle(q.Assignee) ||
			q.Status != "" && q.Status != "open" && q.Status != "resolved" {
			return nil, ErrInvalidQuery
		}
	case "inbox":
		if q.As != "" && !review.ValidHandle(q.As) {
			return nil, ErrInvalidQuery
		}
	default:
		return nil, ErrInvalidQuery
	}
	if q.Allow == nil {
		return nil, nil
	}
	if len(q.Allow) == 0 || len(q.Allow) > project.MaxDocuments {
		return nil, ErrInvalidQuery
	}
	allow := make(map[string]bool, len(q.Allow))
	for _, id := range q.Allow {
		if !project.ValidID(id) || allow[id] {
			return nil, ErrInvalidQuery
		}
		allow[id] = true
	}
	return allow, nil
}

type Result struct {
	Instance  string         `json:"instance,omitempty"`
	Actor     *session.Actor `json:"actor,omitempty"`
	Documents []Entry        `json:"documents"`
	Matches   []Match        `json:"matches"`
	HasMore   bool           `json:"has_more"`
	Partial   bool           `json:"partial,omitempty"`
}

type Entry struct {
	DocumentID string         `json:"document_id"`
	Path       string         `json:"path"`
	Revision   string         `json:"revision"`
	Actor      *session.Actor `json:"actor,omitempty"`
	Threads    int            `json:"threads"`
	Open       int            `json:"open"`
}

type Match struct {
	DocumentID string          `json:"document_id"`
	Path       string          `json:"path"`
	Revision   string          `json:"revision"`
	Kind       string          `json:"kind"`
	ThreadID   string          `json:"thread_id,omitempty"`
	MessageID  string          `json:"message_id,omitempty"`
	Start      int             `json:"start"`
	End        int             `json:"end"`
	Snippet    string          `json:"snippet"`
	Fragment   string          `json:"fragment"`
	Reasons    []string        `json:"reasons,omitempty"`
	Target     artifact.Target `json:"target,omitzero"`
}

// Run requires configured documents already narrowed by the principal's
// grants. The optional request allowlist only narrows that set. A failed
// binding contributes no metadata. The caller must recheck project and login
// validity before disclosing even an empty result.
func Run(ctx context.Context, q Query, docs []project.Document, actor string, read func(context.Context, string) (session.View, error)) (Result, error) {
	allow, err := q.scope()
	if err != nil || len(docs) > project.MaxDocuments || len(actor) > MaxFieldBytes {
		return Result{}, ErrInvalidQuery
	}
	p := page{Result: Result{Documents: []Entry{}, Matches: []Match{}}, skip: q.Offset}
	if q.Op == "inbox" {
		if actor == "" && q.As == "" || actor != "" && q.As != "" && actor != q.As {
			return Result{}, ErrInvalidQuery
		}
		if actor != "" {
			q.As = actor
		}
		// Protected human display names need not be routable handles.
		if !review.ValidHandle(q.As) {
			return p.Result, ctx.Err()
		}
	}
	byPath := func(a, b project.Document) int { return strings.Compare(a.Path, b.Path) }
	if !slices.IsSortedFunc(docs, byPath) {
		docs = slices.Clone(docs)
		slices.SortFunc(docs, byPath)
	}
	matcher := finder.New(finder.Filter{Query: q.Query, Author: q.Author, Assignee: q.Assignee, Status: q.Status})
	for _, doc := range docs {
		if allow != nil && !allow[doc.DocumentID] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		v, err := read(ctx, doc.DocumentID)
		// A racing publication isn't evidence of lost access. Do not
		// advertise a reduced tree, tool scope or page of matches.
		if errors.Is(err, review.ErrBusy) {
			return Result{}, review.ErrBusy
		}
		if err != nil || v.DocumentID != doc.DocumentID || !validRevision(v.Revision) {
			continue
		}
		if v.Actor != nil && v.Actor.Name != actor {
			return Result{}, session.ErrAccess
		}
		switch q.Op {
		case "list":
			p.Documents = append(p.Documents, entry(doc.Path, &v))
		case "search":
			p.search(doc.Path, &v, matcher)
		case "inbox":
			p.inbox(doc.Path, &v, q.As)
		}
		if p.HasMore {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return p.Result, nil
}

func entry(path string, v *session.View) Entry {
	e := Entry{Path: path, DocumentID: v.DocumentID, Revision: v.Revision, Actor: v.Actor}
	for i := range v.Threads {
		t := &v.Threads[i]
		if !t.Hidden() {
			e.Threads++
			if t.Status == "open" {
				e.Open++
			}
		}
	}
	return e
}

type page struct {
	Result
	skip int
}

// Do not retain an entire source through a small substring of one hit.
func snippet(text string) string {
	if len(text) > MaxSnippetBytes {
		end := MaxSnippetBytes
		for !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end]
	}
	return strings.Clone(text)
}

func (p *page) take() bool {
	if p.skip > 0 {
		p.skip--
		return false
	}
	p.HasMore = len(p.Matches) == PageSize
	return !p.HasMore
}

func (p *page) search(path string, v *session.View, matcher finder.Matcher) {
	for span := range matcher.Source(v.Markdown) {
		if p.take() {
			t := Target{Kind: "passage", DocumentID: v.DocumentID, Revision: v.Revision, Start: span.Start, End: span.End}
			fragment, err := t.Fragment()
			if err != nil {
				p.Partial = true
				continue
			}
			p.Matches = append(p.Matches, Match{
				Path: path, DocumentID: v.DocumentID, Revision: v.Revision, Kind: t.Kind,
				Start: span.Start, End: span.End, Snippet: snippet(span.Snippet(v.Markdown)), Fragment: fragment,
			})
		}
		if p.HasMore {
			return
		}
	}
	for i := range v.Threads {
		thread := &v.Threads[i]
		if id, text, ok := matcher.Preview(thread); ok {
			p.discussion(path, v, thread, id, text, nil)
			if p.HasMore {
				return
			}
		}
	}
}

func (p *page) discussion(path string, v *session.View, thread *session.Thread, message, text string, reasons []string) {
	// Escaping costs at most three bytes per byte of a child ID. If even
	// that fits, a skipped row needs no fragment allocation. Otherwise we
	// must check whether this discussion actually contributes a row.
	if p.skip > 0 && len("#thread?document=&thread=")+len(v.DocumentID)+3*len(thread.ID) <= maxFragment {
		p.skip--
		return
	}
	t := Target{Kind: "thread", DocumentID: v.DocumentID, ThreadID: thread.ID}
	if message != "" {
		t.Kind, t.MessageID = "message", message
	}
	fragment, err := t.Fragment()
	if err != nil && message != "" {
		// A legacy message ID may be too long to share. The matching
		// discussion is still a valid result if it can be linked exactly.
		t.Kind, t.MessageID = "thread", ""
		fragment, err = t.Fragment()
	}
	if err != nil {
		p.Partial = true
		return
	}
	if p.take() {
		p.Matches = append(p.Matches, Match{
			Path: path, DocumentID: v.DocumentID, Revision: v.Revision, Kind: t.Kind,
			ThreadID: thread.ID, MessageID: t.MessageID, Snippet: snippet(text), Fragment: fragment, Reasons: reasons,
			Target: thread.Target,
		})
	}
}
