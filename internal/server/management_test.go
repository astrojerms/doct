//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func control(t *testing.T, v session.View, id string) review.Control {
	t.Helper()
	c, ok := v.Control(id)
	if !ok || c.Guard == "" || c.Purge {
		t.Fatalf("missing guard or exposed remote purge for %q: %+v", id, c)
	}
	return c
}

func sidecar(t *testing.T, s *site) string {
	t.Helper()
	data, err := os.ReadFile(s.path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLoopbackManagementRequiresCurrentIntent(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	// Legacy contributions don't need an instance on loopback.
	noInstance := session.View{Revision: v.Revision}
	thread := applyAs(t, s, "", noInstance, session.Action{Op: "comment", Quote: "Plan", Body: "old", Author: "Lee"}, 200)
	id := thread.Messages[0].ID
	c := control(t, getView(t, s), id)
	if !c.Manage {
		t.Fatal("missing loopback moderation")
	}
	edit := session.Action{Op: "edit", ID: id, Guard: c.Guard, Body: "corrected"}
	before := sidecar(t, s)
	applyAs(t, s, "", noInstance, edit, 409)
	applyAs(t, newHandler(s.path, s.host), "", v, edit, 409)
	applyAs(t, s, "", session.View{Instance: v.Instance, Revision: "outdated"}, edit, 409)
	applyAs(t, s, "", v, session.Action{Op: "delete", ID: id}, 400)
	for _, extra := range []string{`"author":"Lee"`, `"quote":""`, `"body":""`, `"undo":""`, `"role":"editor"`, `"key":"forged"`} {
		body := fmt.Sprintf(`{%s,"op":"delete","id":%q,"guard":%q,"revision":%q,"instance":%q}`, extra, id, c.Guard, v.Revision, v.Instance)
		request(t, s, post(s, body), 400)
	}
	for _, extra := range []string{`"guard":""`, `"undo":""`} {
		request(t, s, post(s, fmt.Sprintf(`{"op":"init","revision":%q,%s}`, v.Revision, extra)), 400)
	}
	if sidecar(t, s) != before {
		t.Fatal("invalid intent changed the sidecar")
	}
	updated := applyAs(t, s, "", v, edit, 200)
	if m := updated.Messages[0]; m.ID != id || m.Author != "Lee" || m.Body != edit.Body || m.EditedAt == nil || m.EditedBy == "" {
		t.Fatalf("wrong correction: %+v", m)
	}
	current := getView(t, s)
	c = control(t, current, id)
	if current.Revision != v.Revision || c.Undo == "" || updated.Controls[1] != c {
		t.Fatal("missing current-only result controls at an unchanged source revision")
	}
	before = sidecar(t, s)
	applyAs(t, s, "", v, session.Action{Op: "delete", ID: id, Guard: edit.Guard}, 409)
	applyAs(t, s, "", v, session.Action{Op: "purge", ID: id, Guard: c.Guard}, 403)
	undo := session.Action{Op: "undo", ID: id, Guard: c.Guard}
	applyAs(t, s, "", v, undo, 400)
	if sidecar(t, s) != before {
		t.Fatal("conflict or purge consumed recoverable content")
	}
	undo.Undo = c.Undo
	if restored := applyAs(t, s, "", v, undo, 200); restored.Messages[0].Body != "old" {
		t.Fatal("undo did not restore the message")
	}
	applyAs(t, s, "", v, undo, 409)
	applyAs(t, s, "", v, edit, 409) // A return to the original text is not a return to its old guard.
}

func TestConcurrentGuardedReattachments(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	thread := applyAs(t, s, "", v, session.Action{Op: "highlight", Quote: "Plan", Author: "Lee"}, 200)
	// Both choices refer to the same inspected thread and Markdown. Only
	// the first writer to acquire the lock can still have a current guard.
	starts := []int{strings.Index(source, "go"), strings.LastIndex(source, "go")}
	var responses [2]*httptest.ResponseRecorder
	start, done := make(chan struct{}), make(chan struct{})
	for i, offset := range starts {
		body := fmt.Sprintf(`{"op":"reattach","id":%q,"guard":%q,"instance":%q,"revision":%q,"quote":"go","start":%d}`,
			thread.ID, thread.Controls[0].Guard, v.Instance, v.Revision, offset)
		r := post(s, body)
		responses[i] = httptest.NewRecorder()
		go func() {
			<-start
			s.ServeHTTP(responses[i], r)
			done <- struct{}{}
		}()
	}
	close(start)
	<-done
	<-done
	winner := 0
	if responses[1].Code == 200 {
		winner = 1
	}
	if responses[winner].Code != 200 || responses[1-winner].Code != 409 {
		t.Fatalf("expected one save and one conflict: %d %s; %d %s", responses[0].Code, responses[0].Body, responses[1].Code, responses[1].Body)
	}
	after := getView(t, s)
	if after.Revision != v.Revision || after.Threads[0].Anchor.Start != starts[winner] {
		t.Fatalf("lost the winning placement: %+v", after)
	}

	// An explicitly empty guard must not downgrade to a legacy write.
	before := sidecar(t, s)
	request(t, s, post(s, fmt.Sprintf(`{"op":"reattach","id":%q,"guard":"","revision":%q,"quote":"Plan"}`, thread.ID, v.Revision)), 400)
	if sidecar(t, s) != before {
		t.Fatal("empty guard changed the review")
	}
	applyAs(t, s, "", session.View{Revision: v.Revision}, session.Action{Op: "reattach", ID: thread.ID, Quote: "Plan"}, 200)
}

func TestOwnershipRequiresCredentialAccountAndAuthority(t *testing.T) {
	open := newSite(t)
	const name = "Céline"
	token := rand.Text() + rand.Text()
	serve := func(host, account, secret string) *site {
		t.Helper()
		path := filepath.Join(t.TempDir(), "access.json")
		config := fmt.Sprintf(`{"users":[{"name":%q,"role":"commenter","token":%q}]}`, account, secret)
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		a, err := readAccessFor(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := newHandler(open.path, host)
		if err := s.protect(a, ""); err != nil {
			t.Fatal(err)
		}
		return s
	}
	legacy, err := session.LocalApply(open.path, session.Action{Op: "comment", Quote: "Plan", Author: name, Body: "legacy"})
	if err != nil {
		t.Fatal(err)
	}
	thread := applyAs(t, open, "", getView(t, open), session.Action{Op: "reply", ID: legacy.Thread.ID, Author: name, Body: "open"}, 200)
	s := serve(open.host, name, token)
	before := sidecar(t, s)
	cookie := login(t, s, token, nil)
	view := snapshot(t, s, "", cookie)
	for _, message := range thread.Messages {
		c := control(t, view, message.ID)
		if c.Manage || c.Undo != "" {
			t.Fatal("a display name conferred ownership")
		}
		applyAs(t, s, token, snapshot(t, s, token, nil), session.Action{Op: "edit", ID: c.ID, Guard: c.Guard, Body: "forged"}, 403)
		applyAs(t, s, token, snapshot(t, s, token, nil), session.Action{Op: "delete", ID: c.ID, Guard: c.Guard}, 403)
	}
	if sidecar(t, s) != before {
		t.Fatal("read or denied write migrated the legacy sidecar")
	}
	body := fmt.Sprintf(`{"op":"reply","id":%q,"author":"Eve","body":"signed","revision":%q,"instance":%q}`, thread.ID, view.Revision, view.Instance)
	created := request(t, s, browserPost(s, "/api/threads", body, cookie), 200)
	view = snapshot(t, s, "", cookie)
	own := view.Threads[0].Messages[2]
	c := control(t, view, own.ID)
	if own.Author != name || !c.Manage {
		t.Fatal("protected reply was not attributed to the authenticated account")
	}
	before = sidecar(t, s)
	var stored struct {
		Version int
		History []struct{ Owner string }
	}
	if json.Unmarshal([]byte(before), &stored) != nil || stored.Version != 2 || len(stored.History) != 1 || stored.History[0].Owner == "" {
		t.Fatal("first protected contribution did not store private v2 evidence")
	}
	get := request(t, s, bearer(httptest.NewRequest("GET", s.origin+"/api/document", nil), token), 200)
	for _, secret := range []string{token, fmt.Sprintf("%x", sha256.Sum256([]byte(token))), stored.History[0].Owner} {
		if strings.Contains(created.Body.String(), secret) || strings.Contains(get.Body.String(), secret) {
			t.Fatal("ownership or credential evidence in a live response")
		}
	}
	edit := session.Action{Op: "edit", ID: own.ID, Guard: c.Guard, Body: "changed"}
	old := fmt.Sprintf(`{"op":"delete","id":%q,"guard":%q,"revision":%q,"instance":%q}`, own.ID, c.Guard, view.Revision, view.Instance)
	replacement := login(t, s, token, cookie)
	request(t, s, browserPost(s, "/api/threads", old, cookie), 401)
	request(t, s, browserPost(s, "/api/threads", old, replacement), 409)
	for _, tc := range []struct{ host, account, secret string }{
		{"127.0.0.1:8443", name, token}, {"localhost:7331", name, token},
		{s.host, name, rand.Text() + rand.Text()}, {s.host, "CÉLINE", token},
	} {
		other := serve(tc.host, tc.account, tc.secret)
		v := snapshot(t, other, tc.secret, nil)
		if control(t, v, own.ID).Manage {
			t.Fatal("ownership survived a change of authority, credential or account")
		}
		applyAs(t, other, tc.secret, v, edit, 403)
		applyAs(t, other, tc.secret, v, session.Action{Op: "delete", ID: own.ID, Guard: c.Guard}, 403)
	}
	if sidecar(t, s) != before {
		t.Fatal("wrong principal changed the review")
	}
	// The original account can use a bearer token after a server restart.
	restarted := serve(s.host, name, token)
	v := snapshot(t, restarted, token, nil)
	if result := applyAs(t, restarted, token, v, edit, 200); result.Messages[2].EditedBy != name {
		t.Fatal("lost authenticated editor identity")
	}
}

func TestProtectedModerationAndRecovery(t *testing.T) {
	s, users := sharedSite(t)
	owner := snapshot(t, s, users.commenter, nil)
	editor := snapshot(t, s, users.editor, nil)
	const withdrawn = "private-withdrawn-7319"
	const hidden = "private-discussion-4607"
	thread := applyAs(t, s, users.commenter, owner, session.Action{Op: "comment", Quote: "Plan", Body: withdrawn}, 200)
	id := thread.Messages[0].ID
	stale := control(t, snapshot(t, s, users.editor, nil), thread.ID)
	replied := applyAs(t, s, users.editor, editor, session.Action{Op: "reply", ID: thread.ID, Body: hidden}, 200)
	applyAs(t, s, users.editor, editor, session.Action{Op: "delete-thread", ID: thread.ID, Guard: stale.Guard}, 409)
	reader := snapshot(t, s, users.reader, nil)
	owner = snapshot(t, s, users.commenter, nil)
	if control(t, reader, id).Manage || control(t, owner, thread.ID).Manage || control(t, owner, replied.Messages[1].ID).Manage {
		t.Fatal("offered moderation to a reader or commenter")
	}
	before := sidecar(t, s)
	for _, op := range []string{"delete-thread", "unhighlight"} {
		applyAs(t, s, users.commenter, owner, session.Action{Op: op, ID: thread.ID, Guard: replied.Controls[0].Guard}, 403)
	}
	applyAs(t, s, users.reader, reader, session.Action{Op: "edit", ID: id, Guard: replied.Controls[1].Guard, Body: "not mine"}, 403)
	applyAs(t, s, users.commenter, owner, session.Action{Op: "delete", ID: replied.Messages[1].ID, Guard: replied.Controls[2].Guard}, 403)
	if sidecar(t, s) != before {
		t.Fatal("denied moderation changed the review")
	}
	deleted := applyAs(t, s, users.editor, editor, session.Action{Op: "delete", ID: id, Guard: replied.Controls[1].Guard}, 200)
	c := deleted.Controls[1]
	if !deleted.Messages[0].Deleted || deleted.Messages[0].Body != "" || c.Undo == "" || c.Purge || control(t, snapshot(t, s, users.commenter, nil), id).Undo != "" {
		t.Fatal("withdrawal disclosed content or granted unauthorized recovery")
	}
	applyAs(t, s, users.commenter, owner, session.Action{Op: "undo", ID: id, Guard: c.Guard, Undo: c.Undo}, 403)
	applyAs(t, s, users.editor, editor, session.Action{Op: "purge", ID: id, Guard: c.Guard}, 403)
	remove := session.Action{Op: "delete-thread", ID: thread.ID, Guard: deleted.Controls[0].Guard}
	if result := applyAs(t, s, users.editor, editor, remove, 200); result != nil {
		t.Fatal("returned a hidden thread")
	}
	before = sidecar(t, s)
	for _, token := range []string{users.reader, users.commenter, users.editor} {
		w := request(t, s, bearer(httptest.NewRequest("GET", s.origin+"/api/document", nil), token), 200)
		var v session.View
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Threads) != 0 || strings.Contains(w.Body.String(), withdrawn) || strings.Contains(w.Body.String(), hidden) {
			t.Fatal("disclosed a hidden discussion in a snapshot")
		}
		if token != users.editor && len(v.Trash) != 0 {
			t.Fatal("exposed another role's thread recovery controls")
		}
	}
	trash := control(t, snapshot(t, s, users.editor, nil), thread.ID)
	restore := session.Action{Op: "undo", ID: thread.ID, Guard: trash.Guard, Undo: trash.Undo}
	applyAs(t, s, users.commenter, owner, restore, 403)
	applyAs(t, s, users.editor, editor, session.Action{Op: "purge", ID: thread.ID, Guard: trash.Guard}, 403)
	if sidecar(t, s) != before {
		t.Fatal("unauthorized restore or irreversible purge modified recovery")
	}
	restored := applyAs(t, s, users.editor, editor, restore, 200)
	if !restored.Messages[0].Deleted || restored.Messages[1].Body != hidden {
		t.Fatal("restoring the discussion also undid message moderation")
	}
}
