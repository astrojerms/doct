//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func collaborationAction(r Result, op, id string) Action {
	return Action{Op: op, ID: id, Guard: r.Thread.Controls[0].Guard, Revision: r.Revision, ExpectedDocumentID: &r.DocumentID}
}

func contribute(t *testing.T, path string, a Action, access review.Access) Result {
	t.Helper()
	r, err := LocalApplyAs(path, a, access)
	if err != nil || r.Thread == nil {
		t.Fatalf("%s: missing updated thread or failed: %v", a.Op, err)
	}
	return r
}

func TestGuardedProposalDecision(t *testing.T) {
	const prefix = "café\r\n"
	path := localDocument(t, prefix+"café")
	start := len(prefix)
	local := review.Access{}
	r := contribute(t, path, Action{Op: "comment", Author: "lee", Quote: "café", Start: &start, Body: "Which one?"}, local)
	agent := review.Access{Agent: true, Role: "proposer", Name: "jo", DocumentID: r.DocumentID}
	suggest := collaborationAction(r, "suggest", r.Thread.ID)
	if _, err := LocalApplyAs(path, suggest, agent); !errors.Is(err, ErrInvalid) {
		t.Fatalf("omitted replacement proposed a deletion: %v", err)
	}
	empty := ""
	suggest.Author, suggest.Replacement = "forged", &empty
	r = contribute(t, path, suggest, agent)
	proposal := r.Thread.Suggestions[0]
	if !proposal.Agent || proposal.Author != agent.Name || proposal.Anchor.Start != start || proposal.Replacement != "" {
		t.Fatalf("wrong proposal: %+v", proposal)
	}
	accept := collaborationAction(r, "accept", proposal.ID)
	for _, denied := range []review.Access{
		{Role: "open", SourceWrite: true}, {Role: "editor", Name: "lee"}, {Role: "editor", SourceWrite: true},
		{Role: "commenter", Name: "lee", SourceWrite: true}, {Role: "editor", Name: "lee", Agent: true, SourceWrite: true, DocumentID: r.DocumentID}, agent,
	} {
		if _, err := LocalApplyAs(path, accept, denied); !errors.Is(err, ErrDenied) {
			t.Fatalf("%+v could accept: %v", denied, err)
		}
	}
	editor := review.Access{Name: "lee", Role: "editor", SourceWrite: true}
	assign := collaborationAction(r, "assign", r.Thread.ID)
	assign.Assignee = "jo"
	r = contribute(t, path, assign, editor)
	if _, err := LocalApplyAs(path, accept, editor); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted after unrelated discussion change: %v", err)
	}
	accept = collaborationAction(r, "accept", proposal.ID)
	doc, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	// Same review, thread, source, ID and range but a different diff.
	if err := review.Update(doc, func(f *review.File) error {
		f.Threads[0].Suggestions[0].Replacement = "tea"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApplyAs(path, accept, editor); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted a substituted diff: %v", err)
	}
	v, err := LocalViewAs(path, editor)
	if err != nil || v.Markdown != prefix+"café" || v.Threads[0].Suggestions[0].Status != "pending" {
		t.Fatalf("stale decision changed the document: %v", err)
	}
	accept.Guard = v.Threads[0].Controls[0].Guard
	revoked := editor
	// Expire between the locked inspection and commit, not on initial access.
	active := true
	revoked.Active = func() bool {
		ok := active
		active = false
		return ok
	}
	if _, err := LocalApplyAs(path, accept, revoked); !errors.Is(err, ErrAccess) {
		t.Fatalf("committed after losing authority: %v", err)
	}
	if _, err := os.Stat(path + ".doct.txn"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("revocation left a recovery marker: %v", err)
	}
	r = contribute(t, path, accept, editor)
	v, err = LocalViewAs(path, editor)
	if err != nil || v.Markdown != prefix+"tea" || r.Revision != v.Revision || r.Thread.Location.State != "detached" ||
		r.Thread.Controls[0].Guard != v.Threads[0].Controls[0].Guard || r.Thread.Suggestions[0].Status != "accepted" {
		t.Fatalf("accept did not return the published snapshot: %+v, %v", r, err)
	}
}

