package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/agentops"
)

func discussionResult(t *testing.T, args ...string) agentops.ReviewResult {
	t.Helper()
	var r agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, append(args, "--json")...)), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDiscussionArgumentErrors(t *testing.T) {
	for _, args := range [][]string{
		{"edit", "p", "id", "--body=x"}, {"edit", "p", "id", "--guard=g", "--body= \t"},
		{"edit", "p", "id", "--guard=g", "--body=x", "--author=Sam"},
		{"delete", "p", "id"}, {"delete", "p", "id", "--guard= "}, {"delete", "p", "id", "--guard=g", "--body=x"},
		{"unhighlight", "p", "id"}, {"unhighlight", "p", "id", "--guard=g", "--guard=h"},
		{"delete-thread", "p", "id"}, {"delete-thread", "p", "id", "--guard=g", "--undo=u"},
		{"undo", "p", "id", "--guard=g"}, {"undo", "p", "id", "--undo=u"}, {"undo", "p", "id", "--guard=g", "--undo= "},
		{"link", "p", "id", "--revision=rev"}, {"link", "p", "\t"}, {"trash", "p", "id"},
		{"purge", "p"}, {"purge", "p", "id", "--guard=g"}, {"purge", "p", "id", "--confirm"},
		{"purge", "p", "id", "--confirm="}, {"purge", "p", "id", "--confirm=g", "--confirm=h"},
	} {
		cmd := newCommand(args[0])
		if err := cmd.parse(args[1:]); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestDiscussionDetailsAndTrash(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Ada")
	const path = "notes.md"
	const quote, private = "hidden-thread-quote", "withdrawn-private"
	if err := os.WriteFile(path, []byte(quote), 0600); err != nil {
		t.Fatal(err)
	}
	first := discussionResult(t, "comment", path, "--quote", quote, "--body", private)
	id, msg := first.Thread.ID, first.Thread.Messages[0].ID
	link := invoke(t, "link", path, msg)
	for _, part := range []string{"#message?", "document=" + first.DocumentID, "thread=" + id, "id=" + msg} {
		if !strings.Contains(link, part) {
			t.Errorf("missing %q in link %q", part, link)
		}
	}
	const body = "replacement\x1b[2J\r"
	edited := discussionResult(t, "edit", path, msg, "--body", body, "--guard", first.Thread.Controls[1].Guard).Thread
	m, control := edited.Messages[0], edited.Controls[1]
	if m.EditedAt == nil || m.EditedBy == "" || m.Author != "Ada" || control.Undo == "" || !control.Purge {
		t.Fatalf("missing edit metadata or recovery: %+v, %+v", m, control)
	}
	detail := invoke(t, "thread", path, id)
	for _, part := range []string{msg, "edited by", m.EditedBy, m.EditedAt.Format(time.RFC3339Nano), strconv.Quote(body), "--guard " + control.Guard, "--undo " + control.Undo} {
		if !strings.Contains(detail, part) {
			t.Errorf("missing %q in %q", part, detail)
		}
	}
	if strings.ContainsAny(detail, "\x1b\r") || strings.Contains(detail, private) {
		t.Fatalf("unsafe detail: %q", detail)
	}
	deleted := invoke(t, "delete", path, msg, "--guard", control.Guard)
	if !strings.Contains(deleted, "[deleted]") || strings.Contains(deleted, "replacement") {
		t.Fatalf("unexpected deletion: %q", deleted)
	}
	thread := discussionResult(t, "thread", path, id).Thread
	unmarked := invoke(t, "unhighlight", path, id, "--guard", thread.Controls[0].Guard)
	if !strings.Contains(unmarked, "unhighlighted") || !strings.Contains(unmarked, "attached") {
		t.Fatalf("missing mark or placement state: %q", unmarked)
	}
	thread = discussionResult(t, "thread", path, id).Thread
	invoke(t, "delete-thread", path, id, "--guard", thread.Controls[0].Guard)
	var trash agentops.TrashResult
	if err := json.Unmarshal([]byte(invoke(t, "trash", path, "--json")), &trash); err != nil || len(trash.Trash) != 1 {
		t.Fatalf("trash: %+v, %v", trash, err)
	}
	item := trash.Trash[0]
	text := invoke(t, "trash", path)
	if !strings.Contains(text, id) || !strings.Contains(text, "--guard "+item.Guard) || !strings.Contains(text, "--undo "+item.Undo) {
		t.Fatalf("missing recovery tokens: %q", text)
	}
	preview := invoke(t, "purge", path, id)
	if !strings.Contains(preview, id) || !strings.Contains(preview, "descendant") {
		t.Fatalf("missing thread scope: %q", preview)
	}
	for _, secret := range []string{private, "replacement", quote} {
		if strings.Contains(text+preview, secret) {
			t.Errorf("trash or preview exposed %q", secret)
		}
	}
	restored := discussionResult(t, "undo", path, id, "--guard", item.Guard, "--undo", item.Undo).Thread
	if restored.ID != id || !restored.Unhighlighted || !restored.Messages[0].Deleted {
		t.Fatalf("restore undid an unrelated action: %+v", restored)
	}
}

func TestPurgeNeedsExactPreview(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Jo")
	const path, private = "draft.md", "prior-only-text"
	if err := os.WriteFile(path, []byte("draft"), 0600); err != nil {
		t.Fatal(err)
	}
	stored := func() string {
		t.Helper()
		b, err := os.ReadFile(path + ".doct.json")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	th := discussionResult(t, "comment", path, "--quote=draft", "--body", private).Thread
	msg := th.Messages[0].ID
	th = discussionResult(t, "edit", path, msg, "--body=current-message-body", "--guard", th.Controls[1].Guard).Thread
	before := stored()
	text := invoke(t, "purge", path, msg)
	data := invoke(t, "purge", path, msg, "--json")
	var p agentops.PurgeResult
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		t.Fatal(err)
	}
	if p.Scope != "message" || p.ID != msg || p.ThreadID != th.ID || p.Guard == "" || p.Purged || !strings.Contains(text, "--confirm "+p.Guard) {
		t.Fatalf("wrong preview scope or guard: %q, %q", data, text)
	}
	for _, part := range []string{msg, th.ID, "undo", "git history", "branches", "backups", "archives", "exports", "recipients"} {
		for _, out := range []string{data, text} {
			if !strings.Contains(strings.ToLower(out), strings.ToLower(part)) {
				t.Errorf("missing %q from %q", part, out)
			}
		}
	}
	if strings.Contains(text+data, private) || stored() != before {
		t.Fatal("preview disclosed recovery data or changed the review")
	}
	for _, args := range [][]string{
		{"purge", path, msg, "--confirm", th.Controls[1].Guard},
		{"purge", path, th.ID, "--confirm", p.Guard},
		{"purge", path, msg, "--confirm", p.Guard, "--revision=old"},
	} {
		var out bytes.Buffer
		if err := run(append(args, "--json"), &out); err == nil || out.Len() != 0 || stored() != before {
			t.Fatalf("unsafe confirmation %q: %v, %q", args, err, out.String())
		}
	}
	result := invoke(t, "purge", path, msg, "--confirm", p.Guard, "--revision", p.Revision)
	after := stored()
	if !strings.Contains(result, msg) || !strings.Contains(after, "current-message-body") || strings.Contains(after+result, private) {
		t.Fatal("purge did not remove only the selected history")
	}
}
