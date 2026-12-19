package offline

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

const discussionMarkdown = "Choose a worker.\n"

func discussionFixture(t *testing.T) review.File {
	t.Helper()
	doc := document.Snapshot{Markdown: []byte(discussionMarkdown)}
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	f := review.File{DocumentID: "review", Version: 1}
	for i, id := range []string{"first", "second"} {
		when := time.Unix(int64(i+1), 0).UTC()
		f.Threads = append(f.Threads, review.Thread{
			ID: id, Author: "Sam", Status: "open", Assignee: "lee", OriginalQuote: a.Quote, Anchor: a, CreatedAt: when,
			Messages: []review.Message{{ID: id + "-opener", Author: "Sam", Body: id + " question", CreatedAt: when}},
		})
	}
	return f
}

func discussionBytes(t *testing.T, f review.File) []byte {
	t.Helper()
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func discussionBase(t *testing.T, f review.File) ([]byte, string) {
	t.Helper()
	base, lineage, err := review.ProjectForSync(discussionBytes(t, f))
	if err != nil {
		t.Fatal(err)
	}
	return base, lineage
}

func discussionFile(t *testing.T, data []byte) review.File {
	t.Helper()
	f, err := review.DecodeShared(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestDiscussionPlanIndependentRepliesAndAssignments(t *testing.T) {
	source := []byte(discussionMarkdown)
	base, lineage := discussionBase(t, discussionFixture(t))
	work, hub := discussionFile(t, base), discussionFile(t, base)
	work.Threads[0].Assignee, hub.Threads[0].Assignee = "", "bo"
	work.Threads[1].Assignee, hub.Threads[1].Assignee = "ada", "bo"
	hub.Threads[0].SetResolved(true)
	// Even the author and timestamp match. Only the identities differ.
	reply := review.Message{Author: "Ada", Body: "Agreed", CreatedAt: time.Unix(3, 0).UTC()}
	reply.ID = "local"
	work.Threads[0].Messages = append(work.Threads[0].Messages, reply)
	reply.ID = "remote"
	hub.Threads[0].Messages = append(hub.Threads[0].Messages, reply)
	p, err := planDiscussion(base, discussionBytes(t, work), discussionBytes(t, hub), source, source, source, lineage, "plan.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []Conflict{
		{Kind: "assignment", ThreadID: "first", Quote: "worker", Work: "", Hub: "bo"},
		{Kind: "assignment", ThreadID: "second", Quote: "worker", Work: "ada", Hub: "bo"},
	}
	if !reflect.DeepEqual(p.conflicts, want) {
		t.Fatalf("assignment choices: %+v", p.conflicts)
	}
	wantChanges := []Change{
		{Kind: "status", Direction: "hub-to-work", ThreadID: "first", Quote: "worker", Value: "resolved"},
		{Kind: "reply", Direction: "work-to-hub", ThreadID: "first", Quote: "worker", ID: "local", Author: "Ada", Value: "Agreed"},
		{Kind: "reply", Direction: "hub-to-work", ThreadID: "first", Quote: "worker", ID: "remote", Author: "Ada", Value: "Agreed"},
	}
	if !reflect.DeepEqual(p.changes, wantChanges) {
		t.Fatalf("compatible changes: %+v", p.changes)
	}
	for _, tc := range []struct{ first, second, wantFirst, wantSecond string }{
		{"work", "hub", "", "bo"}, {"hub", "work", "bo", "ada"}, {"hub", "hub", "bo", "bo"},
	} {
		w, h, err := p.resolve([]string{tc.first, tc.second}, source)
		if err != nil {
			t.Fatal(err)
		}
		for _, data := range [][]byte{w, h} {
			f := discussionFile(t, data)
			first := f.Threads[0]
			if first.Assignee != tc.wantFirst || f.Threads[1].Assignee != tc.wantSecond || first.Status != "resolved" || len(first.Messages) != 3 || first.Messages[1] != work.Threads[0].Messages[1] || first.Messages[2] != hub.Threads[0].Messages[1] {
				t.Fatalf("%s/%s changed unrelated work: %+v", tc.first, tc.second, f.Threads)
			}
		}
		base, lineage := discussionBase(t, discussionFile(t, h))
		again, err := planDiscussion(base, w, h, source, source, source, lineage, "plan.md")
		if err != nil || !again.unchanged || len(again.changes)+len(again.conflicts) != 0 {
			t.Fatalf("reconnect reported activity: %+v %+v %v", again.changes, again.conflicts, err)
		}
	}
}

func TestDiscussionPlanSharedAdvance(t *testing.T) {
	source := []byte(discussionMarkdown)
	f := discussionFixture(t)
	base, lineage := discussionBase(t, f)
	f.Threads[0].Assignee = ""
	updated := discussionBytes(t, f)
	p, err := planDiscussion(base, updated, updated, source, source, source, lineage, "plan.md")
	if err != nil || p.unchanged || len(p.conflicts) != 0 || len(p.changes) != 1 || p.changes[0].Direction != "both" || p.changes[0].Kind != "assignment" || p.changes[0].Value != "" {
		t.Fatalf("shared unassignment: %+v %+v, %v", p.changes, p.conflicts, err)
	}
	w, h, err := p.resolve(nil, source)
	if err != nil || !bytes.Equal(w, updated) || !bytes.Equal(h, updated) {
		t.Fatalf("identical progress would rewrite an endpoint: %v", err)
	}
}

// Hub address evidence reaches the preview as a report, not an ordinary reply.
func TestDiscussionPlanHubAddress(t *testing.T) {
	source := []byte(discussionMarkdown)
	base, lineage := discussionBase(t, discussionFixture(t))
	hub := discussionFile(t, base)
	revision := document.Snapshot{Markdown: source}.Revision()
	if _, err := hub.Address(&hub.Threads[0], "bot", true, "Fixed the worker", "first-opener", revision, review.AddressLink{}, source); err != nil {
		t.Fatal(err)
	}
	p, err := planDiscussion(base, base, discussionBytes(t, hub), source, source, source, lineage, "plan.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.conflicts) != 0 || len(p.changes) != 1 {
		t.Fatalf("hub address preview: %+v %+v", p.changes, p.conflicts)
	}
	c := p.changes[0]
	if c.Kind != "address" || c.Direction != "hub-to-work" || c.ThreadID != "first" || c.ID != hub.Threads[0].Messages[1].ID || c.Author != "bot" || !c.Agent || c.Value != "Fixed the worker" {
		t.Fatalf("hub address described as %+v", c)
	}
	w, h, err := p.resolve(nil, source)
	if err != nil || discussionFile(t, w).Version != 7 || discussionFile(t, h).Threads[0].Messages[1].Address == nil {
		t.Fatalf("reconnect dropped or downgraded hub evidence: %v", err)
	}
}

func TestDiscussionPlanVisibleChangesOnly(t *testing.T) {
	source := []byte(discussionMarkdown)
	hub := discussionFixture(t)
	manage := func(op string, thread, control int, body string) {
		t.Helper()
		c := hub.Controls(&hub.Threads[thread], review.Access{})[control]
		if _, err := hub.Manage(op, c.ID, c.Guard, "", body, review.Access{}); err != nil {
			t.Fatal(err)
		}
	}
	manage("edit", 0, 1, "old visible text")
	if err := hub.Threads[0].Reply("Bo", "withdraw this reply"); err != nil {
		t.Fatal(err)
	}
	base, lineage := discussionBase(t, hub)
	work := discussionFile(t, base)
	if err := work.Threads[0].Reply("Ada", "Independent reply"); err != nil {
		t.Fatal(err)
	}
	manage("edit", 0, 1, "Updated question")
	manage("delete", 0, 2, "")
	manage("delete-thread", 1, 0, "")
	hubData := discussionBytes(t, hub)
	p, err := planDiscussion(base, discussionBytes(t, work), hubData, source, source, source, lineage, "plan.md")
	if err != nil {
		t.Fatal(err)
	}
	visible, err := json.Marshal(p.changes)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.conflicts) != 0 || !bytes.Contains(visible, []byte("Updated question")) || !bytes.Contains(visible, []byte("Independent reply")) || !bytes.Contains(visible, []byte(`"kind":"withdraw"`)) {
		t.Fatalf("missing visible activities: %s", visible)
	}
	w, h, err := p.resolve(nil, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"first question", "old visible text", "withdraw this reply", "second question"} {
		if bytes.Contains(visible, []byte(removed)) || bytes.Contains(w, []byte(removed)) || !bytes.Contains(h, []byte(removed)) {
			t.Fatalf("lost hub recovery or disclosed %q", removed)
		}
	}
	if err := work.Threads[1].Reply("Ada", "unsafe reply"); err != nil {
		t.Fatal(err)
	}
	blocked, err := planDiscussion(base, discussionBytes(t, work), hubData, source, source, source, lineage, "plan.md")
	if !errors.Is(err, ErrUnsupported) || len(blocked.changes)+len(blocked.conflicts) != 0 || strings.Contains(err.Error(), "unsafe reply") || strings.Contains(err.Error(), "second question") {
		t.Fatalf("unsafe preview after deletion: %+v %v", blocked.changes, err)
	}
}

func TestDiscussionPlanChecksOriginalTextEvidence(t *testing.T) {
	original, after := []byte(discussionMarkdown), []byte("A different draft.\n")
	f := discussionFixture(t)
	base, lineage := discussionBase(t, f)
	// A new highlight can refer to the common source after a later save,
	// but the quote and the saved relocation window must match it.
	th := f.Threads[0]
	th.ID, th.Messages, th.Assignee = "new", []review.Message{}, ""
	th.Anchor.Context = strings.Repeat("0", 64)
	f.Threads = append(f.Threads, th)
	p, err := planDiscussion(base, discussionBytes(t, f), base, original, after, after, lineage, "plan.md")
	if !errors.Is(err, ErrUnsupported) || len(p.changes) != 0 {
		t.Fatalf("previewed inconsistent relocation context: %+v %v", p.changes, err)
	}
}

func TestDiscussionPlanChecksAddressRanges(t *testing.T) {
	base, lineage := discussionBase(t, discussionFixture(t))
	hub := discussionFile(t, base)
	doc := document.Snapshot{Markdown: []byte("café")}
	other := []byte("x")
	start, end := 0, len(doc.Markdown)
	th := &hub.Threads[0]
	report, err := hub.Address(th, "Bo", false, "Revised", th.Messages[0].ID, doc.Revision(), review.AddressLink{Start: &start, End: &end}, doc.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	*report.Address.End-- // splits é only on the reported revision
	data := discussionBytes(t, hub)
	if _, err := planDiscussion(base, base, data, other, doc.Markdown, other, lineage, "plan.md"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("previewed an invalid hub range on the working Markdown: %v", err)
	}
	p, err := planDiscussion(base, base, data, other, other, other, lineage, "plan.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.resolve(nil, doc.Markdown); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("accepted an invalid hub range on the reconciled Markdown: %v", err)
	}
}

func TestDiscussionPlanChecksOriginalArtifactEvidence(t *testing.T) {
	original := []byte("![Sketch](private.png)\n")
	other := []byte("new wording\n")
	doc := document.Snapshot{Path: "plan.md", Markdown: original}
	idx := artifact.Build(doc.Path, original, nil)
	target := idx.Entries()[0].Target
	a, err := idx.Select(target, doc.Revision())
	if err != nil {
		t.Fatal(err)
	}
	f := review.File{Version: 1, DocumentID: "review", Threads: []review.Thread{}}
	base, lineage := discussionBase(t, f)
	th, err := f.AddTarget(a, target, "Bo", "The label")
	if err != nil {
		t.Fatal(err)
	}
	p, err := planDiscussion(base, discussionBytes(t, f), base, original, other, other, lineage, doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	_, h, err := p.resolve(nil, other)
	if err != nil {
		t.Fatal(err)
	}
	got := discussionFile(t, h).Threads[0]
	if got.Target != target || got.Anchor != a || got.ID != th.ID {
		t.Fatalf("displaced artifact retargeted: %+v", got)
	}
	th.Anchor.Start++ // Structurally valid, but false on the original revision.
	bad := discussionBytes(t, f)
	if _, err := planDiscussion(base, bad, base, original, other, other, lineage, doc.Path); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("did not check artifact against the common Markdown: %v", err)
	}
	p, err = planDiscussion(base, bad, base, other, other, other, lineage, doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.resolve(nil, original); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("did not check artifact against the reconciled Markdown: %v", err)
	}
}
