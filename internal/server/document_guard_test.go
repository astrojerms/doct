//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestPostDocumentGuardSchema(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	comment := `"op":"comment","quote":"Plan","author":"Lee","body":"Why?"`
	for _, fields := range []string{
		`"expected_document_id":null,` + comment,
		`"expected_document_id":0,` + comment,
		`"expected_document_id":"old","expected_document_id":"",` + comment,
		`"expected_document_id":"","op":"init"`,
		`"expected_document_id":"","op":"highlight","quote":"Plan","author":"Lee"`,
	} {
		request(t, s, post(s, fmt.Sprintf(`{%s,"revision":%q}`, fields, v.Revision)), 400)
	}
	if _, err := os.Stat(s.path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid request created review: %v", err)
	}
	body := fmt.Sprintf(`{"expected_document_id":"",%s,"revision":%q,"instance":%q}`, comment, v.Revision, v.Instance)
	request(t, s, post(s, body), 200)
	before := sidecar(t, s)
	request(t, s, post(s, body), 409)
	if sidecar(t, s) != before {
		t.Fatal("stale first comment changed an initialized review")
	}
}

func TestReplacementReviewRejectsPostsOnUnchangedSource(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	s := newSite(t)
	server := httptest.NewUnstartedServer(s)
	s.host = server.Listener.Addr().String()
	s.origin = "http://" + s.host
	server.Start()
	defer server.Close()

	ctx := t.Context()
	created, err := session.Apply(ctx, server.URL, session.Action{Op: "comment", Quote: "Plan", Author: "Lee", Body: "Original"})
	if err != nil {
		t.Fatal(err)
	}
	v := getView(t, s)
	reply := session.Action{Op: "reply", ID: created.Thread.ID, Author: "Jo", Body: "Answer", ExpectedDocumentID: &v.DocumentID}
	comment := session.Action{Op: "comment", Quote: "Plan", Author: "Jo", Body: "Another", ExpectedDocumentID: &v.DocumentID}

	// Replace the sidecar but reuse every thread and message ID. Neither
	// the server instance nor the source revision can detect this switch.
	replacement, err := review.Load(s.path)
	if err != nil {
		t.Fatal(err)
	}
	replacement.DocumentID = "replacement"
	data, err := json.Marshal(replacement)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	applyAs(t, s, "", v, reply, 409)
	applyAs(t, s, "", v, comment, 409)
	// The Go client may fetch a missing source revision, but must not refresh
	// an explicit review expectation or retry the post after a conflict.
	reply.Instance = v.Instance
	if _, err := session.Apply(ctx, server.URL, reply); !errors.Is(err, session.ErrStale) {
		t.Fatalf("expected stale reply: %v", err)
	}
	if sidecar(t, s) != string(data) {
		t.Fatal("stale post changed the replacement review")
	}
	if got, err := os.ReadFile(s.path); err != nil || string(got) != source {
		t.Fatalf("source changed: %q, %v", got, err)
	}
	current := getView(t, s)
	reply.ExpectedDocumentID = &current.DocumentID
	posted := applyAs(t, s, "", current, reply, 200)
	if len(posted.Messages) != 2 || posted.Messages[1].Body != reply.Body {
		t.Fatalf("missing guarded reply: %+v", posted)
	}
	comment.ExpectedDocumentID = nil // Older clients omit the guard, even on initialized reviews.
	applyAs(t, s, "", current, comment, 200)
}

func TestProtectedPostDocumentGuard(t *testing.T) {
	s, users := sharedSite(t)
	v := snapshot(t, s, users.commenter, nil)
	comment := session.Action{Op: "comment", Quote: "Plan", Body: "Question", Author: "Forged", ExpectedDocumentID: &v.DocumentID}
	applyAs(t, s, users.reader, snapshot(t, s, users.reader, nil), comment, 403)
	applyAs(t, s, users.commenter, session.View{Revision: v.Revision}, comment, 409)
	thread := applyAs(t, s, users.commenter, v, comment, 200)
	current := snapshot(t, s, users.commenter, nil)
	reply := session.Action{Op: "reply", ID: thread.ID, Body: "Answer", ExpectedDocumentID: &v.DocumentID}
	before := sidecar(t, s)
	applyAs(t, s, users.commenter, current, reply, 409)
	if sidecar(t, s) != before {
		t.Fatal("stale reply altered protected discussion or ownership")
	}
	reply.ExpectedDocumentID = &current.DocumentID
	applyAs(t, s, users.commenter, current, reply, 200)
	updated := snapshot(t, s, users.commenter, nil)
	if len(updated.Threads) != 1 || len(updated.Threads[0].Messages) != 2 {
		t.Fatal("missing protected contributions")
	}
	for _, m := range updated.Threads[0].Messages {
		if m.Author != v.Actor.Name || !control(t, updated, m.ID).Manage {
			t.Fatal("guarded contribution lost verified ownership")
		}
	}
}
