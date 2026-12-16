//go:build linux || darwin

package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Consume selectors and guards from the public CLI, never from the store.
type revisionImage struct{ Path, SHA256 string }

type revisionEntry struct {
	ID, Kind, Revision string
	CreatedAt          time.Time `json:"created_at"`
	RestoredFrom       string    `json:"restored_from"`
	Images             []revisionImage
}

type revisionList struct {
	Path, Revision, Directory string
	DocumentID                string `json:"document_id"`
	Entries                   []revisionEntry
}

type restoreResult struct {
	State, Guard, Revision string
	Selected, Entry        revisionEntry
	Comparison             revisionComparison
}

func (d draft) revisions(t *testing.T) revisionList {
	t.Helper()
	got := decode[revisionList](t, d.ok(t, "history", path, "--json"))
	if got.Path != path || got.DocumentID == "" || got.Revision == "" || !filepath.IsAbs(got.Directory) {
		t.Fatalf("missing history context: %+v", got)
	}
	return got
}

func (d draft) checkpoint(t *testing.T, flags ...string) revisionEntry {
	t.Helper()
	out := d.ok(t, append([]string{"checkpoint", path, "--json"}, flags...)...)
	got := decode[struct {
		Revision string
		Entry    revisionEntry
	}](t, out)
	e := got.Entry
	if e.Kind != "checkpoint" || e.ID == "" || e.ID == e.Revision || e.Revision != got.Revision || e.CreatedAt.IsZero() || e.CreatedAt.Location() != time.UTC {
		t.Fatalf("invalid checkpoint: %s", out)
	}
	return e
}

func (d draft) previewRestore(t *testing.T, id string, flags ...string) restoreResult {
	t.Helper()
	out := d.ok(t, append([]string{"restore", path, id, "--json"}, flags...)...)
	p := decode[restoreResult](t, out)
	b, a := p.Comparison.Before, p.Comparison.After
	if p.State != "preview" || p.Guard == "" || p.Selected.ID != id || b.Selector != "current" || b.Revision != p.Revision || a.Selector != id || a.Revision != p.Selected.Revision {
		t.Fatalf("wrong restore preview: %s", out)
	}
	return p
}

func (d draft) confirmRestore(t *testing.T, p restoreResult, flags ...string) revisionEntry {
	t.Helper()
	review := d.contents(t, path+".doct.json")
	out := d.ok(t, append([]string{"restore", path, p.Selected.ID, "--confirm", p.Guard, "--json"}, flags...)...)
	r := decode[restoreResult](t, out)
	if r.State != "restored" || r.Entry.Kind != "restore" || r.Entry.RestoredFrom != p.Selected.ID || r.Entry.ID == "" || r.Entry.ID == p.Selected.ID || r.Revision != p.Selected.Revision || r.Entry.Revision != r.Revision {
		t.Fatalf("wrong restore receipt: %s", out)
	}
	if d.contents(t, path+".doct.json") != review {
		t.Fatal("restoration rewrote the current review")
	}
	return r.Entry
}

func (d draft) checkVersion(t *testing.T, selector, revision, source string) {
	t.Helper()
	out := d.ok(t, "show", path, selector, "--json")
	got := decode[struct {
		Version struct{ Selector, Revision, Markdown string }
	}](t, out).Version
	if got.Selector != selector || got.Revision != revision || got.Markdown != source {
		t.Fatalf("expected %s at %s to contain %q, got %s", selector, revision, source, out)
	}
}

