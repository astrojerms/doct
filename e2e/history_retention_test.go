package e2e

import (
	"archive/zip"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (d draft) previewPurge(t *testing.T, id, scope string, private ...string) string {
	t.Helper()
	before := d.contents(t, path+".doct.json")
	out := d.ok(t, "purge", path, id, "--json")
	preview := decode[struct {
		ID, Guard, Scope, Warning string
		Purged                    bool
	}](t, out)
	if preview.ID != id || preview.Scope != scope || preview.Guard == "" || preview.Purged {
		t.Fatalf("wrong purge preview: %+v", preview)
	}
	text := d.ok(t, "purge", path, id)
	contains(t, text, id, preview.Guard)
	for _, warning := range []string{text, preview.Warning} {
		contains(t, strings.ToLower(warning), "undo", "git", "branches", "backup", "archive", "export", "recipient")
	}
	exclude(t, out, private...)
	exclude(t, text, private...)
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("preview changed the review")
	}
	return preview.Guard
}

func TestHistoryPurgeScopes(t *testing.T) {
	d := newDraft(t, "Keep this. ForgottenQuote.\r\n")
	first := d.json(t, "comment", path, "--quote", "Keep", "--body", "PreviousOne", "--json")
	id, mid := first.Thread.ID, first.Thread.Messages[0].ID
	for _, text := range []string{"PreviousTwo", "LiveCorrection"} {
		d.ok(t, "edit", path, mid, "--guard", d.detail(t, path, id).control(t, mid).Guard, "--body", text)
	}
	th := d.json(t, "reply", path, id, "--body", "ReplyEarlier", "--json").Thread
	reply := th.Messages[1].ID
	th = d.json(t, "edit", path, reply, "--guard", th.control(t, reply).Guard, "--body", "ReplyDeleted", "--json").Thread
	d.ok(t, "delete", path, reply, "--guard", th.control(t, reply).Guard)
	d.ok(t, "reply", path, id, "--body", "ChildSurvives")
	visible := d.detail(t, path, id)
	edit, deletion := visible.control(t, mid), visible.control(t, reply)
	if !edit.Purge || !deletion.Purge || edit.Undo == "" || deletion.Undo == "" {
		t.Fatal("missing local history controls")
	}
	d.rejectUpdate(t, "purge", path, id)
	d.rejectUpdate(t, "purge", path, mid, "--confirm", edit.Guard)

	other := d.json(t, "comment", path, "--quote", "ForgottenQuote", "--body", "ThreadEarlier", "--author", "ForgottenAuthor", "--json").Thread
	childID := other.Messages[0].ID
	d.ok(t, "edit", path, childID, "--guard", other.control(t, childID).Guard, "--body", "ThreadDeleted")
	proposalID := decode[proposal](t, d.ok(t, "suggest", path, other.ID, "--with", "ForgottenProposal", "--json")).Suggestion.ID
	d.ok(t, "reject", path, proposalID)
	d.ok(t, "delete-thread", path, other.ID, "--guard", d.detail(t, path, other.ID).control(t, other.ID).Guard)
	trash := d.json(t, "trash", path, "--json").recovery(t, other.ID)
	private := []string{"PreviousOne", "PreviousTwo", "ReplyEarlier", "ReplyDeleted", "ThreadEarlier", "ThreadDeleted", "ForgottenQuote", "ForgottenProposal", "ForgottenAuthor"}
	contains(t, d.contents(t, path+".doct.json"), private...)
	d.rejectUpdate(t, "purge", path, childID)
	guard := d.previewPurge(t, mid, "message", private...)
	d.rejectUpdate(t, "purge", path, reply, "--confirm", guard)
	d.rejectUpdate(t, "purge", path, other.ID, "--confirm", guard)
	d.rejectUpdate(t, "purge", path, mid, "--confirm", guard, "--revision", "stale")
	out := d.ok(t, "purge", path, mid, "--confirm", guard, "--json")
	exclude(t, out, private...)
	if !decode[struct{ Purged bool }](t, out).Purged {
		t.Fatal("confirmation did not report purge")
	}
	stored := d.contents(t, path+".doct.json")
	exclude(t, stored, "PreviousOne", "PreviousTwo")
	contains(t, stored, private[2:]...)
	current := d.detail(t, path, id)
	if !slices.Equal(current.Messages, visible.Messages) || current.control(t, mid).Undo != "" || current.control(t, mid).Purge || current.control(t, reply) != deletion {
		t.Fatalf("message purge changed visible content or unrelated recovery: %+v", current)
	}
	d.rejectUpdate(t, "purge", path, mid, "--confirm", guard)
	d.rejectUpdate(t, "undo", path, mid, "--guard", current.control(t, mid).Guard, "--undo", edit.Undo)

	// A preview becomes stale even if the same text is withdrawn again.
	stale := d.previewPurge(t, reply, "message", private...)
	back := d.undo(t, path, deletion)
	if back.Messages[1].Body != "ReplyDeleted" {
		t.Fatal("purging the opener lost the reply recovery")
	}
	d.ok(t, "delete", path, reply, "--guard", back.control(t, reply).Guard)
	d.rejectUpdate(t, "purge", path, reply, "--confirm", stale)
	guard = d.previewPurge(t, reply, "message", private...)
	d.ok(t, "purge", path, reply, "--confirm", guard)
	stored = d.contents(t, path+".doct.json")
	exclude(t, stored, private[:4]...)
	contains(t, stored, private[4:]...)
	d.ok(t, "delete-thread", path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	back = d.undo(t, path, d.json(t, "trash", path, "--json").recovery(t, id))
	if !slices.Equal(back.Messages, visible.Messages) || back.control(t, reply).Undo != "" || back.control(t, reply).Purge {
		t.Fatalf("parent restore revived a purged reply: %+v", back)
	}

	base := d.serve(t)
	a := discussionAPI{base: base, client: &http.Client{Timeout: 10 * time.Second}}
	if got := a.snapshot(t, "").recovery(t, other.ID); got.Purge || got.Undo != trash.Undo {
		t.Fatal("wrong loopback recovery controls")
	}
	guard = d.previewPurge(t, other.ID, "thread", private...)
	d.rejectUpdate(t, "purge", base, other.ID, "--confirm", guard)
	d.ok(t, "purge", path, other.ID, "--confirm", guard)
	stored = d.contents(t, path+".doct.json")
	exclude(t, stored, private...)
	contains(t, stored, first.DocumentID, mid, reply, "LiveCorrection", "ChildSurvives", other.ID, childID, proposalID, "rejected")
	d.rejectUpdate(t, "undo", base, other.ID, "--guard", trash.Guard, "--undo", trash.Undo)
	d.rejectUpdate(t, "purge", path, other.ID, "--confirm", guard)
	d.rejectUpdate(t, "accept", path, proposalID)
	editor := d.mcp(t, "lee", "editor")
	editor.denied(t, "undo", params{"id": other.ID, "guard": trash.Guard, "undo": trash.Undo})
	for _, out := range []string{a.request(t, "", nil, 200), d.ok(t, "trash", path, "--json"), editor.call(t, "trash", params{}), editor.call(t, "changes", params{}), d.ok(t, "changes", path, "--json")} {
		// The source itself still contains ForgottenQuote.
		exclude(t, out, "PreviousOne", "PreviousTwo", "ReplyEarlier", "ReplyDeleted", "ThreadEarlier", "ThreadDeleted", "ForgottenProposal", "ForgottenAuthor", trash.Undo)
		if len(decode[response](t, out).Trash) != 0 {
			t.Fatal("purged thread is still recoverable")
		}
	}
	d.check(t, true)
}

func TestHistoryInterruptedAcceptance(t *testing.T) {
	d := newDraft(t, "Keep one.")
	th := d.json(t, "comment", path, "--quote", "one", "--body", "Original", "--json").Thread
	mid := th.Messages[0].ID
	d.ok(t, "edit", path, mid, "--guard", th.control(t, mid).Guard, "--body", "Changed")
	d.ok(t, "suggest", path, th.ID, "--with", "two")
	c := d.detail(t, path, th.ID).control(t, mid)
	guard := d.previewPurge(t, mid, "message", "Original")
	before := d.contents(t, path+".doct.json")
	// A truncated acceptance journal must not be overwritten or discarded by
	// unrelated discussion commands, even with otherwise valid confirmations.
	const partial = `{"suggestion_id":`
	d.writeFixture(t, path+".doct.txn", partial)
	d.reject(t, "purge", path, mid, "--confirm", guard)
	d.reject(t, "undo", path, mid, "--guard", c.Guard, "--undo", c.Undo)
	d.reject(t, "delete", path, mid, "--guard", c.Guard)
	if d.contents(t, path+".doct.txn") != partial || d.contents(t, path+".doct.json") != before || d.contents(t, path) != d.source {
		t.Fatal("discussion mutation damaged interrupted acceptance")
	}
}

func TestHistorySharingCopy(t *testing.T) {
	requireUnpack(t)
	privatePreferences(t)
	d := newDraft(t, "# Design\n\nKeep this. Drop that.\n")
	d.ok(t, "author", "--set", "PreferenceOnly")
	initial := d.json(t, "comment", path, "--quote", "Keep", "--body", "BeforeCorrection", "--json")
	id, mid := initial.Thread.ID, initial.Thread.Messages[0].ID
	d.ok(t, "edit", path, mid, "--guard", initial.Thread.control(t, mid).Guard, "--body", "PublicCorrection<img src=x onerror=alert(1)>")
	for _, body := range []string{"WithdrawnPrivate", "PurgedPrivate"} {
		th := d.json(t, "reply", path, id, "--body", body, "--json").Thread
		last := th.Messages[len(th.Messages)-1].ID
		d.ok(t, "delete", path, last, "--guard", th.control(t, last).Guard)
		if body == "PurgedPrivate" {
			d.ok(t, "purge", path, last, "--confirm", d.previewPurge(t, last, "message", body))
		}
	}
	d.ok(t, "unhighlight", path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	other := d.json(t, "comment", path, "--quote", "Drop", "--body", "HiddenPrivate", "--json").Thread
	d.ok(t, "delete-thread", path, other.ID, "--guard", other.control(t, other.ID).Guard)
	trash := d.json(t, "trash", path, "--json").recovery(t, other.ID)
	before := d.contents(t, path+".doct.json")
	contains(t, before, "BeforeCorrection", "WithdrawnPrivate", "HiddenPrivate")
	exclude(t, before, "PurgedPrivate", "PreferenceOnly")
	sender := d.detail(t, path, id)
	private := []string{"BeforeCorrection", "WithdrawnPrivate", "PurgedPrivate", "HiddenPrivate", "PreferenceOnly"}
	work := draft{dir: t.TempDir()}
	source := filepath.Join(d.dir, path)
	work.ok(t, "export", source, "--html", "-o", "copy.html", "--with-discussions")
	page := work.contents(t, "copy.html")
	exclude(t, page, private...)
	exclude(t, page, "<img src=x", trash.Undo, sender.control(t, mid).Guard, sender.control(t, mid).Undo)
	contains(t, page, "PublicCorrection")
	contains(t, strings.ToLower(page), "edited", "message deleted", "highlight removed")
	work.ok(t, "pack", source, "--with-discussions", "-o", "copy.doct")
	z, err := zip.OpenReader(filepath.Join(work.dir, "copy.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, entry := range z.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		exclude(t, string(data), private...)
	}
	work.ok(t, "unpack", "copy.doct", "-o", "recipient")
	copy := draft{dir: filepath.Join(work.dir, "recipient")}
	exclude(t, copy.contents(t, path+".doct.json"), private...)
	got := copy.json(t, "thread", path, id, "--json")
	if got.DocumentID != initial.DocumentID || !got.Thread.Unhighlighted || !slices.Equal(got.Thread.Messages, sender.Messages) || len(copy.json(t, "trash", path, "--json").Trash) != 0 {
		t.Fatalf("wrong sharing projection: %+v", got)
	}
	for _, c := range got.Thread.Controls {
		if c.Undo != "" || c.Purge {
			t.Fatalf("recipient inherited recovery: %+v", c)
		}
		if undo := sender.control(t, c.ID).Undo; undo != "" {
			copy.reject(t, "undo", path, c.ID, "--guard", c.Guard, "--undo", undo)
		}
	}
	copy.reject(t, "undo", path, other.ID, "--guard", trash.Guard, "--undo", trash.Undo)
	copy.ok(t, "reply", path, id, "--body", "Received")
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("sharing stripped the sender's recovery")
	}
	if back := d.undo(t, path, trash); back.Messages[0].Body != "HiddenPrivate" {
		t.Fatal("sender lost local undo")
	}
	d.check(t, true)
}
