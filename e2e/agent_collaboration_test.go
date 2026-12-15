package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Shared public result shapes for the CLI and MCP clients.
type activityResult struct {
	Path, Revision string
	DocumentID     string `json:"document_id"`
	Summary        []reviewSummary
	Notifications  []threadNotifications
}

type reviewSummary struct {
	ThreadID                                   string `json:"thread_id"`
	Outstanding, Completions, Approvals, Stale []reviewItem
	Pending                                    []pendingItem
}

type reviewItem struct {
	RequestID                                string `json:"request_id"`
	ResponseID                               string `json:"response_id"`
	Revision, To, Author, Responder, Outcome string
	Agent                                    bool
}

type pendingItem struct {
	SuggestionID            string `json:"suggestion_id"`
	Revision, Author, Guard string
	Agent, Stale            bool
}

type threadNotifications struct {
	ThreadID string `json:"thread_id"`
	Items    []notification
}

type notification struct {
	Reason, Author, Outcome string
	MessageID               string `json:"message_id"`
	RequestID               string `json:"request_id"`
	Agent                   bool
}

func (d draft) summary(t *testing.T, target, id string) reviewSummary {
	t.Helper()
	got := decode[activityResult](t, d.ok(t, "summary", target, "--json"))
	if got.Path != target || got.DocumentID == "" || got.Revision == "" || len(got.Summary) != 1 || got.Summary[0].ThreadID != id {
		t.Fatalf("expected one summary for %s: %+v", id, got)
	}
	return got.Summary[0]
}

func (d draft) notifications(t *testing.T, target, name, id string) []notification {
	t.Helper()
	got := decode[activityResult](t, d.ok(t, "notifications", target, "--as", name, "--json"))
	if got.Path != target || got.DocumentID == "" || got.Revision == "" || got.Notifications == nil {
		t.Fatalf("invalid notifications for %s: %+v", name, got)
	}
	if len(got.Notifications) == 0 {
		return nil
	}
	if len(got.Notifications) != 1 || got.Notifications[0].ThreadID != id || len(got.Notifications[0].Items) == 0 {
		t.Fatalf("expected notifications only on %s: %+v", id, got)
	}
	return got.Notifications[0].Items
}

