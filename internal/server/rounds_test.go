//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func TestAddressWireGuardsAndEvidence(t *testing.T) {
	s := newSite(t)
	thread := applyAs(t, s, "", getView(t, s), session.Action{Op: "comment", Quote: "Plan", Author: "Lee", Body: "Clarify"}, 200)
	v := getView(t, s)
	replacement := "Plan v2"
	thread = applyAs(t, s, "", v, session.Action{
		Op: "suggest", ID: thread.ID, Guard: thread.Controls[0].Guard, ExpectedDocumentID: &v.DocumentID,
		Author: "Bot", Replacement: &replacement,
	}, 200)
	v = getView(t, s)
	feedback, proposal := thread.Messages[0].ID, thread.Suggestions[0].ID
	fields := map[string]any{
		"op": "address", "id": thread.ID, "message_id": feedback, "suggestion_id": proposal, "body": "Proposed a fix",
		"author": "Bot", "instance": v.Instance, "revision": v.Revision, "expected_document_id": v.DocumentID,
		"guard": v.Threads[0].Controls[0].Guard,
	}
	submit := func(status int) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return request(t, s, post(s, string(data)), status)
	}
	before := sidecar(t, s)
	for _, key := range []string{"id", "message_id", "author", "body", "revision", "expected_document_id", "guard"} {
		old := fields[key]
		delete(fields, key)
		submit(400)
		fields[key] = old
	}
	// A link is either a proposal or a range, never both or half a range.
	fields["start"], fields["end"] = 0, 4
	submit(400)
	fields["suggestion_id"] = ""
	submit(400)
	delete(fields, "start")
	delete(fields, "end")
	submit(400)
	delete(fields, "suggestion_id")
	for _, key := range []string{"start", "end"} {
		fields[key] = 0
		submit(400)
		delete(fields, key)
	}
	fields["suggestion_id"] = proposal
	for _, key := range []string{"quote", "assignee", "replacement", "undo", "target"} {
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
	// Evidence must name an earlier message in the same thread.
	fields["message_id"] = "missing"
	submit(400)
	fields["message_id"] = feedback
	if sidecar(t, s) != before {
		t.Fatal("invalid address changed the review")
	}
	var result session.Result
	if err := json.Unmarshal(submit(200).Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	after := getView(t, s)
	addressed := after.Threads[0]
	evidence := addressed.Messages[len(addressed.Messages)-1]
	if after.Markdown != source || addressed.Status != "open" || addressed.Assignee != "" ||
		addressed.Suggestions[0].Status != "pending" || evidence.Address == nil ||
		evidence.Address.MessageID != feedback || evidence.Address.SuggestionID != proposal ||
		evidence.Address.Revision != v.Revision || evidence.Body != "Proposed a fix" {
		t.Fatalf("address changed more than its evidence: %+v", addressed)
	}
	if addressed.AddressState[evidence.ID] != "current" ||
		!containsString(addressed.AddressedBy[feedback], evidence.ID) || !containsString(addressed.AddressedBy[proposal], evidence.ID) {
		t.Fatalf("evidence is not navigable both ways: %+v %+v", addressed.AddressState, addressed.AddressedBy)
	}
	// Only the guard changed. A replay of the inspected state is stale.
	submit(409)

	// A range on the current revision is the other kind of link.
	delete(fields, "suggestion_id")
	fields["start"], fields["end"] = 2, 6
	fields["guard"] = after.Threads[0].Controls[0].Guard
	submit(200)
	if got := getView(t, s); got.Markdown != source || got.Threads[0].Status != "open" {
		t.Fatal("range evidence changed source or resolved the thread")
	}
}

func TestRemoteArtifactAddress(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	s := newSite(t)
	if err := os.WriteFile(s.path, []byte(source+"\n\n```mermaid\nflowchart LR\nA --> B\n```\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(s)
	s.host = server.Listener.Addr().String()
	s.origin = "http://" + s.host
	server.Start()
	defer server.Close()

	v, err := session.Read(t.Context(), server.URL)
	if err != nil || len(v.Artifacts) != 1 {
		t.Fatalf("missing artifact: %v", err)
	}
	comment, err := session.Apply(t.Context(), server.URL, session.Action{
		Op: "comment", Target: v.Artifacts[0].Target, Author: "Lee", Body: "Check",
		Instance: v.Instance, Revision: v.Revision, ExpectedDocumentID: &v.DocumentID,
	})
	if err != nil {
		t.Fatal(err)
	}
	message := comment.Thread.Messages[0].ID
	start, end := 0, 1
	result, err := session.Apply(t.Context(), server.URL, session.Action{
		Op: "address", ID: comment.Thread.ID, MessageID: message, Author: "Jo", Body: "Checked", Start: &start, End: &end,
		Guard: comment.Thread.Controls[0].Guard, Instance: v.Instance, Revision: v.Revision, ExpectedDocumentID: &comment.DocumentID,
	})
	if err != nil {
		t.Errorf("address receipt: %v", err)
	}
	after, err := session.Read(t.Context(), server.URL)
	if err != nil || len(after.Threads) != 1 || len(after.Threads[0].Messages) != 2 {
		t.Fatalf("snapshot after address: %v", err)
	}
	id := after.Threads[0].Messages[1].ID
	if result.Thread == nil || result.Thread.AddressState[id] != "current" || after.Threads[0].AddressState[id] != "current" ||
		!containsString(after.Threads[0].AddressedBy[message], id) || after.Threads[0].Target != comment.Thread.Target {
		t.Fatal("receipt and refreshed discussion disagree on the addressed artifact")
	}
}

func TestAddressOnlyForCommenters(t *testing.T) {
	s, users := sharedSite(t)
	v := snapshot(t, s, users.editor, nil)
	thread := applyAs(t, s, users.editor, v, session.Action{Op: "comment", Quote: "Plan", Body: "Clarify", ExpectedDocumentID: &v.DocumentID}, 200)
	v = snapshot(t, s, users.editor, nil)
	address := session.Action{
		Op: "address", ID: thread.ID, MessageID: thread.Messages[0].ID, Body: "Done",
		Guard: v.Threads[0].Controls[0].Guard, ExpectedDocumentID: &v.DocumentID,
	}
	before := sidecar(t, s)
	applyAs(t, s, users.reader, v, address, 403)
	if sidecar(t, s) != before {
		t.Fatal("a reader posted evidence")
	}
	// Instances and guards belong to each principal's own view.
	v = snapshot(t, s, users.commenter, nil)
	address.Guard = v.Threads[0].Controls[0].Guard
	evidence := applyAs(t, s, users.commenter, v, address, 200)
	if m := evidence.Messages[len(evidence.Messages)-1]; m.Author != "Céline" || m.Address == nil {
		t.Fatalf("evidence not attributed to the verified actor: %+v", m)
	}
}

func TestSnapshotsCarryWorkWithoutPasses(t *testing.T) {
	s := newSite(t)
	checkLegacy := func(work ...string) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.Header.Set("Doct-View", "source")
		for _, value := range work {
			r.Header.Add("Doct-Work", value)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(request(t, s, r, 200).Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if doc["work"] != nil || doc["headings"] != nil {
			t.Errorf("source schema expanded without opt-in: Doct-Work %q", work)
		}
	}
	checkLegacy()
	checkLegacy("0")
	checkLegacy("1", "1")
	checkLegacy("1, 2")
	for _, header := range []string{"", "source"} {
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		if header != "" {
			r.Header.Set("Doct-View", header)
			r.Header.Set("Doct-Work", "1")
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(request(t, s, r, 200).Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if (header == "") != (doc["headings"] != nil) {
			t.Fatalf("%q view: unexpected headings %s", header, doc["headings"])
		}
		if string(doc["work"]) != "[]" {
			t.Fatalf("%q view of an empty review: work = %s", header, doc["work"])
		}
	}
	thread := applyAs(t, s, "", getView(t, s), session.Action{Op: "comment", Quote: "Plan", Author: "Lee", Body: "Clarify"}, 200)
	checkLegacy()
	for _, header := range []string{"", "source"} {
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		if header != "" {
			r.Header.Set("Doct-View", header)
			r.Header.Set("Doct-Work", "1")
		}
		body := request(t, s, r, 200).Body.Bytes()
		var doc struct {
			Work    []session.WorkGroup `json:"work"`
			Summary json.RawMessage     `json:"summary"`
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc.Work) != 1 || doc.Work[0].ThreadID != thread.ID || len(doc.Work[0].Kinds) == 0 ||
			doc.Work[0].Kinds[0] != "needs_response" || (header == "") != (doc.Summary != nil) {
			t.Fatalf("%q view: unexpected work %+v", header, doc.Work)
		}
		// No pass, baseline, history or earlier source reaches the snapshot.
		for _, leak := range []string{`"pass"`, `"baseline"`, `"rounds"`, `"history"`, `"entry_id"`} {
			if strings.Contains(string(body), leak) {
				t.Fatalf("%q view exposes %s", header, leak)
			}
		}
	}
	// No listener route offers history, passes or round reports.
	for _, route := range []string{"/api/round", "/api/rounds", "/api/pass", "/api/passes", "/api/history", "/api/compare"} {
		request(t, s, httptest.NewRequest("GET", s.origin+route, nil), 404)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
