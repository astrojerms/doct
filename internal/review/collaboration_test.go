package review

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func TestSuggestionHistory(t *testing.T) {
	f := NewFile()
	original := modelSelection(t, "café")
	thread, err := f.Add(original, "Ada", "Which spelling?")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal(f)
	if err != nil || bytes.Contains(legacy, []byte(`"suggestions"`)) || bytes.Contains(legacy, []byte(`"assignee"`)) {
		t.Fatalf("unexpected legacy encoding: %s, %v", legacy, err)
	}
	if err := thread.Assign("team.dev-2"); err != nil {
		t.Fatal(err)
	}
	// The proposal must target the relocated passage, not the thread's old offsets.
	doc := document.Snapshot{Markdown: []byte("New heading\nReview café here.")}
	loc := original.Locate(doc.Markdown, doc.Revision())
	if loc.State != "attached" || *loc.Start == original.Start {
		t.Fatalf("expected relocated passage: %+v", loc)
	}
	moved, err := anchor.Select(doc.Markdown, doc.Revision(), original.Quote, loc.Start)
	if err != nil {
		t.Fatal(err)
	}
	first, err := thread.Suggest(moved, "Bo Li", "cafe")
	if err != nil {
		t.Fatal(err)
	}
	if first.Author != "Bo Li" || first.Status != "pending" || first.Anchor != moved || first.Replacement != "cafe" {
		t.Fatalf("proposal lost selection or author: %+v", first)
	}
	proposed := *first
	deletion, err := thread.Suggest(moved, "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	found, s, err := f.Suggestion(proposed.ID)
	if err != nil || found != thread {
		t.Fatalf("suggestion lookup: %v, %v", found, err)
	}
	if err := s.Reject(); err != nil {
		t.Fatal(err)
	}
	if err := s.Reject(); err == nil {
		t.Fatal("rejected a decided suggestion twice")
	}
	proposed.Status = "rejected"
	if thread.Anchor != original || thread.Status != "open" || thread.Messages[0].Body != "Which spelling?" {
		t.Fatalf("changed original discussion: %+v", thread)
	}
	thread.SetResolved(true)
	if err := thread.Reattach(modelSelection(t, "different passage")); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := decodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	got, pending, err := loaded.Suggestion(deletion.ID)
	if err != nil || pending.Status != "pending" || pending.Replacement != "" ||
		!reflect.DeepEqual(got.Suggestions, []Suggestion{proposed, *deletion}) || got.Assignee != "team.dev-2" {
		t.Fatalf("lost proposal history: %+v, %v", got, err)
	}
	pending.Status = "accepted"
	if err := pending.Reject(); err == nil || pending.Status != "accepted" {
		t.Fatal("overturned an accepted suggestion")
	}
}

func TestSuggestionDiff(t *testing.T) {
	for _, tc := range []struct{ quote, replacement, want string }{
		{"one\n**two**", "trois\nquatre", "- one\n- **two**\n+ trois\n+ quatre"},
		{"café", "", "- café"},
		{"line", "line\n", "- line\n+ line\n+ "},
		{"a\r\nb", "  ", "- a\r\n- b\n+   "},
	} {
		s := Suggestion{Anchor: anchor.Anchor{Quote: tc.quote}, Replacement: tc.replacement}
		if got := s.Diff(); got != tc.want {
			t.Errorf("diff: got %q, want %q", got, tc.want)
		}
	}
}

func TestInvalidProposalPreservesThread(t *testing.T) {
	f := NewFile()
	a := modelSelection(t, "passage")
	thread, err := f.Add(a, "Ada", "why?")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{thread.ID, thread.Messages[0].ID, "", " ", "\xff"} {
		if _, _, err := f.Suggestion(id); err == nil {
			t.Errorf("found suggestion for %q", id)
		}
	}
	wrongStart, broken := a, a
	wrongStart.Start++
	broken.Revision = "sha256:abc"
	for _, tc := range []struct {
		selection           anchor.Anchor
		author, replacement string
	}{
		{a, "Ada", a.Quote},
		{a, " ", "new"},
		{a, "Ada", "\xff"},
		{wrongStart, "Ada", "new"},
		{broken, "Ada", "new"},
		{modelSelection(t, "different"), "Ada", "new"},
	} {
		if _, err := thread.Suggest(tc.selection, tc.author, tc.replacement); err == nil {
			t.Errorf("accepted invalid proposal: %+v", tc)
		}
	}
	thread.SetResolved(true)
	if _, err := thread.Suggest(a, "Ada", "new"); err == nil || len(thread.Suggestions) != 0 {
		t.Fatalf("invalid proposal changed history: %+v", thread)
	}
}

func TestValidateStoredProposals(t *testing.T) {
	f := NewFile()
	a := modelSelection(t, "passage")
	thread, err := f.Add(a, "Ada", "why?")
	if err != nil {
		t.Fatal(err)
	}
	if err := thread.Assign("team"); err != nil {
		t.Fatal(err)
	}
	if _, err := thread.Suggest(a, "Ada", "new"); err != nil {
		t.Fatal(err)
	}
	s, err := thread.Suggest(a, "Bo", "")
	if err != nil {
		t.Fatal(err)
	}
	valid := *s
	for _, tc := range []struct {
		name    string
		corrupt func(*Suggestion)
	}{
		{"missing ID", func(s *Suggestion) { s.ID = "" }},
		{"document collision", func(s *Suggestion) { s.ID = f.DocumentID }},
		{"thread collision", func(s *Suggestion) { s.ID = thread.ID }},
		{"message collision", func(s *Suggestion) { s.ID = thread.Messages[0].ID }},
		{"duplicate proposal", func(s *Suggestion) { s.ID = thread.Suggestions[0].ID }},
		{"blank author", func(s *Suggestion) { s.Author = " " }},
		{"missing creation", func(s *Suggestion) { s.CreatedAt = time.Time{} }},
		{"invalid status", func(s *Suggestion) { s.Status = "resolved" }},
		{"invalid revision", func(s *Suggestion) { s.Anchor.Revision = "bad" }},
		{"invalid range", func(s *Suggestion) { s.Anchor.Start = -1 }},
		{"invalid replacement", func(s *Suggestion) { s.Replacement = "\xff" }},
		{"no change", func(s *Suggestion) { s.Replacement = a.Quote }},
	} {
		*s = valid
		tc.corrupt(s)
		if err := f.Validate(); err == nil {
			t.Errorf("accepted %s", tc.name)
		}
	}
	*s = valid
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ from, to string }{
		{`"replacement":"",`, ``},
		{`"replacement":""`, `"replacement":null`},
		{`"replacement":""`, `"replacement":"", "replacement":"x"`},
		{`"replacement":""`, `"replacement":"", "other":1`},
		{`"assignee":"team"`, `"assignee":""`},
		{`"assignee":"team"`, `"assignee":"not a handle"`},
	} {
		bad := strings.Replace(string(data), tc.from, tc.to, 1)
		if _, err := decodeFile([]byte(bad)); err == nil {
			t.Errorf("accepted malformed sidecar after %q -> %q", tc.from, tc.to)
		}
	}
}

