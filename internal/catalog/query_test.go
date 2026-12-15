package catalog_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func snapshot(id, text string) session.View {
	s := document.Snapshot{Markdown: []byte(text)}
	return session.View{DocumentID: id, Revision: s.Revision(), Markdown: text}
}

func query(t *testing.T, q catalog.Query, views ...session.View) catalog.Result {
	t.Helper()
	var docs []project.Document
	byID := make(map[string]session.View)
	for _, v := range views {
		docs = append(docs, project.Document{DocumentID: v.DocumentID, Path: v.DocumentID + "/notes.md"})
		byID[v.DocumentID] = v
	}
	result, err := catalog.Run(t.Context(), q, docs, "", func(_ context.Context, id string) (session.View, error) {
		return byID[id], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestNarrowBeforeReadingAndCountVisibleThreads(t *testing.T) {
	docs := []project.Document{
		{DocumentID: "B", Path: "z/notes.md"}, {DocumentID: "A", Path: "A/notes.md"},
		{DocumentID: "private", Path: "hidden/notes.md"}, {DocumentID: "lost", Path: "missing.md"},
		{DocumentID: "substituted", Path: "swapped.md"},
	}
	q := catalog.Query{Op: "list", Allow: []string{"B", "A", "lost", "substituted", "unknown"}}
	r, err := catalog.Run(t.Context(), q, docs, "jo", func(_ context.Context, id string) (session.View, error) {
		v := snapshot(id, "identical")
		v.Actor = &session.Actor{Name: "jo", Agent: true, Role: "reader"}
		switch id {
		case "A":
			v.Threads = []session.Thread{
				{Thread: review.Thread{Status: "open", Unhighlighted: true}},
				{Thread: review.Thread{Status: "open"}},
				{Thread: review.Thread{Status: "open", Deleted: true}},
				{Thread: review.Thread{Status: "resolved"}, Location: anchor.Location{State: "detached"}},
			}
		case "B":
			v.Actor.Role = "proposer"
		case "lost":
			return v, errors.New("private path details")
		case "substituted":
			v.DocumentID = "B"
		default:
			t.Fatalf("out-of-scope read of %q", id)
		}
		return v, nil
	})
	if err != nil || len(r.Documents) != 2 {
		t.Fatalf("tree: %+v, %v", r, err)
	}
	a, b := r.Documents[0], r.Documents[1]
	if a.DocumentID != "A" || a.Path != "A/notes.md" || a.Threads != 3 || a.Open != 2 || a.Actor.Role != "reader" ||
		b.DocumentID != "B" || b.Path != "z/notes.md" || b.Threads != 0 || b.Actor.Role != "proposer" {
		t.Fatalf("identity, count or grant mismatch: %+v", r.Documents)
	}
}

func TestSearchRangesDiscussionIdentityAndVisibility(t *testing.T) {
	a := snapshot("A", "界 K k")
	a.Threads = []session.Thread{
		{Thread: review.Thread{ID: "gone", Deleted: true, Anchor: anchor.Anchor{Quote: "private k"}}},
		{Thread: review.Thread{ID: "same", Author: "Jo", Status: "open", Assignee: "sam",
			Anchor: anchor.Anchor{Quote: "new"}, OriginalQuote: "old", Messages: []review.Message{
				{ID: "gone", Author: "former", Deleted: true, Body: "private k"},
				{ID: "first", Author: "lee", Body: "Key"},
				{ID: "later", Author: "sam", Body: "k"},
			}, Suggestions: []review.Suggestion{{Replacement: "private k"}}}},
	}
	b := a
	b.DocumentID = "B"
	q := catalog.Query{Op: "search", Query: "K"}
	r := query(t, q, b, a)
	if len(r.Matches) != 6 {
		t.Fatalf("expected two passages and a discussion per document: %+v", r)
	}
	for i, v := range []session.View{a, b} {
		matches := r.Matches[3*i : 3*i+3]
		if matches[0].Start != 4 || matches[0].End != 7 || matches[1].Start != 8 || matches[1].End != 9 ||
			matches[2].ThreadID != "same" || matches[2].MessageID != "first" || matches[2].Snippet != "Key" {
			t.Fatalf("wrong occurrence or message: %+v", matches)
		}
		for _, m := range matches {
			target, err := catalog.Follow(v, m.Fragment)
			if err != nil || m.DocumentID != v.DocumentID || m.Revision != v.Revision || m.Path != v.DocumentID+"/notes.md" ||
				target.Kind != m.Kind || target.ThreadID != m.ThreadID || target.MessageID != m.MessageID || target.Start != m.Start || target.End != m.End {
				t.Fatalf("wrong target: %+v -> %+v, %v", m, target, err)
			}
		}
	}
	q.Author, q.Assignee, q.Status = "Jo", "sam", "open"
	if got := query(t, q, a).Matches; len(got) != 1 || got[0].MessageID != "first" {
		t.Fatalf("intersected author filter should select another participant's reply: %+v", got)
	}
	for _, filter := range []catalog.Query{
		{Op: "search", Query: "private"}, {Op: "search", Author: "former"},
		{Op: "search", Query: "K", Assignee: "Sam"}, {Op: "search", Query: "K", Status: "resolved"},
	} {
		if got := query(t, filter, a).Matches; len(got) != 0 {
			t.Fatalf("unexpected matches for %+v: %+v", filter, got)
		}
	}
	for _, text := range []string{"", "old"} {
		got := query(t, catalog.Query{Op: "search", Query: text}, a).Matches
		if len(got) != 1 || got[0].Kind != "thread" || got[0].ThreadID != "same" {
			t.Fatalf("discussion without message match: %+v", got)
		}
	}
}

func TestPageBoundaryAcrossSourceThreadsAndDocuments(t *testing.T) {
	a := snapshot("A", strings.Repeat("x", catalog.PageSize))
	b := snapshot("B", "x")
	q := catalog.Query{Op: "search", Query: "x"}
	if r := query(t, q, a); r.HasMore || len(r.Matches) != catalog.PageSize {
		t.Fatalf("last full page: %d matches, has_more=%v", len(r.Matches), r.HasMore)
	}
	a.Threads = []session.Thread{{Thread: review.Thread{ID: "next", Anchor: anchor.Anchor{Quote: "x"}}}}
	docs := []project.Document{{DocumentID: "A", Path: "A/notes.md"}, {DocumentID: "B", Path: "B/notes.md"}}
	r, err := catalog.Run(t.Context(), q, docs, "", func(_ context.Context, id string) (session.View, error) {
		if id != "A" {
			t.Fatal("continued reading after finding the next row")
		}
		return a, nil
	})
	if err != nil || !r.HasMore || len(r.Matches) != catalog.PageSize || r.Matches[catalog.PageSize-1].End != len(a.Markdown) {
		t.Fatalf("bad first page: %d matches, has_more=%v, %v", len(r.Matches), r.HasMore, err)
	}
	q.Offset += len(r.Matches)
	next := query(t, q, b, a)
	if next.HasMore || len(next.Matches) != 2 || next.Matches[0].ThreadID != "next" || next.Matches[1].DocumentID != "B" {
		t.Fatalf("bad second page: %+v", next)
	}
}

func TestBoundPreviewsWithoutTruncatingIdentities(t *testing.T) {
	text := strings.Repeat("界", 100)
	v := snapshot("A", text)
	long := strings.Repeat("?", 2000)
	v.Threads = []session.Thread{
		{Thread: review.Thread{ID: long, Anchor: anchor.Anchor{Quote: text}}},
		{Thread: review.Thread{ID: "valid", Messages: []review.Message{{ID: long, Body: text}}}},
	}
	r := query(t, catalog.Query{Op: "search", Query: text}, v)
	if !r.Partial || len(r.Matches) != 2 || r.Matches[0].End != len(text) || r.Matches[1].Kind != "thread" ||
		r.Matches[1].ThreadID != "valid" || r.Matches[1].MessageID != "" || r.Matches[1].Fragment != "#thread?document=A&thread=valid" {
		t.Fatalf("lost identity or silent omission: %+v", r)
	}
	for _, m := range r.Matches {
		if len(m.Snippet) > catalog.MaxSnippetBytes || !utf8.ValidString(m.Snippet) || !strings.HasPrefix(text, m.Snippet) {
			t.Fatalf("bad UTF-8 snippet: %q", m.Snippet)
		}
	}
}

func TestInboxCombinesOnlyCurrentOpenWork(t *testing.T) {
	v := snapshot("A", "ok ok")
	start, end := 0, 2
	request := review.Message{ID: "question", Request: &review.ReviewRequest{To: "sam", Revision: v.Revision, Quote: "ok"}}
	thread := session.Thread{
		Thread: review.Thread{ID: "same", Status: "open", Assignee: "sam", Anchor: anchor.Anchor{Quote: "ok"},
			Messages: []review.Message{{ID: "ping", Body: "@sam @sam"}, request}},
		Location: anchor.Location{State: "attached", Start: &start, End: &end},
	}
	v.Threads = []session.Thread{thread}
	b := snapshot("B", v.Markdown)
	thread.Assignee, thread.Messages = "", []review.Message{request, {ID: "email", Body: "name@sam"}, {Deleted: true, Body: "@sam"}}
	b.Threads = []session.Thread{thread}
	q := catalog.Query{Op: "inbox", As: "sam"}
	matches := query(t, q, b, v).Matches
	if len(matches) != 2 || matches[0].DocumentID != "A" || matches[1].DocumentID != "B" ||
		!slices.Equal(matches[0].Reasons, []string{"assignment", "mention", "request"}) ||
		!slices.Equal(matches[1].Reasons, []string{"request"}) || len(session.Inbox(b, "sam")) != 0 {
		t.Fatalf("wrong identity, reasons, or single-file inbox: %+v", matches)
	}
	start, end = 3, 5
	if got := query(t, q, v, b).Matches; len(got) != 1 || !slices.Equal(got[0].Reasons, []string{"assignment", "mention"}) {
		t.Fatalf("a different copy retained a request: %+v", got)
	}
	start, end = 0, 2
	for _, change := range []func(*session.View){
		func(v *session.View) { v.Threads[0].Status = "resolved" },
		func(v *session.View) { v.Threads[0].Deleted = true },
		func(v *session.View) { v.Threads[0].Location.State = "detached" },
		func(v *session.View) { v.Revision = snapshot("B", "ok ok!").Revision },
		func(v *session.View) {
			v.Threads[0].Messages = append(v.Threads[0].Messages, review.Message{Response: &review.ReviewResponse{RequestID: request.ID, Outcome: "approve"}})
		},
	} {
		changed := b
		changed.Threads = []session.Thread{thread}
		change(&changed)
		if got := query(t, q, changed).Matches; len(got) != 0 {
			t.Fatalf("ineligible request: %+v", got)
		}
	}
}

func TestBusyReviewDoesNotShrinkQueryScope(t *testing.T) {
	docs := []project.Document{{DocumentID: "A", Path: "a.md"}, {DocumentID: "B", Path: "b.md"}}
	for _, q := range []catalog.Query{{Op: "list"}, {Op: "search", Query: "same"}, {Op: "inbox", As: "jo"}} {
		r, err := catalog.Run(t.Context(), q, docs, "", func(_ context.Context, id string) (session.View, error) {
			if id == "B" {
				return session.View{}, review.ErrBusy
			}
			return snapshot(id, "same"), nil
		})
		if !errors.Is(err, review.ErrBusy) || len(r.Documents) != 0 || len(r.Matches) != 0 {
			t.Fatalf("%s returned a partial scope: %+v, %v", q.Op, r, err)
		}
	}
}

func TestInvalidQueriesNeverReadAndCancellationDiscardsResults(t *testing.T) {
	docs := []project.Document{{DocumentID: "A", Path: "a.md"}}
	for _, q := range []catalog.Query{
		{Op: "list", Allow: []string{}}, {Op: "list", Allow: []string{"A", "A"}}, {Op: "list", Allow: []string{"*"}},
		{Op: "list", Query: "x"}, {Op: "search", Offset: -1}, {Op: "search", Author: " "}, {Op: "search", Status: "all"},
		{Op: "search", Query: strings.Repeat("界", 1366)}, {Op: "search", Query: "\xff"}, {Op: "search", Assignee: "@sam"},
		{Op: "inbox", As: "other"}, {Op: "inbox", Author: "sam"}, {Op: "inbox", As: "@sam"}, {Op: "tree"},
	} {
		_, err := catalog.Run(t.Context(), q, docs, "sam", func(context.Context, string) (session.View, error) {
			t.Fatalf("read before validating %+v", q)
			return session.View{}, nil
		})
		if !errors.Is(err, catalog.ErrInvalidQuery) {
			t.Errorf("invalid query %+v: %v", q, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := catalog.Run(ctx, catalog.Query{Op: "list"}, docs, "", func(context.Context, string) (session.View, error) {
		cancel()
		return snapshot("A", "from a revoked session"), nil
	})
	if !errors.Is(err, context.Canceled) || len(r.Documents) != 0 {
		t.Fatalf("canceled query disclosed %+v, %v", r, err)
	}
}
