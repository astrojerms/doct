package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func TestRequestLocksCurrentSelection(t *testing.T) {
	for _, version := range []int{1, 2} {
		f := NewFile()
		original := modelSelection(t, "café")
		th, err := f.Add(original, "Ada", "original")
		if err != nil {
			t.Fatal(err)
		}
		if version == 2 {
			localChange(t, &f, "edit", f.Controls(th, Access{})[1], "edited")
		}
		if err := th.Assign("other"); err != nil {
			t.Fatal(err)
		}
		if err := th.Reply("Lee", "@sam please review"); err != nil {
			t.Fatal(err)
		}
		doc := document.Snapshot{Markdown: []byte("é\r\nReview café here.")}
		selection, err := th.Selection(doc.Markdown, doc.Revision())
		if err != nil || selection.Start != len("é\r\nReview ") || selection.Revision != doc.Revision() {
			t.Fatalf("relocated selection: %+v, %v", selection, err)
		}
		proposal, err := th.Suggest(selection, "Ada", "coffee")
		if err != nil {
			t.Fatal(err)
		}
		before := reloadDiscussion(t, f)
		if before.Version != version {
			t.Fatalf("ordinary writes changed v%d to v%d", version, before.Version)
		}
		for _, source := range []string{"removed", "café café"} {
			if _, err := th.Selection([]byte(source), digest([]byte(source))); err == nil {
				t.Fatalf("selected an uncertain target in %q", source)
			}
		}
		for _, bad := range []struct{ to, body string }{{"@sam", "why?"}, {"sam", " \n"}} {
			if _, err := f.Request(th, selection, "Ada", bad.to, bad.body); err == nil {
				t.Fatalf("accepted invalid request: %+v", bad)
			}
		}
		th.SetResolved(true)
		if _, err := f.Request(th, selection, "Ada", "sam", "why?"); err == nil {
			t.Fatal("requested review on a resolved discussion")
		}
		th.SetResolved(false)
		if !reflect.DeepEqual(before, f) {
			t.Fatal("failed request changed review")
		}
		guard := f.Project(Access{}).ThreadGuard(th)
		q, err := f.Request(th, selection, "Ada", "sam", "why?")
		if err != nil {
			t.Fatal(err)
		}
		f = reloadDiscussion(t, f)
		th, msg, err := f.FindRequest(q.ID)
		if err != nil || f.Version != 3 || before.DocumentID != f.DocumentID || !reflect.DeepEqual(before.History, f.History) ||
			!reflect.DeepEqual(msg, q) || *msg.Request != (ReviewRequest{"sam", doc.Revision(), selection.Start, "café"}) ||
			th.Anchor != original || th.Status != "open" || th.Assignee != "other" || th.Suggestions[0] != *proposal ||
			!reflect.DeepEqual(th.Messages[:2], before.Threads[0].Messages) || guard == f.Project(Access{}).ThreadGuard(th) {
			t.Fatalf("request changed previous review or lost exact target: %+v, %v", f, err)
		}
		loc := original.Locate(doc.Markdown, doc.Revision())
		if _, added, err := f.Respond(th, q.ID, "sam", "complete", "done", false, doc.Revision(), loc); err != nil || !added {
			t.Fatalf("answer at relocated target: %v", err)
		}
	}
}

