package e2e

import (
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func exclude(t *testing.T, text string, private ...string) {
	t.Helper()
	for _, marker := range private {
		if strings.Contains(text, marker) {
			t.Fatalf("disclosed %q", marker)
		}
	}
}

func (d draft) detail(t *testing.T, target, id string) agentThread {
	t.Helper()
	r := decode[struct {
		Path   string
		Thread agentThread
	}](t, d.ok(t, "thread", target, id, "--json"))
	if r.Path != target || r.Thread.ID != id {
		t.Fatalf("wrong detail for %s %s: %+v", target, id, r)
	}
	return r.Thread
}

func (th thread) control(t *testing.T, id string) control {
	t.Helper()
	if len(th.Controls) != 1+len(th.Messages) {
		t.Fatalf("missing controls for %s: %+v", th.ID, th.Controls)
	}
	for i, c := range th.Controls {
		want := th.ID
		if i > 0 {
			want = th.Messages[i-1].ID
		}
		if c.ID != want || c.Guard == "" {
			t.Fatalf("expected guarded control for %s, got %+v", want, c)
		}
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("missing control for %s", id)
	return control{}
}

func (r response) recovery(t *testing.T, id string) control {
	t.Helper()
	for _, c := range r.Trash {
		if c.ID == id && c.Guard != "" && c.Undo != "" {
			return c
		}
	}
	t.Fatalf("missing trash recovery for %s: %+v", id, r.Trash)
	return control{}
}

func (d draft) undo(t *testing.T, target string, c control) thread {
	t.Helper()
	out := d.ok(t, "undo", target, c.ID, "--guard", c.Guard, "--undo", c.Undo, "--json")
	return decode[response](t, out).Thread
}

func checkMessageLink(t *testing.T, link, base, document, threadID, messageID string) {
	t.Helper()
	if base != "" {
		base += "/"
	}
	query, ok := strings.CutPrefix(link, base+"#message?")
	values, err := url.ParseQuery(query)
	want := url.Values{"document": {document}, "thread": {threadID}, "id": {messageID}}
	if !ok || err != nil || values.Encode() != want.Encode() {
		t.Fatalf("expected link for message %s under thread %s at %q", messageID, threadID, base)
	}
}

func TestHistoryWithdrawAndRestore(t *testing.T) {
	d := newDraft(t, "Use one queue.\r\n")
	first := d.json(t, "comment", path, "--quote", "one", "--body", "FirstPrivate", "--json")
	id := first.Thread.ID
	base := d.serve(t)
	d.ok(t, "reply", base, id, "--author", "Sam", "--body", "SecondPrivate")
	d.ok(t, "reply", path, id, "--author", "Jo", "--body", "ThirdPrivate")
	d.ok(t, "assign", path, id, "--to", "lee")
	pending := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "two", "--json")).Suggestion
	legacy := d.contents(t, path+".doct.json")
	initial := d.detail(t, base, id)
	if decode[struct{ Version int }](t, legacy).Version != 1 || d.contents(t, path+".doct.json") != legacy {
		t.Fatal("inspection must preserve a version 1 sidecar verbatim")
	}
	opener := initial.Messages[0]
	d.rejectUpdate(t, "delete", path, opener.ID)
	d.rejectUpdate(t, "delete", base, opener.ID, "--guard", initial.control(t, id).Guard)
	want := slices.Clone(initial.Messages)
	var hidden []string
	for i, target := range []string{base, path, base} {
		m := &want[i]
		c := d.detail(t, target, id).control(t, m.ID)
		out := d.ok(t, "delete", target, m.ID, "--guard", c.Guard, "--revision", first.Revision, "--json")
		hidden = append(hidden, m.Body)
		m.Body, m.Deleted = "", true
		exclude(t, out, hidden...)
		r := decode[response](t, out)
		th := d.detail(t, path, id)
		th.attached(t, 4, "one")
		if r.Path != target || r.DocumentID != first.DocumentID || r.Revision != first.Revision || !slices.Equal(r.Thread.Messages, want) ||
			!slices.Equal(th.Messages, want) || th.Status != "open" || th.Unhighlighted || th.OriginalQuote != "one" || th.Assignee != "lee" ||
			!slices.Equal(th.Suggestions, []suggestion{pending}) {
			t.Fatalf("withdrawal changed unrelated state: %+v", th)
		}
	}
	stored := d.contents(t, path+".doct.json")
	if decode[struct{ Version int }](t, stored).Version != 2 {
		t.Fatal("withdrawal did not protect the review with version 2")
	}
	contains(t, stored, hidden...)
	withdrawn := d.detail(t, path, id).control(t, opener.ID)
	d.rejectUpdate(t, "edit", path, opener.ID, "--body", "rewrite", "--guard", withdrawn.Guard)
	d.ok(t, "reply", base, id, "--body", "Later")
	restored := d.undo(t, path, withdrawn)
	want[0] = opener
	if len(restored.Messages) != 4 || !slices.Equal(restored.Messages[:3], want) || restored.Messages[3].Body != "Later" {
		t.Fatalf("undo rolled back unrelated changes: %+v", restored.Messages)
	}
	d.rejectUpdate(t, "undo", base, opener.ID, "--guard", withdrawn.Guard, "--undo", withdrawn.Undo)
	d.rejectUpdate(t, "delete", path, opener.ID, "--guard", initial.control(t, opener.ID).Guard)
	d.ok(t, "delete", path, opener.ID, "--guard", restored.control(t, opener.ID).Guard)
	again := d.detail(t, base, id).control(t, opener.ID)
	d.rejectUpdate(t, "undo", path, opener.ID, "--guard", again.Guard, "--undo", withdrawn.Undo)
	d.undo(t, base, again)

	th := d.detail(t, path, id)
	contains(t, strings.ToLower(d.reject(t, "delete-thread", base, id, "--guard", th.control(t, id).Guard)), "pending")
	d.ok(t, "unhighlight", base, id, "--guard", th.control(t, id).Guard)
	if th = d.detail(t, path, id); !th.Unhighlighted || !slices.Equal(th.Suggestions, []suggestion{pending}) {
		t.Fatalf("unmark changed proposal: %+v", th)
	}
	d.ok(t, "reject", path, pending.ID)
	pending.Status = "rejected"
	d.ok(t, "resolve", path, id)
	before := d.detail(t, path, id)
	exclude(t, d.ok(t, "delete-thread", base, id, "--guard", before.control(t, id).Guard, "--json"), "FirstPrivate", "Later")
	trash := d.json(t, "trash", path, "--json").recovery(t, id)
	text := d.ok(t, "trash", base)
	contains(t, text, id, trash.Undo, trash.Guard)
	exclude(t, text, "FirstPrivate", "Later")
	d.undo(t, base, trash)
	after := d.detail(t, path, id)
	if after.Status != "resolved" || !after.Unhighlighted || after.Assignee != "lee" || !slices.Equal(after.Messages, before.Messages) ||
		!slices.Equal(after.Suggestions, []suggestion{pending}) {
		t.Fatalf("thread restore lost state or revived a withdrawal: %+v", after)
	}
	d.rejectUpdate(t, "accept", path, pending.ID)
	d.check(t, true)
}

