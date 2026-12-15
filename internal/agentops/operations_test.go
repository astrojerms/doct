package agentops

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func draft(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "draft.md")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func execute(t *testing.T, path string, q Request) any {
	t.Helper()
	result, err := Execute(t.Context(), path, q)
	if err != nil {
		t.Fatalf("%s: %v", q.Op, err)
	}
	return result
}

func TestSuggestUsesCurrentPlacementNotStoredStart(t *testing.T) {
	const line = "Use the queue for writes.\r\n"
	const moved = "# Café\r\n" + line
	path := draft(t, line)
	initial := execute(t, path, Request{Op: "comment", Quote: "queue", Body: "Which one?", Author: "Sam"}).(ReviewResult)
	if err := os.WriteFile(path, []byte(moved), 0600); err != nil {
		t.Fatal(err)
	}
	id := initial.Thread.ID
	current := execute(t, path, Request{Op: "read"}).(Source)
	proposal := execute(t, path, Request{Op: "suggest", ID: id, Author: "Lee", Replacement: "journal", Revision: current.Revision}).(SuggestionResult)
	s := proposal.Suggestion
	if s.Anchor.Revision != current.Revision || s.Anchor.Start != strings.Index(moved, "queue") || s.Anchor.Quote != "queue" {
		t.Fatalf("proposal pinned to wrong bytes: %+v", s.Anchor)
	}
	detail := execute(t, path, Request{Op: "thread", ID: id}).(ReviewResult)
	if detail.Thread.Anchor != initial.Thread.Anchor || detail.Diffs[s.ID] != proposal.Diff || !strings.Contains(proposal.Diff, "+ journal") {
		t.Fatalf("wrong thread evidence or diff: %+v", detail)
	}
	// Relocation before a proposal is valid, but a subsequent reattachment
	// invalidates acceptance even if the old bytes still match.
	fresh := execute(t, path, Request{Op: "suggest", ID: id, Author: "Lee", Replacement: "channel"}).(SuggestionResult)
	execute(t, path, Request{Op: "reattach", ID: id, Quote: "writes"})
	if _, err := Execute(t.Context(), path, Request{Op: "accept", ID: s.ID, Revision: current.Revision}); !errors.Is(err, session.ErrStale) {
		t.Fatalf("expected stale proposal after reattachment, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != moved {
		t.Fatalf("changed source after reattachment: %q, %v", got, err)
	}
	rejected := execute(t, path, Request{Op: "reject", ID: s.ID}).(SuggestionResult)
	if rejected.Suggestion.Status != "rejected" || rejected.Diff != proposal.Diff {
		t.Fatalf("decision lost the original proposal: %+v", rejected)
	}
	// Deliberately returning to the exact range restores placement, not
	// the old thread guard. A local decision without that guard is allowed.
	execute(t, path, Request{Op: "reattach", ID: id, Quote: "queue"})
	execute(t, path, Request{Op: "accept", ID: fresh.Suggestion.ID})
	got, err = os.ReadFile(path)
	if err != nil || string(got) != strings.Replace(moved, "queue", "channel", 1) {
		t.Fatalf("applied proposal to wrong target: %q, %v", got, err)
	}
}

func TestCollaborationRejectsStaleOrUnplacedWrites(t *testing.T) {
	const line = "Use a queue for writes.\n"
	path := draft(t, line)
	thread := execute(t, path, Request{Op: "highlight", Quote: "queue", Author: "Ann"}).(ReviewResult)
	id := thread.Thread.ID
	execute(t, path, Request{Op: "assign", ID: id, Assignee: "casey"})
	s := execute(t, path, Request{Op: "suggest", ID: id, Author: "Ann", Replacement: "journal"}).(SuggestionResult).Suggestion
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []Request{
		{Op: "assign", ID: id, Assignee: "lee"},
		{Op: "unassign", ID: id},
		{Op: "suggest", ID: id, Author: "Ann", Replacement: "channel"},
		{Op: "reject", ID: s.ID},
	} {
		q.Revision = "stale"
		if _, err := Execute(t.Context(), path, q); !errors.Is(err, session.ErrStale) {
			t.Errorf("%s should have rejected stale revision, got %v", q.Op, err)
		}
	}
	for _, assignee := range []string{"", "bad handle", "@casey"} {
		if _, err := Execute(t.Context(), path, Request{Op: "assign", ID: id, Assignee: assignee}); err == nil {
			t.Errorf("assign accepted invalid handle %q", assignee)
		}
	}
	for _, changed := range []string{line + line, "No matching passage."} {
		if err := os.WriteFile(path, []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Execute(t.Context(), path, Request{Op: "suggest", ID: id, Author: "Lee", Replacement: "channel"}); err == nil {
			t.Errorf("suggest accepted unplaced thread in %q", changed)
		}
	}
	after, err := os.ReadFile(path + ".doct.json")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed operations changed the review (%v): %s", err, after)
	}
}

func TestInboxIncludesCurrentLocationAndPreservesDiscussion(t *testing.T) {
	const line = "Try a journal for recovery.\n"
	path := draft(t, line)
	initial := execute(t, path, Request{Op: "inbox", Author: "lee"}).(ReviewResult)
	if initial.Threads == nil || len(initial.Threads) != 0 || initial.DocumentID != "" {
		t.Fatalf("unexpected empty inbox: %+v", initial)
	}
	thread := execute(t, path, Request{Op: "comment", Quote: "journal", Body: "@lee please check", Author: "Sam"}).(ReviewResult)
	execute(t, path, Request{Op: "assign", ID: thread.Thread.ID, Assignee: "lee"})
	if err := os.WriteFile(path, []byte(line+line), 0600); err != nil {
		t.Fatal(err)
	}
	got := execute(t, path, Request{Op: "inbox", Author: "lee"}).(ReviewResult)
	if got.Revision == thread.Revision || len(got.Threads) != 1 || got.Threads[0].Location.State != "ambiguous" ||
		got.Threads[0].Assignee != "lee" || len(got.Threads[0].Messages) != 1 || got.Threads[0].Messages[0].Body != "@lee please check" {
		t.Fatalf("unexpected inbox: %+v", got)
	}
}