func TestInbox(t *testing.T) {
	assigned := Thread{ID: "assigned", Status: "open"}
	if err := assigned.Assign("team-2.dev"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"@team", "A B", "-agent", ".agent", "a/b", "ø", "\xff", "agent\n"} {
		if err := assigned.Assign(bad); err == nil || assigned.Assignee != "team-2.dev" {
			t.Errorf("assignment changed for %q", bad)
		}
	}
	mentioned := Thread{ID: "mentioned", Status: "open", Messages: []Message{{Body: "question"}, {Body: "(@team-2.dev), @team-2.dev: review?"}}}
	both := Thread{ID: "both", Status: "open", Assignee: "team-2.dev", Messages: []Message{{Body: "@team-2.dev"}}}
	closed := both
	closed.SetResolved(true)
	other := Thread{ID: "other", Status: "open", Author: "team-2.dev", OriginalQuote: "@team-2.dev", Messages: []Message{{
		Body: `me@team-2.dev me+@team-2.dev "a b"@team-2.dev @team-2.devx @team-2.dev-2 @team-2.dev_ @team-2.dev.ops @TEAM-2.dev @@team-2.dev é@team-2.dev @team-2.devø`,
	}}}
	threads := []Thread{assigned, closed, mentioned, other, both}
	if got := Inbox(threads, "team-2.dev"); !reflect.DeepEqual(got, []Thread{assigned, mentioned, both}) {
		t.Fatalf("inbox: %+v", got)
	}
	if err := threads[0].Assign(""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"team-2.dev", "team", ""} {
		if got := Inbox(threads[:2], name); got == nil || len(got) != 0 {
			t.Fatalf("inbox for %q after clearing: %#v", name, got)
		}
	}
}
