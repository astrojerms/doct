package finder_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestLiteralSourceOffsets(t *testing.T) {
	for _, tc := range []struct {
		text, query string
		want        []finder.Span
	}{
		{"aaAAA", "Aa", []finder.Span{{Start: 0, End: 2}, {Start: 2, End: 4}}},
		{"abababac", "ababac", []finder.Span{{Start: 2, End: 8}}},
		{"KkkKS kKS", "Kks", []finder.Span{{Start: 4, End: 9}, {Start: 10, End: 15}}},
		{"Σ σ ς", "σ", []finder.Span{{Start: 0, End: 2}, {Start: 3, End: 5}, {Start: 6, End: 8}}},
		{"é e\u0301 É", "é", []finder.Span{{Start: 0, End: 2}, {Start: 7, End: 9}}},
		{"界 **[A+]\r\n", "[a+]\r\n", []finder.Span{{Start: 6, End: 12}}},
		{"x\r\ny", "x\ny", nil},
		{"abc", ".*", nil},
		{"abc", "", nil},
		{"", "abc", nil},
	} {
		if got := finder.Source(tc.text, tc.query); !slices.Equal(got, tc.want) {
			t.Errorf("find %q in %q: got %+v, want %+v", tc.query, tc.text, got, tc.want)
		}
	}
}

func TestSourceResultOnUninitializedReview(t *testing.T) {
	pad := strings.Repeat("界", 12)
	v := session.View{Path: "./plan.md", Revision: "current", Markdown: pad + "KLOUD" + pad + "kloud"}
	r := finder.Search(v, finder.Filter{Query: "kloud"})
	if r.Path != v.Path || r.Revision != v.Revision || r.DocumentID != "" || r.Threads == nil || len(r.Threads) != 0 {
		t.Fatalf("wrong snapshot: %+v", r)
	}
	near := strings.Repeat("界", 10)
	want := []finder.SourceHit{
		{Span: finder.Span{Start: 36, End: 43}, Snippet: near + "KLOUD" + near},
		{Span: finder.Span{Start: 79, End: 84}, Snippet: near + "kloud"},
	}
	if !slices.Equal(r.Source, want) {
		t.Fatalf("repeated hits or UTF-8 context: %+v", r.Source)
	}
	for _, q := range []string{"", "missing"} {
		r := finder.Search(v, finder.Filter{Query: q})
		if r.Source == nil || len(r.Source) != 0 || r.Threads == nil || len(r.Threads) != 0 {
			t.Errorf("expected empty result arrays for %q: %+v", q, r)
		}
	}
}

func TestIntersectFiltersAndKeepMatchingReplies(t *testing.T) {
	const body = "**Question** and question\r\n<script>\x1b[2J</script>"
	thread := session.Thread{Thread: review.Thread{
		ID: "target", Author: "Sam", Assignee: "lee", Status: "open",
		OriginalQuote: "before", Anchor: anchor.Anchor{Quote: "after"},
		Messages: []review.Message{
			{ID: "start", Author: "Sam", Body: "first"},
			{ID: "reply", Author: "Jo", Body: body, EditedBy: "editor"},
			{ID: "later", Author: "Max", Body: "a question too"},
		},
	}, Location: anchor.Location{State: "detached"}}
	closed, other, absent := thread, thread, thread
	closed.ID, closed.Status = "closed", "resolved"
	other.ID, other.Assignee = "other", "Lee"
	absent.ID, absent.Messages = "absent", thread.Messages[2:]
	v := session.View{DocumentID: "doc", Markdown: "question", Threads: []session.Thread{closed, other, thread, absent}}
	f := finder.Filter{Query: "question", Author: "Jo", Assignee: "lee", Status: "open"}
	r := finder.Search(v, f)
	if r.DocumentID != v.DocumentID || len(r.Source) != 0 || len(r.Threads) != 1 {
		t.Fatalf("filters leaked other hits: %+v", r)
	}
	h := r.Threads[0]
	if h.ID != thread.ID || h.Author != "Sam" || h.Assignee != "lee" || h.Status != "open" || h.Location.State != "detached" ||
		!strings.HasPrefix(body, h.Snippet) || !strings.Contains(h.Snippet, "**Question**") || !slices.Equal(h.Messages, thread.Messages[1:]) {
		t.Fatalf("lost thread or raw matching messages: %+v", h)
	}
	m := finder.New(f)
	if m.FirstMessage(&thread) != 1 || !m.Matches(&thread) || m.Matches(&closed) || m.Matches(&other) || m.Matches(&absent) {
		t.Fatal("interactive navigation chose the wrong message or discussion")
	}
	for _, name := range []string{"jo", "J", "editor"} {
		if finder.Matches(&thread, finder.Filter{Author: name}) {
			t.Errorf("matched non-author %q", name)
		}
	}
	if !finder.Matches(&thread, finder.Filter{Author: "Sam", Query: "question"}) {
		t.Fatal("creator's thread missing for another participant's reply")
	}
	for _, only := range []finder.Filter{{Author: "Jo"}, {Status: "open"}, {Assignee: "lee"}} {
		only.Query = "question"
		if len(finder.Search(v, only).Source) != 0 {
			t.Errorf("thread filter leaked source hits: %+v", only)
		}
	}
	r = finder.Search(v, finder.Filter{Assignee: "lee", Status: "open"})
	if len(r.Threads) != 2 || r.Threads[0].ID != "target" || r.Threads[1].ID != "absent" || len(r.Threads[0].Messages) != 0 {
		t.Fatalf("filter-only order: %+v", r)
	}
	r = finder.Search(v, finder.Filter{Author: "Jo"})
	if len(r.Threads) != 3 || !slices.Equal(r.Threads[0].Messages, thread.Messages[1:2]) {
		t.Fatalf("author-only message identity: %+v", r)
	}
}

