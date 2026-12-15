package catalog_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestPortableLinksRequireTheExactVisibleParent(t *testing.T) {
	const thread, message = "a +&?/", "réponse=#1"
	v := snapshot("doc_A", "no original passage")
	v.Path = "old/location.md"
	v.Threads = []session.Thread{
		{Thread: review.Thread{ID: "other", Status: "open"}},
		{Thread: review.Thread{ID: thread, Status: "resolved", Unhighlighted: true,
			Messages: []review.Message{{ID: message, Body: "before"}}}, Location: anchor.Location{State: "detached"}},
	}
	for _, want := range []catalog.Target{
		{Kind: "document", DocumentID: "doc_A"},
		{Kind: "thread", DocumentID: "doc_A", ThreadID: thread},
		{Kind: "message", DocumentID: "doc_A", ThreadID: thread, MessageID: message},
	} {
		input := want
		if want.Kind == "message" {
			input.ThreadID = ""
		}
		fragment, err := catalog.Link(v, input)
		if err != nil || strings.Contains(fragment, v.Path) || strings.Contains(fragment, "before") {
			t.Fatalf("link %+v: %q, %v", input, fragment, err)
		}
		moved := v
		moved.Path = "new/location.md"
		if want.Kind == "message" {
			moved.Threads[1].Messages[0].Body = "edited"
		}
		got, err := catalog.Follow(moved, fragment)
		if err != nil || got != want {
			t.Fatalf("%q resolved to %+v, %v; want %+v", fragment, got, err, want)
		}
		moved.DocumentID = "doc_B"
		if _, err := catalog.Follow(moved, fragment); !errors.Is(err, catalog.ErrUnavailable) {
			t.Fatalf("wrong review accepted: %v", err)
		}
	}
	link := "#message?id=" + url.QueryEscape(message) + "&thread=" + url.QueryEscape(thread) + "&document=doc_A"
	if got, err := catalog.Follow(v, link); err != nil || got.MessageID != message || got.ThreadID != thread {
		t.Fatalf("parameter order/encoding changed target: %+v, %v", got, err)
	}
	wrong := "#message?document=doc_A&thread=other&id=" + url.QueryEscape(message)
	if _, err := catalog.Follow(v, wrong); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("substituted parent: %v", err)
	}
	v.Threads[1].Messages[0].Deleted = true
	if _, err := catalog.Follow(v, link); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("withdrawn message: %v", err)
	}
	v.Threads[1].Deleted = true
	if _, err := catalog.Link(v, catalog.Target{Kind: "thread", DocumentID: v.DocumentID, ThreadID: thread}); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("deleted discussion: %v", err)
	}
}

func TestPassageEvidenceNeverRelocates(t *testing.T) {
	v := snapshot("D", "é é")
	want := catalog.Target{Kind: "passage", DocumentID: "D", Revision: v.Revision, Start: 3, End: 5}
	fragment, err := catalog.Link(v, want)
	if err != nil || fragment != "#passage?document=D&revision="+url.QueryEscape(v.Revision)+"&start=3&end=5" {
		t.Fatalf("second occurrence: %q, %v", fragment, err)
	}
	if got, err := catalog.Follow(v, fragment); err != nil || got != want {
		t.Fatalf("passage resolved to %+v: %v", got, err)
	}
	if _, err := catalog.Follow(snapshot("D", "é é!"), fragment); !errors.Is(err, session.ErrStale) {
		t.Fatalf("unchanged words on new revision were not stale: %v", err)
	}
	for _, span := range [][2]int{{1, 5}, {0, 4}, {5, 6}, {-1, 1}, {2, 2}, {3, 1}} {
		bad := want
		bad.Start, bad.End = span[0], span[1]
		if _, err := catalog.Link(v, bad); !errors.Is(err, catalog.ErrInvalidLink) {
			t.Fatalf("accepted invalid range %v: %v", span, err)
		}
	}
	want.ThreadID = "extra"
	if _, err := catalog.Link(v, want); !errors.Is(err, catalog.ErrInvalidLink) {
		t.Fatalf("accepted mixed selectors: %v", err)
	}
}

func TestRejectAmbiguousOrMalformedFragments(t *testing.T) {
	passage := "#passage?document=D&revision=" + snapshot("D", "a").Revision
	for _, link := range []string{
		"", "https://host/#document?document=D", "#document?document=../D", "#document?document=D&path=a.md",
		"#document?document=D&%64ocument=D", "#document?document=D&", "#document?&document=D", "#unknown?document=D",
		"#thread?document=D", "#thread?document=D&thread=+", "#thread?document=D&thread=a=b", "#thread?document=D&thread=a#b",
		"#thread?document=D&thread=x;y=z", "#thread?document=D&thread=%ff", "#thread?document=D&thread=%xy",
		"#message?document=D&id=M", "#message?document=D&thread=T&id=M&id=M", "#message?document=D&thread=T&id=M&extra=",
		"#thread?document=D&thread=" + strings.Repeat("x", 4096),
		passage + "&start=0&end=0", passage + "&start=00&end=1", passage + "&start=%2B0&end=1", passage + "&start=0&end=01",
		passage + "&start=0&end=16777217", passage + "&start=0&end=18446744073709551616", passage + "&start=1&end=0",
		"#passage?document=D&revision=sha256:" + strings.Repeat("F", 64) + "&start=0&end=1",
	} {
		if got, err := catalog.Parse(link); !errors.Is(err, catalog.ErrInvalidLink) {
			t.Errorf("parsed %q as %+v: %v", link, got, err)
		}
	}
}