func TestReviewHandoff(t *testing.T) {
	const prefix = "# Café\r\n\r\nUse **one** queue. Keep "
	const passage, suffix = "**one**", " queue.  \r\nEnd"
	d := newDraft(t, prefix+passage+suffix)
	url := d.serve(t)
	for _, target := range []string{path, url} {
		s := decode[activityResult](t, d.ok(t, "summary", target, "--json"))
		n := decode[activityResult](t, d.ok(t, "notifications", target, "--as=sam", "--json"))
		if s.Summary == nil || n.Notifications == nil || s.DocumentID != "" || n.DocumentID != "" {
			t.Fatalf("invalid uninitialized projections: %+v, %+v", s, n)
		}
		d.reject(t, "request", target, "unknown", "--to=sam", "--body=Who?")
	}
	d.check(t, false)
	first := d.json(t, "comment", path, "--quote", passage, "--start", strconv.Itoa(len(prefix)), "--body=Check this", "--json")
	id, rev := first.Thread.ID, first.Revision
	assigned := decode[response](t, d.ok(t, "assign", url, id, "--to=sam", "--revision", rev, "--json")).Thread
	d.rejectUpdate(t, "request", url, id, "--to=sam", "--body=Who?", "--guard", first.Thread.control(t, id).Guard)
	before := decode[delta](t, d.ok(t, "changes", url, "--json"))
	const question = "Who owns the writes?"
	asked := d.json(t, "request", path, id, "--to=sam", "--body", question, "--revision", rev, "--guard", assigned.control(t, id).Guard, "--json").Thread
	if len(asked.Messages) != 2 {
		t.Fatalf("expected question after opener: %+v", asked)
	}
	q := asked.Messages[1]
	if q.ID == "" || q.Author != "Alex" || q.Agent || q.Body != question || q.Request == nil || q.Response != nil ||
		q.Request.To != "sam" || q.Request.Revision != rev || q.Request.Start != len(prefix) || q.Request.Quote != passage {
		t.Fatalf("wrong recipient or inspected occurrence: %+v", q)
	}
	if got := d.notifications(t, url, "sam", id); len(got) != 2 ||
		!slices.ContainsFunc(got, func(n notification) bool { return n.Reason == "assignment" }) ||
		!slices.ContainsFunc(got, func(n notification) bool { return n.Reason == "request" && n.MessageID == q.ID }) {
		t.Fatalf("expected distinct assignment and request: %+v", got)
	}
	d.ok(t, "unassign", url, id)
	if inbox := decode[response](t, d.ok(t, "inbox", url, "--as=sam", "--json")); len(inbox.Threads) != 0 {
		t.Fatalf("request was treated as assignment: %+v", inbox)
	}
	reply := d.json(t, "reply", path, id, "--author=sam", "--body=approved", "--json").Thread.Messages[2]
	d.ok(t, "resolve", url, id)
	if got := d.summary(t, path, id); len(got.Outstanding) != 1 || got.Outstanding[0].RequestID != q.ID || len(got.Approvals)+len(got.Completions) != 0 {
		t.Fatalf("resolution or prose answered the question: %+v", got)
	}
	d.rejectUpdate(t, "request", path, id, "--to=sam", "--body=Closed?")
	d.rejectUpdate(t, "approve", path, q.ID, "--author=sam", "--revision", rev, "--body=closed")
	d.ok(t, "reopen", path, id)
	for _, args := range [][]string{
		{"complete", path, q.ID, "--author=sam", "--body=missing revision"},
		{"approve", path, q.ID, "--author=Sam", "--revision", rev, "--body=wrong reviewer"},
		{"complete", url, reply.ID, "--author=sam", "--revision", rev, "--body=not a request"},
		{"approve", url, q.ID, "--author=sam", "--revision", rev, "--body=not current", "--guard", asked.control(t, id).Guard},
	} {
		d.rejectUpdate(t, args...)
	}
	const evidence = "  See worker.go:42\r\nOne writer per queue.  "
	answer := []string{"complete", url, q.ID, "--author=sam", "--revision", rev, "--body", evidence, "--json"}
	d.ok(t, answer...) // Simulate a lost acknowledgement. Reconnect using the saved cursor.
	_, next := d.stream(t, "watch", url, "--since", before.Cursor, "--json")
	catchup := decode[delta](t, next())
	if len(catchup.Sections) != 0 || len(catchup.Threads) != 1 || catchup.Threads[0].ID != id || len(catchup.Threads[0].Messages) != 4 {
		t.Fatalf("unexpected catch-up: %+v", catchup)
	}
	m := catchup.Threads[0].Messages[3]
	if m.ID == "" || m.Author != "sam" || m.Agent || m.Body != evidence || m.Request != nil || m.Response == nil || m.Response.RequestID != q.ID || m.Response.Outcome != "complete" {
		t.Fatalf("wrong response: %+v", m)
	}
	file := filepath.Join(d.dir, path+".doct.json")
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	again := decode[response](t, d.ok(t, answer...)).Thread
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(stamp) || len(again.Messages) != 4 || again.Messages[3].ID != m.ID {
		t.Fatalf("lost response retry rewrote the review: %+v (%v)", again, err)
	}
	if since := decode[delta](t, d.ok(t, "changes", url, "--since", catchup.Cursor, "--json")); len(since.Threads) != 0 || since.Cursor != catchup.Cursor {
		t.Fatalf("replayed a delivered change: %+v", since)
	}
	d.rejectUpdate(t, "approve", path, q.ID, "--author=sam", "--revision", rev, "--body", evidence)
	d.rejectUpdate(t, "complete", path, q.ID, "--author=sam", "--revision", rev, "--body=different")
	if got := d.notifications(t, path, "Alex", id); len(got) != 2 ||
		!slices.ContainsFunc(got, func(n notification) bool { return n.Reason == "reply" && n.MessageID == reply.ID }) ||
		!slices.ContainsFunc(got, func(n notification) bool {
			return n.Reason == "response" && n.MessageID == m.ID && n.RequestID == q.ID && n.Outcome == "complete"
		}) {
		t.Fatalf("missing reply or duplicate response: %+v", got)
	}
	second := decode[response](t, d.ok(t, "request", url, id, "--to=sam", "--body=OK to ship?", "--json")).Thread.Messages[4]
	s := decode[proposal](t, d.ok(t, "suggest", url, id, "--author=sam", "--with=", "--json")).Suggestion
	guard := d.detail(t, path, id).control(t, id).Guard
	approved := d.json(t, "approve", path, second.ID, "--revision", rev, "--author=sam", "--body=Verified tests", "--guard", guard, "--json").Thread
	got := d.summary(t, url, id)
	if approved.Status != "open" || len(got.Outstanding)+len(got.Stale) != 0 || len(got.Completions) != 1 || len(got.Approvals) != 1 ||
		got.Completions[0].ResponseID != m.ID || got.Approvals[0].RequestID != second.ID || got.Approvals[0].ResponseID != approved.Messages[5].ID ||
		len(got.Pending) != 1 || got.Pending[0].SuggestionID != s.ID || got.Pending[0].Stale {
		t.Fatalf("approval confused with completion or decision: %+v", got)
	}
	d.rejectUpdate(t, "accept", path, s.ID, "--guard", guard, "--revision", rev)
	current := approved.control(t, id).Guard
	d.rejectUpdate(t, "accept", url, s.ID, "--guard", current, "--revision", rev)
	d.ok(t, "accept", path, s.ID, "--guard", current, "--revision", rev)
	if text := d.ok(t, "read", url); text != prefix+suffix {
		t.Fatalf("expected deletion of only the second passage: %q", text)
	}
	if th := d.detail(t, url, id); len(th.Suggestions) != 1 || th.Suggestions[0].ID != s.ID || th.Suggestions[0].Status != "accepted" || len(th.Messages) != 6 {
		t.Fatalf("missing final decision or evidence: %+v", th)
	}
	final := d.contents(t, path+".doct.json")
	d.reject(t, "accept", path, s.ID)
	d.reject(t, "reject", path, s.ID)
	if d.contents(t, path+".doct.json") != final || d.contents(t, path) != prefix+suffix {
		t.Fatal("attempted second decision changed the review or source")
	}
	if got := d.summary(t, path, id); len(got.Stale) != 2 || len(got.Approvals)+len(got.Completions)+len(got.Pending) != 0 {
		t.Fatalf("previous outcomes still current: %+v", got)
	}
}