func TestSearchLimitCountsRowsNotMatchingReplies(t *testing.T) {
	v := session.View{
		Markdown: "hit hit",
		Threads: []session.Thread{
			{Thread: review.Thread{ID: "thread", Messages: []review.Message{
				{ID: "first", Body: "hit"}, {ID: "second", Body: "another HIT"},
			}}},
			{Thread: review.Thread{ID: "hidden", Deleted: true, OriginalQuote: "hit"}},
		},
	}
	f := finder.Filter{Query: "hit"}
	r, overflow := finder.SearchLimit(v, f, 3)
	if overflow || len(r.Source) != 2 || len(r.Threads) != 1 || len(r.Threads[0].Messages) != 2 || r.Threads[0].Messages[1].ID != "second" {
		t.Fatalf("partial discussion at exact bound: %+v, overflow=%v", r, overflow)
	}
	for _, limit := range []int{1, 2} {
		r, overflow := finder.SearchLimit(v, f, limit)
		if !overflow || len(r.Source) != 0 || len(r.Threads) != 0 {
			t.Fatalf("limit %d returned a silently truncated result: %+v, overflow=%v", limit, r, overflow)
		}
	}
}

func TestMessageRangesKeepOriginalSlots(t *testing.T) {
	thread := session.Thread{Thread: review.Thread{Messages: []review.Message{
		{ID: "withdrawn", Deleted: true, Body: "key"},
		{ID: "earlier", Body: "new edit: Key"},
		{ID: "selected", Body: "界key and key"},
	}}}
	m := finder.New(finder.Filter{Query: "key"})
	var matches []string
	for i, span := range m.Messages(&thread) {
		msg := thread.Messages[i]
		matches = append(matches, msg.ID+":"+msg.Body[span.Start:span.End])
	}
	if !slices.Equal(matches, []string{"earlier:Key", "selected:key"}) {
		t.Fatalf("lost message targets: %v", matches)
	}
}

func TestQuoteMatchesNeverGuessPlacement(t *testing.T) {
	v := session.View{Markdown: "old new new", Threads: []session.Thread{{
		Thread:   review.Thread{ID: "moved", Author: "Jo", OriginalQuote: "old", Anchor: anchor.Anchor{Quote: "new"}, Unhighlighted: true},
		Location: anchor.Location{State: "ambiguous"},
	}}}
	for _, q := range []string{"old", "new"} {
		f := finder.Filter{Query: q, Author: "Jo"}
		r := finder.Search(v, f)
		if len(r.Threads) != 1 || !finder.Matches(&v.Threads[0], f) || finder.New(f).FirstMessage(&v.Threads[0]) != -1 {
			t.Fatalf("highlight-only quote %q: %+v", q, r)
		}
		h := r.Threads[0]
		if !h.Unhighlighted || h.Location != v.Threads[0].Location || h.Snippet != q || h.Quote != "new" || h.OriginalQuote != "old" {
			t.Fatalf("search changed the passage: %+v", h)
		}
	}
}

func TestSearchOnlyVisibleSnapshot(t *testing.T) {
	v := session.View{
		HTML: "private-rendering", Instance: "private-session", Trash: []review.Control{{ID: "private-trash"}},
		Threads: []session.Thread{
			{Thread: review.Thread{ID: "private-thread", Author: "hidden", Deleted: true, OriginalQuote: "private-quote"}},
			{Thread: review.Thread{
				ID: "visible", Author: "Jo", Anchor: anchor.Anchor{Quote: "current"},
				Messages: []review.Message{
					{ID: "withdrawn", Author: "former", Deleted: true, Body: "private-withdrawn"},
					{ID: "edited", Author: "Jo", Body: "current"},
				},
				Suggestions: []review.Suggestion{{Replacement: "private-proposal"}},
			}, Controls: []review.Control{{Guard: "private-control"}}},
		},
	}
	for _, f := range []finder.Filter{{Query: "private"}, {Author: "former"}, {Author: "hidden"}} {
		if r := finder.Search(v, f); len(r.Threads) != 0 || len(r.Source) != 0 {
			t.Errorf("unexpected hidden hit for %+v: %+v", f, r)
		}
	}
	for _, q := range []string{"", "current"} {
		r := finder.Search(v, finder.Filter{Query: q})
		data, err := json.Marshal(r)
		if err != nil || bytes.Contains(data, []byte("private")) || len(r.Threads) != 1 || r.Threads[0].ID != "visible" {
			t.Fatalf("leaked non-result data for %q: %s, %v", q, data, err)
		}
	}
}
