//go:build darwin || linux

package server

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func mixedRound(t *testing.T, s *site) (session.View, review.Submission) {
	t.Helper()
	submitBatch(t, s, batchFor(getView(t, s)), 200)
	v := getView(t, s)
	thread := &v.Threads[0]
	req := batchFor(v)
	req.Replies = []review.DraftReply{
		{Index: 0, ThreadID: thread.ID, Guard: thread.Controls[0].Guard, Body: "Follow up"},
		{Index: 2, ThreadID: thread.ID, Guard: thread.Controls[0].Guard, Body: "Another question"},
	}
	return v, req
}

func TestPresentationHTTPRejectsAmbiguousReplies(t *testing.T) {
	s := presentationSite(t, nil)
	v, req := mixedRound(t, s)
	key := browserSubmissionKey(t, s)
	before, valid := sidecar(t, s), batchBody(t, req)
	for _, change := range [][2]string{
		{`"index":0,`, ""}, {`"index":2,`, ""}, {`"index":0`, `"index":null`},
		{`"index":0`, `"index":1,"index":0`}, {`"index":0`, `"index":0,"INDEX":0`},
		{`"index":0`, `"index":0.0`}, {`"index":0`, `"index":"0"`}, {`"index":0`, `"index":-1`},
		{`"index":0`, `"index":3`}, {`"index":2`, `"index":0`}, {`"index":2`, `"index":4`},
		{`"index":0`, `"index":0,"start":0`}, {req.Replies[0].Guard, ""}, {req.Replies[0].ThreadID, " "},
		{req.Replies[1].Body, " "}, {req.Note, ""}, {`"replies":`, `"replies":[],"replies":`},
	} {
		bad := strings.Replace(valid, change[0], change[1], 1)
		for _, r := range []*http.Request{browserPost(s, "/api/review", bad, nil), sealedPost(s, sealReview(t, key, bad))} {
			w := request(t, s, r, 400)
			if strings.Contains(w.Body.String(), session.SubmissionRejectedCode) {
				t.Fatalf("malformed request was treated as reconciled: %s", w.Body)
			}
		}
	}
	if sidecar(t, s) != before {
		t.Fatal("malformed replies published part of the round")
	}

	// A changed target is a checked conflict, not a malformed request or
	// permission to send the openers, the other replies or the note alone.
	applyAs(t, s, "", v, session.Action{Op: "reply", ID: req.Replies[0].ThreadID,
		Author: "Ada", Body: "Changed", ExpectedDocumentID: &v.DocumentID}, 200)
	before = sidecar(t, s)
	w := request(t, s, sealedPost(s, sealReview(t, key, valid)), 409)
	if !strings.Contains(w.Body.String(), session.SubmissionRejectedCode) || sidecar(t, s) != before {
		t.Fatalf("stale reply did not reject the whole round under lock: %s", w.Body)
	}
}

func TestPresentationTerminalReplyOnly(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	s := presentationSite(t, nil)
	v, req := mixedRound(t, s)
	req.Note, req.Comments, req.Replies = "", nil, req.Replies[:1]
	srv := httptest.NewUnstartedServer(s)
	s.host = srv.Listener.Addr().String()
	s.origin = "http://" + s.host
	srv.Start()
	defer srv.Close()

	floor := v.Presentation.Cursor
	receipt, err := session.SubmitReview(t.Context(), srv.URL, req, floor, false)
	if err != nil || receipt.Cursor != floor+1 || receipt.Finish || receipt.ThreadIDs == nil || len(receipt.ThreadIDs) != 0 || len(receipt.ReplyIDs) != 1 {
		t.Fatalf("invalid reply-only delivery: %+v, %v", receipt, err)
	}
	after := getView(t, s)
	if len(after.Threads) != len(v.Threads) || len(after.Threads[0].Messages) != 2 || after.Threads[0].Messages[1].ID != receipt.ReplyIDs[0] {
		t.Fatal("reply-only delivery did not name the new message on the existing thread")
	}
	committed := sidecar(t, s)
	replay, err := session.SubmitReview(t.Context(), srv.URL, req, floor, true)
	if err != nil || !reflect.DeepEqual(replay, receipt) || sidecar(t, s) != committed {
		t.Fatalf("failed to reconcile a reply after its guard changed: %+v, %v", replay, err)
	}
}

func TestPresentationMixedEnvelopeReconciliation(t *testing.T) {
	s := presentationSite(t, nil)
	v, req := mixedRound(t, s)
	wire := sealReview(t, browserSubmissionKey(t, s), batchBody(t, req))
	first := request(t, s, sealedPost(s, wire), 200)
	var receipt review.Receipt
	if err := json.Unmarshal(first.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	after := getView(t, s)
	if receipt.Cursor != 2 || after.Presentation.Cursor != 2 || len(after.Threads) != 4 || len(after.Threads[0].Messages) != 3 ||
		len(receipt.ThreadIDs) != 2 || len(receipt.ReplyIDs) != 2 || receipt.ReplyIDs[0] == receipt.ReplyIDs[1] {
		t.Fatalf("wrong mixed delivery: %+v", receipt)
	}
	for i, reply := range req.Replies {
		message := after.Threads[0].Messages[i+1]
		if after.Threads[i+2].ID != receipt.ThreadIDs[i] || message.ID != receipt.ReplyIDs[i] || message.Body != reply.Body || message.Author != req.Author {
			t.Fatalf("wrong thread or message at %d: %+v", i, receipt)
		}
	}
	committed := sidecar(t, s)
	retry := request(t, s, sealedPost(s, wire), 200)
	if !bytes.Equal(first.Body.Bytes(), retry.Body.Bytes()) || sidecar(t, s) != committed {
		t.Fatal("same sealed bytes did not recover the original mixed receipt")
	}
	finish := review.Submission{ReviewID: req.ReviewID, DocumentID: v.DocumentID, Instance: v.Instance,
		Revision: v.Revision, Author: req.Author, SubmissionID: rand.Text(), Finish: true}
	submitBatch(t, s, finish, 200)
	if err := os.WriteFile(s.path, []byte(presentedSource+"!"), 0600); err != nil {
		t.Fatal(err)
	}

	resumed := newHandler(s.path, s.host)
	var err error
	resumed.presentation, err = newPresentation(s.presentation.store, s.presentation.meta)
	if err != nil {
		t.Fatal(err)
	}
	committed = sidecar(t, resumed)
	w := request(t, resumed, sealedPost(resumed, wire), 409)
	if strings.Contains(w.Body.String(), session.SubmissionRejectedCode) {
		t.Fatal("replacement listener repudiated an unreadable operation")
	}
	key := browserSubmissionKey(t, resumed)
	request(t, resumed, sealedPost(resumed, sealReview(t, key, batchBody(t, req))), 409)
	req.Instance, receipt.Instance = resumed.instance, resumed.instance
	w = request(t, resumed, sealedPost(resumed, sealReview(t, key, batchBody(t, req))), 200)
	var got review.Receipt
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, receipt) || sidecar(t, resumed) != committed {
		t.Fatalf("rebound submission did not confirm the original delivery: %s", w.Body)
	}

	thread := &after.Threads[0]
	req.SubmissionID, req.Note, req.Comments = rand.Text(), "", nil
	req.Replies = []review.DraftReply{{Index: 0, ThreadID: thread.ID, Guard: thread.Controls[0].Guard, Body: "One more"}}
	submitBatch(t, resumed, req, 409)
}