func TestHistoryMarkPlacement(t *testing.T) {
	const line = "Use one queue.\n"
	d := newDraft(t, line)
	base := d.serve(t)
	mark := d.json(t, "highlight", path, "--quote", "one", "--json").Thread
	overlap := d.json(t, "highlight", path, "--quote", "one queue", "--json").Thread
	id := mark.ID
	d.ok(t, "unhighlight", base, id, "--guard", mark.control(t, id).Guard)
	d.edit(t, "Intro\n"+line)
	moved := d.detail(t, base, id)
	moved.attached(t, strings.Index(d.source, "one"), "one")
	if !moved.Unhighlighted || d.detail(t, path, overlap.ID).Unhighlighted {
		t.Fatal("moving the passage lost suppression or affected the other mark")
	}
	d.ok(t, "reply", base, id, "--body", "Still here")
	unmarked := d.detail(t, path, id)
	d.edit(t, line+line)
	restored := d.undo(t, base, unmarked.control(t, id))
	restored.unplaced(t, "ambiguous")
	if restored.Unhighlighted || restored.Messages[0].Body != "Still here" {
		t.Fatal("undo lost the reply or failed to restore mark intent")
	}
	d.ok(t, "unhighlight", path, id, "--guard", restored.control(t, id).Guard)
	old := d.detail(t, base, id).control(t, id)
	d.ok(t, "reattach", base, id, "--quote", "one", "--start", "4")
	current := d.detail(t, path, id)
	current.attached(t, 4, "one")
	if current.Unhighlighted || current.control(t, id).Undo != "" {
		t.Fatal("reattachment did not supersede deliberate removal")
	}
	d.rejectUpdate(t, "delete-thread", path, id, "--guard", old.Guard)
	d.rejectUpdate(t, "undo", base, id, "--guard", current.control(t, id).Guard, "--undo", old.Undo)
}