func TestRevisionFlowDiscussion(t *testing.T) {
	const original = "Café 界\r\n\r\nUse one queue.  \r\n\tEnd"
	d, p := hostReview(t, original)
	question := hostDelivery(t, p, 1, "queue-question-01", "Review count", false,
		presentationComment{strings.Index(original, "one"), "one", "Why only one?"})
	finish := hostDelivery(t, p, 2, "queue-finished-02", "", true)
	p.stop(t)
	id := question.Comments[0].ThreadID
	bot := hostMCP(t, d, p, "commenter")
	base := d.serve(t)
	removed := d.json(t, "comment", path, "--quote", "End", "--body", "ErasedOpening", "--json").Thread
	withdrawn := d.json(t, "reply", path, removed.ID, "--body", "ErasedReply", "--json").Thread
	first := d.checkpoint(t)
	private := []string{removed.ID, "ErasedOpening", "ErasedReply"}
	mid := withdrawn.Messages[1].ID
	d.ok(t, "delete", path, mid, "--guard", withdrawn.control(t, mid).Guard)
	d.ok(t, "delete-thread", path, removed.ID, "--guard", d.detail(t, path, removed.ID).control(t, removed.ID).Guard)
	exclude(t, d.ok(t, "compare", path, first.ID, "current", "--json"), private...)
	d.ok(t, "purge", path, removed.ID, "--confirm", d.previewPurge(t, removed.ID, "thread", private[1:]...))

	decide := func(replacement, action string) suggestion {
		t.Helper()
		s := decode[proposal](t, bot.call(t, "suggest", params{"id": id, "replacement": replacement, "revision": p.Revision})).Suggestion
		return decode[proposal](t, d.ok(t, action, path, s.ID, "--json")).Suggestion
	}
	bad, good := decide("zero", "reject"), decide("two", "accept")
	outgoing := strings.Replace(original, "one", "two", 1)
	if d.contents(t, path) != outgoing || bad.Status != "rejected" || good.Status != "accepted" {
		t.Fatal("proposal decisions did not establish the newer source")
	}
	preview := d.previewRestore(t, first.ID)
	d.ok(t, "reply", base, id, "--author", "Ada", "--body", "Keep the decision")
	bot.call(t, "reply", params{"id": id, "body": "Recorded", "revision": preview.Revision})
	d.ok(t, "resolve", path, id)
	d.ok(t, "unhighlight", path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	if h := d.revisions(t); h.DocumentID != p.DocumentID || !reflect.DeepEqual(h.Entries, []revisionEntry{first}) {
		t.Fatalf("discussion, acceptance or preview changed history: %+v", h)
	}
	last := d.confirmRestore(t, preview)
	if d.contents(t, path) != original || d.ok(t, "read", base) != original {
		t.Fatal("restored Markdown differs on disk or in live review")
	}
	h := d.revisions(t)
	if h.Revision != first.Revision || len(h.Entries) != 3 || !reflect.DeepEqual(h.Entries[0], first) || h.Entries[1].Kind != "before" || !reflect.DeepEqual(h.Entries[2], last) {
		t.Fatalf("missing or reordered versions: %+v", h)
	}
	d.checkVersion(t, first.ID, p.Revision, original)
	d.checkVersion(t, h.Entries[1].ID, preview.Revision, outgoing)
	d.checkVersion(t, last.ID, p.Revision, original)
	resumed := startPresentation(t, d, "", "resume", p.ReviewID)
	v := resumed.snapshot(t)
	if !v.Presentation.Finished || v.Presentation.Cursor != 2 || v.DocumentID != p.DocumentID || v.Markdown != original || len(v.Threads) != 1 {
		t.Fatalf("lost presentation or resurrected thread: %+v", v)
	}
	hostPoll(t, d, resumed, bot, 0, true, question, finish)
	th := d.detail(t, resumed.URL, id)
	th.attached(t, strings.Index(original, "one"), "one")
	if th.Status != "resolved" || !th.Unhighlighted || !slices.Equal(th.Suggestions, []suggestion{bad, good}) ||
		len(th.Messages) != 3 || th.Messages[1].Author != "Ada" || th.Messages[1].Body != "Keep the decision" ||
		th.Messages[2].Author != "bot" || th.Messages[2].Body != "Recorded" {
		t.Fatalf("lost replies, suppression or decisions: %+v", th)
	}
	d.reject(t, "accept", path, good.ID)
	d.reject(t, "accept", path, bad.ID)
	report := d.ok(t, "compare", path, first.ID, h.Entries[1].ID, "--json")
	placement := decode[revisionComparison](t, report).placement(t, id)
	if placement.Status != "resolved" || !placement.Unhighlighted {
		t.Fatalf("comparison revived an old mark: %s", report)
	}
	d.ok(t, "compare", path, first.ID, h.Entries[1].ID, "--html", "-o", "review.html")
	// Purge retains an ID tombstone in the review, not the payload.
	exclude(t, d.contents(t, path+".doct.json"), private[1:]...)
	for _, out := range []string{report, d.contents(t, "review.html"), d.ok(t, "trash", path, "--json")} {
		exclude(t, out, private...)
	}
	// The original checkpoint was made while both messages were visible.
	if err := filepath.WalkDir(h.Directory, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(name)
		exclude(t, string(data), private...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRevisionFlowStaleIntent(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "Older design\t \x1b[2J\r\n")
	d.ok(t, "init", path)
	original := d.source
	first, twin := d.checkpoint(t), d.checkpoint(t)
	d.checkVersion(t, first.ID, first.Revision, original)
	exclude(t, d.ok(t, "show", path, first.ID), "\x1b")
	d.edit(t, "Design two")
	p := d.previewRestore(t, first.ID)
	review := d.contents(t, path+".doct.json")
	refuse := func(id string) string {
		t.Helper()
		msg := d.reject(t, "restore", path, id, "--confirm", p.Guard, "--json")
		d.check(t, true)
		if d.contents(t, path+".doct.json") != review || !reflect.DeepEqual(d.revisions(t).Entries, []revisionEntry{first, twin}) {
			t.Fatal("stale intent changed review or history")
		}
		return msg
	}
	refuse(twin.ID)
	// An external editor can save by rename, preserving content and mtime.
	file := filepath.Join(d.dir, path)
	d.writeFixture(t, "replacement", d.source)
	if err := os.Chtimes(filepath.Join(d.dir, "replacement"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(d.dir, "replacement"), file); err != nil {
		t.Fatal(err)
	}
	refuse(first.ID)
	p = d.previewRestore(t, first.ID)
	other := newDraft(t, d.source)
	other.ok(t, "init", path)
	d.writeFixture(t, path+".doct.json", other.contents(t, path+".doct.json"))
	exclude(t, d.reject(t, "restore", path, first.ID, "--confirm", p.Guard), "Older design")
	d.check(t, true)
	if d.contents(t, path+".doct.json") != other.contents(t, path+".doct.json") || len(d.revisions(t).Entries) != 0 {
		t.Fatal("pending restore crossed review identities")
	}
	d.writeFixture(t, path+".doct.json", review)
	p = d.previewRestore(t, first.ID)
	d.edit(t, "Design six") // Same size and modification time as the previewed version.
	contains(t, refuse(first.ID), "compare", "current", first.ID, "restore")
	changes := d.ok(t, "compare", path, "current", first.ID)
	contains(t, changes, "Design six", "Older design")
	exclude(t, changes, "\x1b")
	refuse(first.ID)
	fresh := d.previewRestore(t, first.ID)
	d.checkVersion(t, "current", fresh.Revision, d.source)
	d.confirmRestore(t, fresh)
	h := d.revisions(t)
	if len(h.Entries) != 4 || h.Entries[2].Kind != "before" || d.contents(t, path) != original {
		t.Fatalf("retry lost external work or retained an unseen version: %+v", h)
	}
	d.checkVersion(t, h.Entries[2].ID, fresh.Revision, d.source)
}