func TestConcurrentOutcomesAndExplicitRetry(t *testing.T) {
	path := localDocument(t, "Use a journal.")
	r := contribute(t, path, Action{Op: "highlight", Author: "lee", Quote: "journal"}, review.Access{})
	q := collaborationAction(r, "request", r.Thread.ID)
	q.Assignee, q.Body, q.Author = "jo", "Why?", "forged"
	r = contribute(t, path, q, review.Access{Name: "lee", Role: "editor"})
	request := r.Thread.Messages[0]
	if request.Author != "lee" || request.Request == nil || request.Request.To != "jo" || request.Request.Revision != r.Revision {
		t.Fatalf("request identity or revision changed: %+v", request)
	}
	agent := review.Access{Agent: true, Name: "jo", Role: "commenter", DocumentID: r.DocumentID}
	a := Action{ID: request.ID, Author: "forged", Body: "Survives a crash", Revision: r.Revision}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, op := range []string{"complete", "approve"} {
		go func(a Action) {
			<-start
			a.Op = op
			_, err := LocalApplyAs(path, a, agent)
			results <- err
		}(a)
	}
	close(start)
	first, second := <-results, <-results
	if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), ErrStale) {
		t.Fatalf("expected one winning outcome, got %v, %v", first, second)
	}
	// A retry after an unrelated reply must find the answer by request ID,
	// not mistake the new last message for a response.
	r = contribute(t, path, Action{Op: "reply", ID: r.Thread.ID, Body: "Noted", Author: "lee"}, review.Access{})
	if len(r.Thread.Messages) != 3 || r.Thread.Status != "open" || r.Thread.Assignee != "" {
		t.Fatalf("unexpected discussion after response: %+v", r.Thread)
	}
	answer := r.Thread.Messages[1]
	if !answer.Agent || answer.Author != agent.Name || answer.Response == nil || answer.Response.RequestID != request.ID {
		t.Fatalf("wrong evidence identity: %+v", answer)
	}
	a.Op, a.Guard = answer.Response.Outcome, r.Thread.Controls[0].Guard
	before, err := os.Stat(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	retry := contribute(t, path, a, agent)
	if len(retry.Thread.Messages) != 3 || retry.Thread.Messages[1].ID != answer.ID || retry.Thread.Controls[0].Guard != a.Guard {
		t.Fatalf("retry lost or duplicated the answer: %+v", retry.Thread)
	}
	a.Author = agent.Name
	if _, err := LocalApply(path, a); err == nil {
		t.Fatal("matching human label claimed the agent's response")
	}
	a.Body += "."
	if _, err := LocalApplyAs(path, a, agent); !errors.Is(err, ErrStale) {
		t.Fatalf("conflicting evidence: %v", err)
	}
	after, err := os.Stat(path + ".doct.json")
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("retry replaced the review: %v", err)
	}
	if source, err := os.ReadFile(path); err != nil || string(source) != "Use a journal." {
		t.Fatalf("answer edited the document: %q, %v", source, err)
	}
}

func TestScopedContributionsAndMovedRequest(t *testing.T) {
	path := localDocument(t, "same same")
	agent := review.Access{Role: "proposer", Agent: true, Name: "jo", DocumentID: "other"}
	first := 0
	comment := Action{Op: "comment", Quote: "same", Start: &first, Body: "Check this", Author: "fake"}
	denyScope := func() {
		t.Helper()
		if v, err := LocalViewAs(path, agent); !errors.Is(err, ErrAccess) || v.Markdown != "" {
			t.Fatalf("read outside scope: %v", err)
		}
		if _, err := LocalApplyAs(path, comment, agent); !errors.Is(err, ErrAccess) {
			t.Fatalf("wrote outside scope: %v", err)
		}
	}
	denyScope()
	initialized, err := LocalApply(path, Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	denyScope()
	agent.DocumentID = initialized.DocumentID
	r := contribute(t, path, comment, agent)
	if !r.Thread.Messages[0].Agent || r.Thread.Author != "jo" || r.Thread.Controls[1].Manage {
		t.Fatalf("incorrect attribution or management authority: %+v", r.Thread)
	}
	q := collaborationAction(r, "request", r.Thread.ID)
	q.Author, q.Assignee, q.Body = "lee", "jo", "Checked?"
	r = contribute(t, path, q, review.Access{})
	a := collaborationAction(r, "approve", r.Thread.Messages[1].ID)
	a.Body = "Checked first copy"
	other := agent
	other.Name = "Jo"
	if _, err := LocalApplyAs(path, a, other); !errors.Is(err, ErrDenied) {
		t.Fatalf("respondent mismatch: %v", err)
	}
	second := len("same ")
	r = contribute(t, path, Action{Op: "reattach", ID: r.Thread.ID, Quote: "same", Start: &second}, review.Access{})
	a.Guard = r.Thread.Controls[0].Guard
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApplyAs(path, a, agent); !errors.Is(err, ErrStale) {
		t.Fatalf("approved a different occurrence: %v", err)
	}
	a.Revision = ""
	if _, err := LocalApplyAs(path, a, agent); !errors.Is(err, ErrInvalid) {
		t.Fatalf("approved without a reviewed revision: %v", err)
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed response changed review: %v", err)
	}
}
