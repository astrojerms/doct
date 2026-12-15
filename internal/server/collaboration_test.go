//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

func TestProposalWireGuardsAndDeletion(t *testing.T) {
	s := newSite(t)
	thread := applyAs(t, s, "", getView(t, s), session.Action{Op: "comment", Quote: "Plan", Author: "Sam", Body: "Why?"}, 200)
	v := getView(t, s)
	fields := map[string]any{
		"op": "suggest", "id": thread.ID, "instance": v.Instance, "revision": v.Revision,
		"expected_document_id": v.DocumentID, "guard": thread.Controls[0].Guard, "author": "Sam", "replacement": "",
	}
	submit := func(status int) {
		t.Helper()
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		request(t, s, post(s, string(data)), status)
	}
	before := sidecar(t, s)
	for _, key := range []string{"id", "instance", "revision", "expected_document_id", "guard", "author", "replacement"} {
		old := fields[key]
		delete(fields, key)
		if key == "instance" {
			submit(409)
		} else {
			submit(400)
		}
		fields[key] = nil
		submit(400)
		fields[key] = old
	}
	for _, key := range []string{"quote", "assignee", "body", "undo", "agent", "source_write"} {
		fields[key] = ""
		submit(400)
		delete(fields, key)
	}
	for _, key := range []string{"instance", "revision", "expected_document_id", "guard"} {
		old := fields[key]
		fields[key] = "outdated"
		submit(409)
		fields[key] = old
	}
	if sidecar(t, s) != before {
		t.Fatal("invalid suggestion altered the review")
	}
	submit(200)
	submit(409) // The first proposal changed the guard, not the Markdown.
	v = getView(t, s)
	proposals := v.Threads[0].Suggestions
	if v.Markdown != source || len(proposals) != 1 || proposals[0].Replacement != "" || proposals[0].Status != "pending" {
		t.Fatal("explicit deletion did not stay a single pending proposal")
	}
	fields["op"], fields["id"], fields["guard"] = "accept", proposals[0].ID, v.Threads[0].Controls[0].Guard
	delete(fields, "author")
	delete(fields, "replacement")
	submit(403)
	if current := getView(t, s); current.Markdown != source || current.Threads[0].Suggestions[0].Status != "pending" {
		t.Fatal("open session accepted a proposal")
	}
}

func TestRemoteCollaborationTargets(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	s := newSite(t)
	server := httptest.NewUnstartedServer(s)
	s.host = server.Listener.Addr().String()
	s.origin = "http://" + s.host
	server.Start()
	defer server.Close()
	apply := func(a session.Action) *session.Thread {
		t.Helper()
		r, err := session.Apply(t.Context(), server.URL, a)
		if err != nil || r.Thread == nil {
			t.Fatalf("%s: %v", a.Op, err)
		}
		return r.Thread
	}
	apply(session.Action{Op: "highlight", Quote: "é", Author: "Ada"})
	id := apply(session.Action{Op: "comment", Quote: "Plan", Author: "Ada", Body: "Review"}).ID
	assigned := apply(session.Action{Op: "assign", ID: id, Assignee: "Jo"})
	if assigned.Assignee != "Jo" {
		t.Fatal("assignment did not reach the second discussion")
	}
	question := apply(session.Action{Op: "request", ID: id, Author: "Ada", Assignee: "Jo", Body: "Evidence?"})
	if len(question.Messages) != 2 || question.Messages[1].Request == nil {
		t.Fatal("request did not reach the assigned discussion")
	}
	q := question.Messages[1]
	answer := session.Action{Op: "approve", ID: q.ID, Author: "Jo", Body: "Checked", Revision: q.Request.Revision}
	replied := apply(answer)
	if len(replied.Messages) != 3 || replied.Messages[2].Response == nil || replied.Messages[2].Response.RequestID != q.ID {
		t.Fatal("response not attached to the requested message")
	}
	before := sidecar(t, s)
	if again := apply(answer); again.Messages[2].ID != replied.Messages[2].ID || sidecar(t, s) != before {
		t.Fatal("repeating the same answer published a new message")
	}
	stale := session.Action{Op: "unassign", ID: id, Guard: question.Controls[0].Guard}
	if _, err := session.Apply(t.Context(), server.URL, stale); !errors.Is(err, session.ErrStale) || sidecar(t, s) != before {
		t.Fatalf("client replaced the displayed guard: %v", err)
	}
	replacement := "Idea"
	proposal := apply(session.Action{Op: "suggest", ID: id, Author: "Jo", Replacement: &replacement}).Suggestions[0]
	r := httptest.NewRequest("GET", server.URL+"/api/document", nil)
	r.Header.Set("Doct-Reviewer", "Jo")
	w := request(t, s, r, 200)
	var doc struct {
		Summary       []session.ReviewSummary
		Notifications []session.ThreadNotifications
		Inbox         []string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Inbox) != 1 || doc.Inbox[0] != id || len(doc.Notifications) != 1 || doc.Notifications[0].ThreadID != id ||
		len(doc.Summary) != 1 || len(doc.Summary[0].Approvals) != 1 || doc.Summary[0].Approvals[0].RequestID != q.ID ||
		len(doc.Summary[0].Pending) != 1 || doc.Summary[0].Pending[0].SuggestionID != proposal.ID {
		t.Fatalf("incorrect current snapshot: %+v", doc)
	}
	if decision := apply(session.Action{Op: "reject", ID: proposal.ID}); decision.ID != id || decision.Suggestions[0].Status != "rejected" {
		t.Fatal("decision targeted the wrong discussion")
	}
	if apply(session.Action{Op: "unassign", ID: id}).Assignee != "" || getView(t, s).Markdown != source {
		t.Fatal("routing or review changed the source")
	}
}

