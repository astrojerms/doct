package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Decode as a CLI consumer, independent of the implementation's Go types.
type response struct {
	Path, Revision string
	DocumentID     string `json:"document_id"`
	Thread         thread
	Threads        []thread
	Trash          []control
	Link, Instance string
}

type thread struct {
	ID, Author, Status string
	OriginalQuote      string `json:"original_quote"`
	Anchor             struct{ Quote string }
	Location           struct {
		State      string
		Start, End *int
	}
	Messages      []message
	Controls      []control
	Unhighlighted bool
}

type control struct {
	ID, Guard, Undo string
	Manage, Purge   bool
}

type message struct {
	ID, Author, Body string
	CreatedAt        time.Time `json:"created_at"`
	EditedAt         time.Time `json:"edited_at"`
	EditedBy         string    `json:"edited_by"`
	Deleted, Agent   bool
	Request          *struct {
		To, Quote, Revision string
		Start               int
	}
	Response *struct {
		RequestID string `json:"request_id"`
		Outcome   string
	}
}

func (d draft) json(t *testing.T, args ...string) response {
	t.Helper()
	out := d.ok(t, args...)
	var got response
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Path != path || got.Revision == "" {
		t.Fatalf("doct %q: invalid response %q (%v)", args, out, err)
	}
	return got
}

func (th thread) attached(t *testing.T, start int, quote string) {
	t.Helper()
	l := th.Location
	if th.Anchor.Quote != quote || l.State != "attached" || l.Start == nil || *l.Start != start || l.End == nil || *l.End != start+len(quote) {
		t.Fatalf("want %q attached at byte %d, got %+v", quote, start, th)
	}
}

func (th thread) unplaced(t *testing.T, state string) {
	t.Helper()
	l := th.Location
	if l.State != state || l.Start != nil || l.End != nil {
		t.Fatalf("want %s without coordinates, got %+v", state, th)
	}
}

func contains(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(out, part) {
			t.Errorf("missing %q in %q", part, out)
		}
	}
}

func TestReview(t *testing.T) {
	const quote = "**one database**"
	d := newDraft(t, "# Café\r\n\r\nUse "+quote+" per worker.\r\nBack up nightly.")
	rev := d.json(t, "read", "--json", path).Revision
	empty := d.json(t, "threads", path, "--json")
	if empty.Revision != rev || empty.DocumentID != "" || empty.Threads == nil || len(empty.Threads) != 0 {
		t.Fatalf("unexpected uninitialized review: %+v", empty)
	}
	d.check(t, false)
	id := d.json(t, "init", path, "--revision", rev, "--json").DocumentID
	if id == "" {
		t.Fatal("init returned no document ID")
	}
	d.check(t, true)
	h := d.json(t, "highlight", path, "--quote", quote, "--revision", rev, "--json").Thread
	h.attached(t, strings.Index(d.source, quote), quote)
	if h.ID == "" || h.Author != "Alex" || h.Status != "open" || h.Messages == nil || len(h.Messages) != 0 {
		t.Fatalf("unexpected highlight: %+v", h)
	}
	const question = "Who coordinates writes?"
	const answer = "  Each worker owns its connection.\nSee section 2.  "
	d.ok(t, "reply", path, h.ID, "--body", question, "--author", "Sam")
	reply := d.json(t, "reply", path, h.ID, "--body", answer, "--json").Thread
	m := reply.Messages
	if len(m) != 2 || m[0].Author != "Sam" || m[0].Body != question || m[1].Author != "Alex" || m[1].Body != answer ||
		m[0].ID == "" || m[1].ID == "" || m[0].ID == m[1].ID || m[0].CreatedAt.IsZero() || m[1].CreatedAt.IsZero() {
		t.Fatalf("unexpected conversation: %+v", m)
	}
	contains(t, d.ok(t, "thread", path, h.ID), h.ID, quote, "open", "attached", "Sam", question, "Alex", "Each worker owns")
	const note = "Why not hourly?\x1b[2J"
	c := d.json(t, "comment", path, "--quote", "nightly", "--body", note, "--author", "Jo", "--json").Thread
	if c.ID == "" || c.ID == h.ID || c.Status != "open" || len(c.Messages) != 1 || c.Messages[0].Body != note || c.Messages[0].Author != "Jo" {
		t.Fatalf("unexpected comment: %+v", c)
	}
	out := d.ok(t, "thread", path, c.ID)
	contains(t, out, "Why not hourly?")
	if strings.Contains(out, "\x1b") {
		t.Fatalf("terminal escape in human output: %q", out)
	}
	if again := d.json(t, "init", path, "--json"); again.DocumentID != id {
		t.Fatalf("init replaced document ID: %+v", again)
	}
	d.ok(t, "resolve", path, h.ID)
	d.ok(t, "resolve", path, h.ID)
	d.rejectUpdate(t, "reply", path, h.ID, "--body", "too late", "--json")
	all := d.json(t, "threads", path, "--json")
	if all.DocumentID != id || all.Revision != rev || len(all.Threads) != 2 || all.Threads[0].ID != h.ID || all.Threads[1].ID != c.ID {
		t.Fatalf("unexpected persisted review: %+v", all)
	}
	for flag, want := range map[string]string{"--open": c.ID, "--resolved": h.ID} {
		list := d.json(t, "threads", path, flag, "--json").Threads
		if len(list) != 1 || list[0].ID != want || list[0].Status != strings.TrimPrefix(flag, "--") {
			t.Fatalf("threads %s: %+v", flag, list)
		}
	}
	d.ok(t, "reopen", path, h.ID)
	d.ok(t, "reopen", path, h.ID)
	d.ok(t, "reply", path, h.ID, "--body", "Thanks!")
	got := d.json(t, "thread", path, h.ID, "--json").Thread
	if got.Status != "open" || len(got.Messages) != 3 || !slices.Equal(got.Messages[:2], m) || got.Messages[2].Body != "Thanks!" {
		t.Fatalf("unexpected reopened discussion: %+v", got)
	}
	d.check(t, true)
}