func TestHistoryMCP(t *testing.T) {
	d := newDraft(t, "Use one queue.")
	initial := d.json(t, "comment", path, "--quote", "one", "--body", "Question", "--author", "sam", "--json")
	id := initial.Thread.ID
	base := d.serve(t)
	reader, bot, editor := d.mcp(t, "sam", "reader"), d.mcp(t, "sam", "commenter"), d.mcp(t, "jo", "editor")
	for range 2 {
		bot.call(t, "reply", params{"id": id, "body": "Identical"})
	}
	th := decode[response](t, editor.call(t, "thread", params{"id": id})).Thread
	for _, m := range th.Messages[1:] {
		link := decode[response](t, reader.call(t, "link", params{"id": m.ID})).Link
		checkMessageLink(t, link, "", initial.DocumentID, id, m.ID)
		contains(t, d.ok(t, "link", path, m.ID), link)
		live := decode[response](t, d.ok(t, "link", base, m.ID, "--json")).Link
		checkMessageLink(t, live, base, initial.DocumentID, id, m.ID)
	}
	m := th.Messages[2]
	c := th.control(t, m.ID)
	if !c.Manage || c.Guard != d.detail(t, path, id).control(t, m.ID).Guard {
		t.Fatal("editor and local path disagree about the selected reply")
	}
	before := d.contents(t, path+".doct.json")
	for _, client := range []*mcpClient{reader, bot} {
		view := decode[response](t, client.call(t, "thread", params{"id": id})).Thread
		for _, ctl := range view.Controls {
			if ctl.Manage || ctl.Purge || ctl.Undo != "" {
				t.Fatalf("unverified handle got moderation controls: %+v", ctl)
			}
			client.denied(t, "delete", params{"id": ctl.ID, "guard": ctl.Guard})
		}
		client.denied(t, "edit", params{"id": c.ID, "guard": c.Guard, "body": "new"})
		client.denied(t, "delete_thread", params{"id": id, "guard": th.control(t, id).Guard})
		client.denied(t, "unhighlight", params{"id": id, "guard": th.control(t, id).Guard})
		client.denied(t, "trash", params{})
	}
	for _, field := range []string{"author", "role", "owner", "path"} {
		editor.denied(t, "edit", params{"id": c.ID, "guard": c.Guard, "body": "new", field: "sam"})
	}
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("denied tool call mutated the review")
	}
	d.rejectUpdate(t, "edit", path, c.ID, "--guard", c.Guard, "--body", " \t")
	const correction = "Correction\x1b[2J"
	edited := decode[response](t, editor.call(t, "edit", params{"id": c.ID, "guard": c.Guard, "body": correction})).Thread
	fixed := edited.Messages[2]
	if !slices.Equal(edited.Messages[:2], th.Messages[:2]) || fixed.ID != m.ID || fixed.Author != "sam" || fixed.CreatedAt != m.CreatedAt ||
		fixed.Body != correction || fixed.EditedBy != "jo" || fixed.EditedAt.IsZero() || fixed.EditedAt.Location() != time.UTC {
		t.Fatalf("wrong edited reply: %+v", edited.Messages)
	}
	edit := edited.control(t, m.ID)
	text := d.ok(t, "thread", base, id)
	contains(t, text, m.ID, edit.Guard, edit.Undo, "Correction", "edited", "jo", fixed.EditedAt.Format(time.RFC3339Nano))
	exclude(t, text, "\x1b")
	editor.denied(t, "delete", params{"id": c.ID, "guard": c.Guard})
	editor.denied(t, "undo", params{"id": c.ID, "guard": edit.Guard})
	deleted := decode[response](t, editor.call(t, "delete", params{"id": c.ID, "guard": edit.Guard})).Thread
	withdrawal := deleted.control(t, c.ID)
	if withdrawal.Purge || withdrawal.Undo == "" || !deleted.Messages[2].Deleted || deleted.Messages[2].Body != "" {
		t.Fatalf("invalid MCP withdrawal: %+v", deleted)
	}
	reader.denied(t, "link", params{"id": m.ID})
	d.reject(t, "link", base, m.ID)
	undo := params{"id": c.ID, "guard": withdrawal.Guard, "undo": withdrawal.Undo}
	bot.denied(t, "undo", undo)
	editor.denied(t, "purge", params{"id": c.ID, "guard": withdrawal.Guard})
	if got := decode[response](t, editor.call(t, "undo", undo)).Thread; !slices.Equal(got.Messages, edited.Messages) || got.control(t, m.ID).Undo != "" {
		t.Fatalf("undo did not restore only the edited reply: %+v", got)
	}
	editor.denied(t, "undo", undo)
	live := d.detail(t, base, id)
	editor.call(t, "unhighlight", params{"id": id, "guard": live.control(t, id).Guard})
	unmarked := d.detail(t, path, id)
	exclude(t, editor.call(t, "delete_thread", params{"id": id, "guard": unmarked.control(t, id).Guard}), "Correction", "Question")
	reader.denied(t, "thread", params{"id": id})
	bot.denied(t, "reply", params{"id": id, "body": "late"})
	out := editor.call(t, "trash", params{})
	exclude(t, out, "Correction", "Question", "Identical")
	trash := decode[response](t, out).recovery(t, id)
	if trash.Purge {
		t.Fatal("MCP editor received a purge control")
	}
	back := decode[response](t, editor.call(t, "undo", params{"id": id, "guard": trash.Guard, "undo": trash.Undo})).Thread
	if !back.Unhighlighted || !slices.Equal(back.Messages, edited.Messages) {
		t.Fatalf("MCP restoration changed discussion: %+v", back)
	}
	d.check(t, true)
}