func TestAgentDisclosureEndsOnRevocationOrReplacement(t *testing.T) {
	for _, reason := range []string{"policy", "review"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSite(t)
				thread := applyAs(t, s, "", getView(t, s), session.Action{Op: "comment", Quote: "Plan", Author: "Sam", Body: "@Bot review"}, 200)
				id := getView(t, s).DocumentID
				human, bot := rand.Text()+rand.Text(), rand.Text()+rand.Text()
				config := fmt.Sprintf(`{"users":[{"name":"Ray","role":"reader","token":%q}],"agents":[{"name":"Bot","token":%q,"grants":[{"document_id":%q,"role":"commenter"},{"document_id":"other","role":"proposer"}]}]}`, human, bot, id)
				startProtected(t, s, config)
				r := bearer(httptest.NewRequest("GET", s.origin+"/api/document", nil), bot)
				r.Header.Set("Doct-Reviewer", "Ray")
				var doc struct {
					session.View
					Inbox         []string
					Notifications []session.ThreadNotifications
				}
				if err := json.Unmarshal(request(t, s, r, 200).Body.Bytes(), &doc); err != nil {
					t.Fatal(err)
				}
				if !doc.Actor.Agent || doc.Actor.Role != "commenter" || len(doc.Inbox) != 1 || doc.Inbox[0] != thread.ID || len(doc.Notifications) != 1 {
					t.Fatal("reviewer header redirected authenticated agent activity")
				}
				stream := bearer(httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/api/events", nil), bot)
				var checkBrowser func()
				if reason == "policy" {
					cookie := login(t, s, human, nil)
					browser := httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/api/events", nil)
					browser.AddCookie(cookie)
					checkBrowser = eventClosure(t, s, browser)
				}
				checkAgent := eventClosure(t, s, stream)
				// Authenticate the POST now, then finish its body only after the
				// grant becomes invalid. All client-supplied guards still match.
				pending := bearer(post(s, ""), bot)
				body, writer := io.Pipe()
				defer body.Close()
				pending.Body = body
				result := httptest.NewRecorder()
				go s.ServeHTTP(result, pending)
				synctest.Wait()
				before := sidecar(t, s)
				if reason == "policy" {
					if err := os.Remove(s.access.policy.path); err != nil {
						t.Fatal(err)
					}
				} else {
					before = strings.Replace(before, id, "other", 1)
					if err := os.WriteFile(s.path+".doct.json", []byte(before), 0600); err != nil {
						t.Fatal(err)
					}
				}
				time.Sleep(time.Second)
				checkAgent()
				if checkBrowser != nil {
					checkBrowser()
				}
				fmt.Fprintf(writer, `{"op":"reply","id":%q,"body":"answer","instance":%q,"revision":%q}`, thread.ID, doc.Instance, doc.Revision)
				writer.Close()
				synctest.Wait()
				if result.Code != 401 || sidecar(t, s) != before {
					t.Fatalf("post crossed an authorization change: HTTP %d", result.Code)
				}
				for _, endpoint := range []string{"/api/document", "/api/events"} {
					denied := request(t, s, bearer(httptest.NewRequest("GET", s.origin+endpoint, nil), bot), 401)
					if strings.Contains(denied.Body.String(), thread.ID) || strings.Contains(denied.Body.String(), "Plan") {
						t.Fatal("unauthorized request disclosed the document")
					}
				}
			})
		})
	}
}

func eventClosure(t *testing.T, s *site, r *http.Request) func() {
	t.Helper()
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(w, r)
	}()
	synctest.Wait()
	first := w.Body.String()
	if !strings.HasPrefix(first, "data:") {
		t.Fatal("missing initial event")
	}
	return func() {
		t.Helper()
		synctest.Wait()
		select {
		case <-done:
			if w.Body.String() != first {
				t.Fatal("disclosed a change after losing access")
			}
		default:
			t.Fatal("stream stayed open after losing access")
		}
	}
}