func TestResponseIdentityPlacementAndRetry(t *testing.T) {
	f := NewFile()
	doc := document.Snapshot{Markdown: []byte("é\r\né")}
	rev, start := doc.Revision(), len("é\r\n")
	a, err := anchor.Select(doc.Markdown, rev, "é", &start)
	if err != nil {
		t.Fatal(err)
	}
	th, err := f.Add(a, "Ada", "original")
	if err != nil {
		t.Fatal(err)
	}
	q, err := f.Request(th, a, "Ada", "sam", "evidence?")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Request(th, a, "Ada", "sam", "evidence?")
	if err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("sam", "approved"); err != nil {
		t.Fatal(err)
	}
	loc := a.Locate(doc.Markdown, rev)
	before := storedDiscussion(t, f)
	for _, bad := range []struct{ id, name, outcome, body, revision string }{
		{th.Messages[0].ID, "sam", "approve", "proof", rev},
		{q.ID, "Sam", "approve", "proof", rev},
		{q.ID, "sam", "approved", "proof", rev},
		{q.ID, "sam", "approve", "\r\n", rev},
		{q.ID, "sam", "approve", "proof", ""},
		{q.ID, "sam", "approve", "proof", digest([]byte("changed"))},
	} {
		if _, _, err := f.Respond(th, bad.id, bad.name, bad.outcome, bad.body, false, bad.revision, loc); err == nil {
			t.Fatalf("accepted invalid response: %+v", bad)
		}
	}
	answer := func() (*Message, bool, error) {
		return f.Respond(th, q.ID, "sam", "approve", "proof", true, rev, th.Anchor.Locate(doc.Markdown, rev))
	}
	th.SetResolved(true)
	if _, _, err := answer(); err == nil {
		t.Fatal("answered a resolved discussion")
	}
	th.SetResolved(false)
	if !bytes.Equal(before, storedDiscussion(t, f)) {
		t.Fatal("failed response changed review")
	}
	first := a
	first.Start = 0
	if err := f.Reattach(th, first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := answer(); !errors.Is(err, ErrStale) {
		t.Fatalf("transferred answer to another copy: %v", err)
	}
	if err := f.Reattach(th, a); err != nil {
		t.Fatal(err)
	}
	m, added, err := answer()
	if err != nil || !added || !m.Agent || m.Body != "proof" || *m.Response != (ReviewResponse{q.ID, "approve"}) {
		t.Fatalf("missing approval: %+v, %v", m, err)
	}
	if _, added, err := f.Respond(th, second.ID, "sam", "complete", "proof", false, rev, loc); err != nil || !added {
		t.Fatalf("independent response: %v", err)
	}
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	before = storedDiscussion(t, f)
	if prior, added, err := answer(); err != nil || added || prior.ID != m.ID {
		t.Fatalf("retry did not identify prior answer: %+v, %v", prior, err)
	}
	for _, conflict := range []struct {
		outcome, body string
		agent         bool
	}{{"complete", "proof", true}, {"approve", "proof ", true}, {"approve", "proof", false}} {
		if _, _, err := f.Respond(th, q.ID, "sam", conflict.outcome, conflict.body, conflict.agent, rev, loc); !errors.Is(err, ErrStale) {
			t.Fatalf("did not refuse competing response: %+v, %v", conflict, err)
		}
	}
	if len(th.Messages) != 6 || th.Status != "open" || th.Assignee != "" || !bytes.Equal(before, storedDiscussion(t, f)) {
		t.Fatal("retry changed discussion")
	}
}

func answeredReview(t *testing.T) File {
	t.Helper()
	f := managementFixture(t)
	th := &f.Threads[0]
	q, err := f.Request(th, th.Anchor, "Ada", "agent.sam", "private question")
	if err != nil {
		t.Fatal(err)
	}
	loc := th.Anchor.Locate([]byte("Review private passage here."), th.Anchor.Revision)
	if _, _, err := f.Respond(th, q.ID, "agent.sam", "complete", "private evidence", true, th.Anchor.Revision, loc); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestStrictReviewMessages(t *testing.T) {
	f := answeredReview(t)
	for name, corrupt := range map[string]func([]Message){
		"combined":        func(m []Message) { m[2].Response = m[3].Response },
		"agent request":   func(m []Message) { m[2].Agent = true },
		"recipient":       func(m []Message) { m[2].Request.To = "@wrong" },
		"digest":          func(m []Message) { m[2].Request.Revision = "bad" },
		"negative offset": func(m []Message) { m[2].Request.Start = -1 },
		"overflow":        func(m []Message) { m[2].Request.Start = math.MaxInt },
		"quote":           func(m []Message) { m[2].Request.Quote = "" },
		"wrong author":    func(m []Message) { m[3].Author = "Agent.sam" },
		"blank question":  func(m []Message) { m[2].Body = "\t" },
		"no evidence":     func(m []Message) { m[3].Body = "" },
		"ordinary reply":  func(m []Message) { m[3].Response.RequestID = m[0].ID },
		"unknown":         func(m []Message) { m[3].Response.RequestID = "missing" },
		"outcome":         func(m []Message) { m[3].Response.Outcome = "approved" },
		"later request":   func(m []Message) { m[2], m[3] = m[3], m[2] },
		"second answer": func(m []Message) {
			m[1].Author, m[1].Response = m[3].Author, m[3].Response
			m[1], m[2] = m[2], m[1]
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			corrupt(bad.Threads[0].Messages)
			if bad.Validate() == nil {
				t.Fatal("accepted corrupt review message")
			}
		})
	}
	bad := reloadDiscussion(t, f)
	other, err := bad.Add(modelSelection(t, "other"), "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	other.Messages = bad.Threads[0].Messages[3:]
	bad.Threads[0].Messages = bad.Threads[0].Messages[:3]
	if bad.Validate() == nil {
		t.Fatal("accepted cross-thread response")
	}
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range [][2]string{
		{`"version":3`, `"version":1`},
		{`"agent":true`, `"agent":false`},
		{`"agent":true`, `"agent":null`},
		{`"request":{`, `"request":{"private_key":"sensitive-token",`},
		{`"outcome":`, `"outcome":"approve","outcome":`},
		{`"start":7,`, ``},
	} {
		// Remove only the last start: a missing request offset must not imply byte zero.
		pos := bytes.LastIndex(data, []byte(replacement[0]))
		if pos < 0 {
			t.Fatalf("missing fixture field %q", replacement[0])
		}
		corrupt := string(data[:pos]) + replacement[1] + string(data[pos+len(replacement[0]):])
		if _, err := DecodeShared([]byte(corrupt)); err == nil || strings.Contains(err.Error(), "sensitive-token") {
			t.Fatalf("accepted or exposed invalid review after %q: %v", replacement[0], err)
		}
	}
}