func TestReviewResponseRace(t *testing.T) {
	d := newDraft(t, "Check every worker.")
	th := d.json(t, "highlight", path, "--quote=worker", "--json").Thread
	request := d.json(t, "request", path, th.ID, "--to=sam", "--body=Verified?", "--json")
	q := request.Thread.Messages[0].ID
	url := d.serve(t)
	start := make(chan struct{})
	var writers sync.WaitGroup
	var outcomes [2]string
	for i, target := range []string{path, url} {
		op := "approve"
		if target == url {
			op = "complete"
		}
		writers.Go(func() {
			<-start
			out, stderr, err := d.run(t, op, target, q, "--author=sam", "--revision", request.Revision, "--body=Proof", "--json")
			if err == nil && stderr == "" && out != "" {
				outcomes[i] = op
			} else if err == nil || stderr == "" || out != "" {
				t.Errorf("unexpected %s result: %q, %q, %v", op, out, stderr, err)
			}
		})
	}
	close(start)
	writers.Wait()
	got := d.detail(t, path, th.ID)
	winners := slices.DeleteFunc(outcomes[:], func(outcome string) bool { return outcome == "" })
	if len(winners) != 1 || len(got.Messages) != 2 || got.Messages[1].Response == nil ||
		got.Messages[1].Response.RequestID != q || got.Messages[1].Response.Outcome != winners[0] {
		t.Fatalf("competing outcomes %v: %+v", outcomes, got.Messages)
	}
	d.check(t, true)
}