// A rejected mutation must leave even unparseable review data byte-for-byte intact.
func (d draft) rejectUpdate(t *testing.T, args ...string) {
	t.Helper()
	file := filepath.Join(d.dir, path+".doct.json")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	d.reject(t, args...)
	if after, err := os.ReadFile(file); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("doct %q changed the review on failure (read error: %v)", args, err)
	}
	d.check(t, true)
}

func TestReviewAcrossEdits(t *testing.T) {
	const line = "Use a queue for writes.\n"
	const repeated = "Retry on timeout.\n"
	d := newDraft(t, line+repeated+repeated)
	first, second := strconv.Itoa(len(line)), strconv.Itoa(len(line)+len(repeated))
	contains(t, d.reject(t, "highlight", path, "--quote", "Retry", "--json"), first, second)
	d.check(t, false)
	comment := d.json(t, "comment", path, "--quote", "Retry", "--start", first, "--body", "How often?", "--json")
	if comment.DocumentID == "" || len(comment.Thread.Messages) != 1 {
		t.Fatalf("comment did not start a review: %+v", comment)
	}
	id := comment.Thread.ID
	comment.Thread.attached(t, len(line), "Retry")
	h := d.json(t, "highlight", path, "--quote", "queue", "--json").Thread
	d.check(t, true)

	// The first copy is gone. The remaining exact match belongs to another passage.
	d.edit(t, repeated+line)
	d.rejectUpdate(t, "reply", path, h.ID, "--revision", comment.Revision, "--body", "stale", "--json")
	moved := d.json(t, "thread", path, h.ID, "--json")
	if moved.Revision == comment.Revision || moved.DocumentID != comment.DocumentID {
		t.Fatalf("unexpected identity after external edit: %+v", moved)
	}
	moved.Thread.attached(t, strings.Index(d.source, "queue"), "queue")
	d.json(t, "thread", path, id, "--json").Thread.unplaced(t, "detached")
	contains(t, d.ok(t, "thread", path, id), "detached", "Retry", "How often?")
	d.ok(t, "resolve", path, id)
	d.check(t, true)

	d.edit(t, line+line)
	d.json(t, "thread", path, h.ID, "--json").Thread.unplaced(t, "ambiguous")
	d.rejectUpdate(t, "reattach", path, id, "--quote", "queue")
	start := strings.LastIndex(d.source, "queue")
	d.ok(t, "reattach", path, id, "--quote", "queue", "--start", strconv.Itoa(start))
	got := d.json(t, "thread", path, id, "--json").Thread
	got.attached(t, start, "queue")
	if got.ID != id || got.OriginalQuote != "Retry" || got.Status != "resolved" || !slices.Equal(got.Messages, comment.Thread.Messages) {
		t.Fatalf("reattachment lost history: %+v", got)
	}
	d.check(t, true)
}

func TestCorruptReview(t *testing.T) {
	d := newDraft(t, "Keep the draft readable.\r\n")
	if err := os.WriteFile(filepath.Join(d.dir, path+".doct.json"), []byte(`{"version":1,"threads":[`), 0600); err != nil {
		t.Fatal(err)
	}
	d.reject(t, "threads", path, "--json")
	d.rejectUpdate(t, "init", path)
	d.rejectUpdate(t, "highlight", path, "--quote", "draft", "--json")
	if out := d.ok(t, "read", path); out != d.source {
		t.Fatalf("corrupt review interfered with read: %q", out)
	}
	d.check(t, true)
}

func TestConcurrentReplies(t *testing.T) {
	d := newDraft(t, "Check every worker.\n")
	h := d.json(t, "highlight", path, "--quote", "worker", "--json")
	start := make(chan struct{})
	var writers sync.WaitGroup
	want := make(map[string]bool)
	for i := range 8 {
		body := fmt.Sprintf("Worker %d ready", i)
		want[body] = true
		writers.Go(func() {
			<-start
			_, stderr, err := d.run(t, "reply", path, h.Thread.ID, "--revision", h.Revision, "--body", body)
			if err != nil || stderr != "" {
				t.Errorf("reply %q: %v, stderr %q", body, err, stderr)
			}
		})
	}
	close(start)
	writers.Wait()
	for _, m := range d.json(t, "thread", path, h.Thread.ID, "--json").Thread.Messages {
		if !want[m.Body] {
			t.Errorf("unexpected or duplicate reply: %q", m.Body)
		}
		delete(want, m.Body)
	}
	if len(want) != 0 {
		t.Errorf("lost replies: %v", want)
	}
	d.check(t, true)
}
