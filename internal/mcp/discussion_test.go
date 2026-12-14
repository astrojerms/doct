//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func toolThread(t *testing.T, r reply) session.Thread {
	t.Helper()
	var result struct {
		Thread  *session.Thread
		Threads []session.Thread
	}
	data := r.content(t, false)
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Thread != nil {
		return *result.Thread
	}
	if len(result.Threads) != 1 {
		t.Fatalf("expected a single discussion: %s", data)
	}
	return result.Threads[0]
}

func TestDiscussionControlsFollowLaunchAuthority(t *testing.T) {
	path := document(t)
	post := invoke(1, "comment", `{"quote":"aaa","body":"private-old"}`)
	posted := toolThread(t, conversation(t, path, "commenter", initialize, ready, post)[1])
	if len(posted.Controls) != 2 || posted.Controls[1].Manage {
		t.Fatalf("posting with a display handle granted moderation: %+v", posted.Controls)
	}
	thread := fmt.Sprintf(`{"id":%q}`, posted.ID)
	assign := invoke(1, "assign", fmt.Sprintf(`{"id":%q,"assignee":"bot"}`, posted.ID))
	assigned := toolThread(t, conversation(t, path, "editor", initialize, ready, assign)[1])
	if len(assigned.Controls) != 2 || !assigned.Controls[1].Manage || assigned.Controls[1].Guard == "" {
		t.Fatalf("missing editor controls after assignment: %+v", assigned.Controls)
	}
	guard := assigned.Controls[1]
	edit := invoke(2, "edit", fmt.Sprintf(`{"id":%q,"guard":%q,"body":"corrected"}`, guard.ID, guard.Guard))
	edited := toolThread(t, conversation(t, path, "editor", initialize, ready, edit)[1])
	if edited.Messages[0].EditedBy != "bot" || edited.Messages[0].EditedAt == nil || edited.Controls[1].Undo == "" || edited.Controls[1].Purge {
		t.Fatalf("editor attribution or controls: %+v", edited)
	}
	for _, role := range []string{"", "reader", "commenter", "editor"} {
		lines := []string{initialize, ready, invoke(1, "thread", thread), invoke(2, "threads", `{}`), invoke(3, "inbox", `{}`), invoke(4, "changes", `{}`)}
		if role == "commenter" || role == "editor" {
			lines = append(lines, invoke(5, "reply", fmt.Sprintf(`{"id":%q,"body":"noted"}`, posted.ID)))
		}
		for _, r := range conversation(t, path, role, lines...)[1:] {
			view := toolThread(t, r)
			if view.ID != posted.ID || view.Messages[0].Body != "corrected" || len(view.Controls) != 1+len(view.Messages) || bytes.Contains(r.Result, []byte("private-old")) {
				t.Fatalf("wrong current discussion for role %q: %s", role, r.Result)
			}
			for _, c := range view.Controls {
				if c.Purge || c.Manage != (role == "editor") || (c.Undo != "") != (role == "editor" && c.ID == guard.ID) {
					t.Fatalf("role %q received unexpected control %+v", role, c)
				}
			}
		}
	}
}

func TestManagementRejectsIdentityOverridesAndAmbiguousIntents(t *testing.T) {
	path := document(t)
	post := invoke(1, "comment", `{"quote":"aaa","body":"private-before"}`)
	initial := toolThread(t, conversation(t, path, "editor", initialize, ready, post)[1])
	msg := initial.Controls[1]
	prefix := fmt.Sprintf(`"id":%q,"guard":%q`, msg.ID, msg.Guard)
	edit := invoke(2, "edit", `{`+prefix+`,"body":"corrected"}`)
	edited := toolThread(t, conversation(t, path, "editor", initialize, ready, edit)[1])
	c := edited.Controls[1]
	args := fmt.Sprintf(`"id":%q,"guard":%q`, c.ID, c.Guard)
	undo := invoke(3, "undo", fmt.Sprintf(`{%s,"undo":%q}`, args, c.Undo))
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"", "commenter"} {
		for _, r := range conversation(t, path, role, initialize, ready, undo, invoke(4, "delete", `{`+args+`}`))[1:] {
			r.wantError(t, -32602)
		}
	}
	lines := []string{initialize, ready, edit, invoke(3, "undo", `{`+args+`}`), invoke(4, "delete", fmt.Sprintf(`{"id":%q}`, c.ID))}
	for _, field := range []string{`"access":{"role":"editor"}`, `"author":"other"`, `"role":"editor"`, `"key":"secret"`, `"path":"other.md"`, `"op":"purge"`, `"undo":"unexpected"`, `"guard":"duplicate"`, `"revision":"stale"`} {
		lines = append(lines, invoke(len(lines), "delete", `{`+args+`,`+field+`}`))
	}
	for _, r := range conversation(t, path, "editor", lines...)[1:] {
		if bytes.Contains(r.content(t, true), []byte("private-before")) {
			t.Fatal("error included retained text")
		}
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("invalid management calls changed the review: %v", err)
	}
	replies := conversation(t, path, "editor", initialize, ready, undo, undo)
	if restored := toolThread(t, replies[1]); restored.Messages[0].Body != "private-before" || restored.Controls[1].Undo != "" {
		t.Fatalf("wrong undo result: %+v", restored)
	}
	replies[2].content(t, true)
}