func TestReviewRequiresCurrentSelection(t *testing.T) {
	const line = "Use a queue for writes.\n"
	d := newDraft(t, line)
	first := d.json(t, "highlight", path, "--quote=queue", "--json")
	id := first.Thread.ID
	d.edit(t, "Introduction.\n"+line)
	moved := d.json(t, "request", path, id, "--to=sam", "--body=Verified?", "--json")
	q := moved.Thread.Messages[0]
	if q.Request == nil || q.Request.Revision != moved.Revision || q.Request.Start != strings.Index(d.source, "queue") {
		t.Fatalf("request used old anchor instead of current selection: %+v", q)
	}
	d.edit(t, d.source+"Unrelated change.\n")
	now := d.json(t, "thread", path, id, "--json")
	now.Thread.attached(t, q.Request.Start, "queue")
	for _, rev := range []string{moved.Revision, now.Revision} {
		d.rejectUpdate(t, "complete", path, q.ID, "--author=sam", "--body=Stale", "--revision", rev)
	}
	d.rejectUpdate(t, "request", path, id, "--to=sam", "--body=Stale?", "--revision", moved.Revision)
	d.rejectUpdate(t, "assign", path, id, "--to=sam", "--revision", moved.Revision)
	for _, src := range []string{line + line, "No match."} {
		d.edit(t, src)
		d.rejectUpdate(t, "request", path, id, "--to=sam", "--body=Unplaced?")
	}
}

func TestReviewPlacementAndVisibility(t *testing.T) {
	d := newDraft(t, "Use café and café.")
	first := d.json(t, "comment", path, "--quote=café", "--start=4", "--body=Ask @sam", "--json")
	id, rev := first.Thread.ID, first.Revision
	mid := first.Thread.Messages[0].ID
	th := d.json(t, "edit", path, mid, "--guard", first.Thread.control(t, mid).Guard, "--body=Ask @jo", "--json").Thread
	if len(d.notifications(t, path, "sam", id)) != 0 || len(d.notifications(t, path, "jo", id)) != 1 {
		t.Fatal("mention did not follow edit")
	}
	d.ok(t, "delete", path, mid, "--guard", th.control(t, mid).Guard)
	if len(d.notifications(t, path, "jo", id)) != 0 {
		t.Fatal("withdrawn mention remained visible")
	}
	const question, evidence = "Private question", "Private evidence"
	q := d.json(t, "request", path, id, "--to=sam", "--body", question, "--json").Thread.Messages[1]
	approved := d.json(t, "approve", path, q.ID, "--author=sam", "--revision", rev, "--body", evidence, "--json").Thread
	for _, m := range approved.Messages[1:] {
		c := approved.control(t, m.ID)
		if c.Manage || c.Undo != "" {
			t.Fatalf("editable evidence: %+v", c)
		}
		d.rejectUpdate(t, "edit", path, m.ID, "--guard", c.Guard, "--body=Rewritten")
		d.rejectUpdate(t, "delete", path, m.ID, "--guard", c.Guard)
	}
	pending := d.json(t, "request", path, id, "--to=jo", "--body=Second question", "--json").Thread.Messages[3]
	moved := d.json(t, "reattach", path, id, "--quote=café", "--start", strconv.Itoa(strings.LastIndex(d.source, "café")), "--json").Thread
	d.rejectUpdate(t, "complete", path, pending.ID, "--author=jo", "--revision", rev, "--body=Wrong copy")
	if got := d.summary(t, path, id); len(got.Stale) != 2 || len(got.Approvals)+len(got.Outstanding) != 0 {
		t.Fatalf("transferred evidence to another occurrence: %+v", got)
	}
	for i := range 2 {
		d.ok(t, "delete-thread", path, id, "--guard", moved.control(t, id).Guard)
		if got := decode[activityResult](t, d.ok(t, "summary", path, "--json")); len(got.Summary) != 0 || len(d.notifications(t, path, "sam", id)) != 0 {
			t.Fatalf("hidden discussion remained visible: %+v", got)
		}
		if i == 0 {
			moved = d.undo(t, path, d.json(t, "trash", path, "--json").recovery(t, id))
			if got := d.summary(t, path, id); len(got.Stale) != 2 || len(d.notifications(t, path, "sam", id)) != 1 || moved.Messages[2].Body != evidence {
				t.Fatalf("restoration lost evidence: %+v", got)
			}
		}
	}
	guard := d.previewPurge(t, id, "thread", question, evidence)
	d.ok(t, "purge", path, id, "--confirm", guard)
	exclude(t, d.contents(t, path+".doct.json"), question, evidence)
	d.check(t, true)
}
