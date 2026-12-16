package e2e

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Send the editor's bytes through a real pipe, never argv. Ordinary draft.run
// supplies a nonempty stdin, which is also useful for rejected flag combinations.
func (d draft) pipeReply(t *testing.T, args []string, body string, accept bool) response {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = d.dir
	cmd.Stdin = strings.NewReader(body)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if accept {
		if err != nil || stderr.Len() != 0 {
			t.Fatalf("reply from stdin: %v, stderr %q", err, stderr.String())
		}
		return decode[response](t, string(out))
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() <= 0 || len(out) != 0 || strings.TrimSpace(stderr.String()) == "" {
		t.Fatalf("expected rejection on stderr only: %v, stdout %q, stderr %q", err, out, stderr.String())
	}
	exclude(t, stderr.String(), "PrivateDraft", "\x1b")
	return response{}
}

func TestGuardedReplyFromDiscovery(t *testing.T) {
	d := newDraft(t, "Café: one worker.\r\n")
	for _, question := range []string{"When?", "Why?"} {
		d.ok(t, "comment", path, "--quote", "worker", "--body", question)
	}
	list := d.json(t, "threads", path, "--open", "--json")
	if len(list.Threads) != 2 || list.DocumentID == "" {
		t.Fatalf("missing choices: %+v", list)
	}
	other, chosen := list.Threads[0], list.Threads[1]
	id := chosen.ID
	guard := chosen.control(t, id).Guard
	args := []string{"reply", path, id, "--revision", list.Revision, "--guard", guard, "--body-stdin", "--author", "Renée", "--json"}
	d.rejectUpdate(t, "reply", path, other.ID, "--revision", list.Revision, "--guard", guard, "--body-stdin")
	// Unrelated work must neither invalidate this selection nor be overwritten.
	peer := d.json(t, "reply", path, other.ID, "--body", "Tomorrow.", "--json").Thread
	const body = " \tPrivateDraft: ‘café’\r\n--author Mallory | $(touch marker) `echo test`\n\x1b[2J\"\\\t  \r\n\n"
	sent := d.pipeReply(t, args, body, true)
	m := sent.Thread.Messages
	if sent.Path != path || sent.DocumentID != list.DocumentID || sent.Revision != list.Revision || sent.Thread.ID != id ||
		len(m) != 2 || m[0].Body != "Why?" || !slices.Equal(m[:1], chosen.Messages) || m[1].Body != body || m[1].Author != "Renée" {
		t.Fatalf("reply receipt changed selection, text or authorship: %+v", sent)
	}
	sent.Thread.attached(t, strings.Index(d.source, "worker"), "worker")
	// Simulate lost confirmation: the exact request must not append twice.
	before := d.contents(t, path+".doct.json")
	d.pipeReply(t, args, body, false)
	current := d.json(t, "threads", path, "--json")
	if d.contents(t, path+".doct.json") != before || !reflect.DeepEqual(current.Threads, []thread{peer, sent.Thread}) {
		t.Fatalf("unexpected discussions after replay: %+v", current.Threads)
	}
	fresh := current.Threads[1].control(t, id).Guard
	last := d.json(t, "reply", path, id, "--revision", current.Revision, "--guard", fresh, "--body", "Thanks!", "--json").Thread.Messages
	if len(last) != 3 || !slices.Equal(last[:2], m) || last[2].Body != "Thanks!" || last[2].Author != "Alex" {
		t.Fatalf("reply after inspection: %+v", last)
	}
	d.check(t, true)
}

func TestGuardedReplyStaleInspection(t *testing.T) {
	d := newDraft(t, "Keep one queue.\n")
	first := d.json(t, "comment", path, "--quote", "queue", "--body", "Why?", "--json")
	id := first.Thread.ID
	inspect := func() []string {
		t.Helper()
		view := d.json(t, "thread", path, id, "--json")
		return []string{"reply", path, id, "--guard", view.Thread.control(t, id).Guard, "--revision", view.Revision, "--body-stdin", "--json"}
	}
	args := inspect()
	base := d.serve(t)
	d.ok(t, "reply", base, id, "--revision", first.Revision, "--body", "Ordering", "--author", "Sam")
	d.rejectUpdate(t, args...)
	messages := d.json(t, "thread", path, id, "--json").Thread.Messages
	if len(messages) != 2 || messages[1].Body != "Ordering" || messages[1].Author != "Sam" {
		t.Fatalf("lost live reply: %+v", messages)
	}

	// Restoring visible text cannot rewind the inspected history.
	args = inspect()
	mid := messages[1].ID
	c := d.detail(t, path, id).control(t, mid)
	edited := d.json(t, "edit", path, mid, "--guard", c.Guard, "--body", "Correction", "--json").Thread
	restored := d.undo(t, path, edited.control(t, mid))
	if restored.Messages[1].Body != messages[1].Body {
		t.Fatal("undo did not restore the inspected text")
	}
	d.rejectUpdate(t, args...)

	args = inspect()
	d.edit(t, "# Plan\n"+d.source)
	d.detail(t, path, id).attached(t, strings.Index(d.source, "queue"), "queue")
	d.rejectUpdate(t, args...)
	args = inspect()
	d.ok(t, "reattach", path, id, "--quote", "one")
	d.rejectUpdate(t, args...)
	d.ok(t, "resolve", path, id)
	d.rejectUpdate(t, inspect()...)
}

func TestGuardedReplyInvalidInput(t *testing.T) {
	d := newDraft(t, "Keep one queue.")
	view := d.json(t, "comment", path, "--quote", "queue", "--body", "Why?", "--json")
	id := view.Thread.ID
	guard := view.Thread.control(t, id).Guard
	args := []string{"reply", path, id, "--revision", view.Revision, "--guard", guard, "--body-stdin", "--json", "--author", "Sam"}
	d.rejectUpdate(t, "reply", path, id, "--revision", view.Revision, "--body-stdin")
	d.rejectUpdate(t, "reply", path, id, "--guard", guard, "--body", "No revision")
	d.rejectUpdate(t, append(args, "--body", "Competing source")...)
	before := d.contents(t, path+".doct.json")
	for _, body := range []string{" \t\r\n", "PrivateDraft\x1b[2J\xff"} {
		d.pipeReply(t, args, body, false)
		if d.contents(t, path+".doct.json") != before {
			t.Fatal("invalid input changed the review")
		}
		d.check(t, true)
	}
}

func TestGuardedReplyRecoveryAndVersion(t *testing.T) {
	d := newDraft(t, "Keep one queue.\r\n")
	first := d.json(t, "comment", path, "--quote", "queue", "--body", "PrivateQuestion", "--json")
	id := first.Thread.ID
	args := []string{"reply", path, id, "--revision", first.Revision, "--guard", first.Thread.control(t, id).Guard, "--body-stdin", "--json"}
	const review = path + ".doct.json"
	before := d.contents(t, review)
	t.Run("replacement review", func(t *testing.T) {
		replacement := newDraft(t, d.source)
		newID := replacement.json(t, "init", path, "--json").DocumentID
		replacement.writeFixture(t, review, strings.Replace(before, first.DocumentID, newID, 1))
		view := replacement.json(t, "thread", path, id, "--json")
		if view.DocumentID == first.DocumentID || view.Thread.ID != id || view.Revision != first.Revision {
			t.Fatal("expected a different review with the same thread and source")
		}
		replacement.rejectUpdate(t, args...)
	})
	t.Run("future format", func(t *testing.T) {
		d := newDraft(t, d.source)
		file := decode[map[string]json.RawMessage](t, before)
		file["version"] = json.RawMessage("999")
		future, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		d.writeFixture(t, review, string(future))
		for _, command := range [][]string{{"threads", path, "--json"}, args, {"reply", path, id, "--body", "Ordinary reply"}} {
			problem := d.reject(t, command...)
			contains(t, problem, "unsupported review version", "999")
			exclude(t, problem, "PrivateQuestion")
			if d.contents(t, review) != string(future) {
				t.Fatalf("%s rewrote a future review", command[0])
			}
			d.check(t, true)
		}
	})
	for diagnostic, marker := range map[string]string{
		"interrupted acceptance": `{"suggestion_id":`,
		"pending sync":           "doct-sync-v1 sha256:" + strings.Repeat("a", 64),
	} {
		t.Run(diagnostic, func(t *testing.T) {
			d := newDraft(t, d.source)
			d.writeFixture(t, review, before)
			d.writeFixture(t, path+".doct.txn", marker)
			contains(t, d.reject(t, args...), diagnostic)
			if d.contents(t, path+".doct.txn") != marker || d.contents(t, review) != before || d.contents(t, path) != d.source {
				t.Fatal("reply disturbed pending recovery")
			}
		})
	}
}

func TestGuardedReplyNoSessionContact(t *testing.T) {
	d := newDraft(t, "Keep one queue.")
	view := d.json(t, "highlight", path, "--quote", "queue", "--json")
	id := view.Thread.ID
	guard := view.Thread.control(t, id).Guard
	// Count connections, including TLS handshakes that never send HTTP.
	trap := httptest.NewUnstartedServer(http.NotFoundHandler())
	trap.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			t.Error("local-only reply contacted a listener")
		}
	}
	trap.Start()
	defer trap.Close()
	for _, origin := range []string{trap.URL, strings.Replace(trap.URL, "http:", "https:", 1)} {
		if strings.HasPrefix(origin, "https:") {
			t.Setenv("DOCT_ORIGIN", origin)
			t.Setenv("DOCT_TOKEN", accessToken())
		}
		for _, prefix := range [][]string{{"reply", origin, id}, {"workspace", origin, "doc", view.DocumentID, "reply", id}} {
			args := append(prefix, "--revision", view.Revision)
			d.rejectUpdate(t, append(args, "--guard", guard, "--body", "PrivateDraft")...)
			d.rejectUpdate(t, append(args, "--guard", guard, "--body-stdin")...)
			d.rejectUpdate(t, append(args, "--body-stdin")...)
		}
	}
}
