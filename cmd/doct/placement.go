package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type placementPage struct {
	Path       string               `json:"path"`
	DocumentID string               `json:"document_id"`
	Instance   string               `json:"instance,omitempty"`
	Revision   string               `json:"revision"`
	ThreadID   string               `json:"thread_id"`
	Quote      string               `json:"quote"`
	Candidates []placementCandidate `json:"candidates"`
	NextStart  *int                 `json:"next_start,omitempty"`
	NextCursor string               `json:"next_cursor,omitempty"`
	Guidance   string               `json:"guidance"`
}

type placementCandidate struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// The fixed-format reference binds review, revision, thread and exact stored
// selection, but not unrelated replies. Also pin the page boundary and listener.
func placementCursor(ref, instance string, start int) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s:%d:%s", ref, start, instance)
	return fmt.Sprintf("sha256:%x", h.Sum(nil))
}

func (c command) reattachCandidates(ctx context.Context) (placementPage, error) {
	v, err := session.ReadThreads(ctx, c.path, session.ThreadFilter{ID: c.ID})
	if err != nil {
		return placementPage{}, err
	}
	if len(v.Threads) != 1 {
		return placementPage{}, fmt.Errorf("thread %q not found", c.ID)
	}
	t := &v.Threads[0]
	if !t.Target.IsZero() {
		return placementPage{}, errors.New("only text threads can be reattached")
	}
	if err := t.Anchor.Validate(); err != nil {
		return placementPage{}, err
	}
	quote := t.Anchor.Quote
	from := 0
	var ref string
	if c.Start != nil {
		from = *c.Start
		ref, err = review.Reference(v.DocumentID, v.Revision, &t.Thread)
		if err != nil || c.Revision != v.Revision || c.cursor != placementCursor(ref, v.Instance, from) ||
			from > len(v.Markdown) || !strings.HasPrefix(v.Markdown[from:], quote) {
			return placementPage{}, fmt.Errorf("%w: inspect placements again from the first page", session.ErrStale)
		}
	}
	const pageSize = 16
	page := placementPage{
		Path: c.path, DocumentID: v.DocumentID, Instance: v.Instance, Revision: v.Revision,
		ThreadID: c.ID, Quote: quote, Candidates: []placementCandidate{},
		Guidance: "Check the context even for one match. To move the thread, use doct reattach with --quote, --start and this --revision.",
	}
	for start := range anchor.ExactStarts(v.Markdown, quote, from) {
		if len(page.Candidates) == pageSize {
			if ref == "" {
				ref, err = review.Reference(v.DocumentID, v.Revision, &t.Thread)
				if err != nil {
					return placementPage{}, err
				}
			}
			next := start
			page.NextStart = &next
			page.NextCursor = placementCursor(ref, v.Instance, next)
			break
		}
		end := start + len(quote)
		// Keep context bounded even for a single long line. Slice only at
		// code point boundaries and emit the shared quote just once.
		left, right := max(0, start-72), min(len(v.Markdown), end+72)
		for left < start && !utf8.RuneStart(v.Markdown[left]) {
			left++
		}
		for right < len(v.Markdown) && !utf8.RuneStart(v.Markdown[right]) {
			right--
		}
		page.Candidates = append(page.Candidates, placementCandidate{
			Start: start, End: end, Before: v.Markdown[left:start], After: v.Markdown[end:right],
		})
	}
	if len(page.Candidates) == 0 {
		page.Guidance = "No exact matches. Select replacement text manually, then use doct reattach with --quote, --start and this --revision."
	}
	return page, nil
}

func (p placementPage) print(w io.Writer) {
	fmt.Fprintf(w, "Thread %q in %q at revision %s\nQuote: %q\n", p.ThreadID, p.Path, printable(p.Revision), p.Quote)
	for _, match := range p.Candidates {
		fmt.Fprintf(w, "UTF-8 bytes [%d, %d)  before: %q  after: %q\n", match.Start, match.End, match.Before, match.After)
	}
	if p.NextStart != nil {
		fmt.Fprintf(w, "More matches: repeat with --start %d --revision %s --cursor %s\n", *p.NextStart, printable(p.Revision), p.NextCursor)
	}
	fmt.Fprintln(w, p.Guidance)
}