func privatePreferences(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range configEnv {
		t.Setenv(key, dir)
	}
}

func TestHistoryAuthorPreference(t *testing.T) {
	privatePreferences(t)
	d := newDraft(t, "Define limits.")
	base := d.serve(t)
	// Unlike draft.run these invocations have no DOCT_AUTHOR override.
	post := func(target, want string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, "comment", target, "--quote", "limits", "--body", "Which?", "--json")
		cmd.Dir = d.dir
		out, err := cmd.CombinedOutput()
		if err != nil || decode[response](t, string(out)).Thread.Messages[0].Author != want {
			t.Fatalf("expected display author %q: %s (%v)", want, out, err)
		}
	}
	d.ok(t, "author", "--set", "Saved Name")
	if got := decode[struct{ Author string }](t, d.ok(t, "author", "--json")); got.Author != "Saved Name" {
		t.Fatalf("saved author: %+v", got)
	}
	post(path, "Saved Name")
	d.ok(t, "author", "--set", "Another")
	post(base, "Another")
	for _, target := range []string{path, base} {
		for _, want := range []string{"Alex", "Explicit"} {
			args := []string{"comment", target, "--quote", "limits", "--body", "What?", "--json"}
			if want == "Explicit" {
				args = append(args, "--author", want)
			}
			if got := decode[response](t, d.ok(t, args...)).Thread.Author; got != want {
				t.Fatalf("expected %q override on %s, got %q", want, target, got)
			}
		}
	}
	before := d.contents(t, path+".doct.json")
	d.ok(t, "author", "--clear")
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("clearing a preference changed prior attribution")
	}
	post(path, "local")
	d.check(t, true)
}
