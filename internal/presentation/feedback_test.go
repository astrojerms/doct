//go:build darwin || linux

package presentation

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func newFeedbackReview(t *testing.T, source string) *Lease {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	l, err := Create("", strings.NewReader(source), "Plan", "Presenter", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func sendFeedback(t *testing.T, l *Lease, req review.Submission) review.Receipt {
	t.Helper()
	if req.ReviewID == "" {
		req.ReviewID = l.ReviewID
	}
	req.SubmissionID, req.DocumentID, req.Author, req.Instance = rand.Text(), l.DocumentID, "Jo", "live"
	var receipt review.Receipt
	err := l.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
		req.Revision = doc.Revision()
		outline := insight.Outline(string(doc.Markdown))
		var write bool
		var err error
		receipt, write, err = f.Submit(doc, req, func(start int) (string, int) {
			for i := len(outline) - 1; i >= 0; i-- {
				if outline[i].Start <= start {
					return outline[i].ID, outline[i].Start
				}
			}
			return "preamble", 0
		})
		return write, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func pollFeedback(t *testing.T, l *Lease, after int) Page {
	t.Helper()
	page, err := l.Feedback(t.Context(), after, false)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestFeedbackReviewedCoordinates(t *testing.T) {
	const quote = "café **one**\r\nnext"
	const block = "## Same\r\n\r\n" + quote + "\r\n\r\n"
	const source = "Lead\r\n\r\n" + block + block
	l := newFeedbackReview(t, source)
	first, second := strings.Index(source, quote), strings.LastIndex(source, quote)
	r := sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{
		{Start: second, Quote: quote, Body: "last"}, {Start: first, Quote: quote, Body: "first"}, {Quote: "Lead", Body: "intro"},
	}})
	e := pollFeedback(t, l, 0).Events[0]
	if e.Revision != r.Revision || e.Author != "Jo" || e.SubmissionID != r.SubmissionID || len(e.Comments) != 3 {
		t.Fatalf("wrong submission: %+v", e)
	}
	sections := insight.Outline(source)
	for i, start := range []int{second, first} {
		c, s := e.Comments[i], sections[1-i]
		if c.Stale || c.ThreadID != r.ThreadIDs[i] || c.Start != start || c.End != start+len(quote) || c.Quote != quote ||
			c.Heading != "Same" || c.SectionID != s.ID || c.SectionStart != s.Start {
			t.Fatalf("wrong occurrence: %+v", c)
		}
	}
	if c := e.Comments[2]; c.Stale || c.SectionID != "preamble" || c.SectionStart != 0 || c.Heading != "" || c.Start != 0 {
		t.Fatalf("wrong preamble: %+v", c)
	}
	if _, err := session.LocalApply(l.Path, session.Action{Op: "reattach", ID: r.ThreadIDs[0], Start: &first, Quote: quote}); err != nil {
		t.Fatal(err)
	}
	e.Comments[0].Stale = true
	if got := pollFeedback(t, l, 0).Events[0]; !reflect.DeepEqual(got, e) {
		t.Fatalf("reattachment substituted the first occurrence: %+v", got)
	}
	// Even unaltered target bytes and a matching outline cannot supply a
	// heading or a fresh target for an earlier revision.
	if err := os.WriteFile(l.Path, []byte(source+"another section"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := range e.Comments {
		e.Comments[i].Stale, e.Comments[i].Heading = true, ""
	}
	if got := pollFeedback(t, l, 0).Events[0]; !reflect.DeepEqual(got, e) {
		t.Fatalf("replay borrowed new source: %+v", got)
	}
}

func TestHTMLFeedbackKeepsReviewedOccurrenceAfterEdits(t *testing.T) {
	home := indexEnv(t)
	const quote = "Café <em>one</em> again"
	const source = "# Literal marker\r\n\r\n<p>" + quote + "</p>\r\n<p>" + quote + "</p>\r\n"
	path := filepath.Join(home, "review.HTM")
	indexMust(t, os.WriteFile(path, []byte(source), 0600))
	l, err := Create(path, nil, "Plan", "Presenter", false)
	indexMust(t, err)
	t.Cleanup(func() { l.Close() })

	start := strings.LastIndex(source, quote)
	r := sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{
		{Start: start, Quote: quote, Body: "The second occurrence"},
	}})
	event := pollFeedback(t, l, 0).Events[0]
	original := event.Comments[0]
	if event.Revision != r.Revision || original.ThreadID != r.ThreadIDs[0] ||
		original.Start != start || original.End != start+len(quote) || original.Quote != quote ||
		original.Stale || original.SectionID != "" || original.SectionStart != 0 || original.Heading != "" {
		t.Fatalf("wrong reviewed evidence: %+v", event)
	}
	original.Stale = true
	for _, tc := range []struct{ source, state string }{
		{"<p>Lead</p>\r\n" + source, "ambiguous"},
		{"<p>No matching text</p>", "detached"},
	} {
		indexMust(t, os.WriteFile(path, []byte(tc.source), 0600))
		next := pollFeedback(t, l, 0).Events[0]
		if next.Revision != event.Revision || !reflect.DeepEqual(next.Comments, []FeedbackComment{original}) {
			t.Fatalf("changed source rewrote reviewed evidence: %+v", next)
		}
		view, err := session.LocalView(path)
		indexMust(t, err)
		loc := view.Threads[0].Location
		if loc.State != tc.state || loc.Start != nil || loc.End != nil {
			t.Fatalf("expected unplaced %s discussion: %+v", tc.state, loc)
		}
	}
}

func TestFeedbackReplyPlacement(t *testing.T) {
	const source = "one and one"
	l := newFeedbackReview(t, source)
	open := sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{{Quote: "one", Body: "Which?"}}})
	id := open.ThreadIDs[0]
	reply := func(body string) FeedbackReply {
		t.Helper()
		view, err := session.LocalView(l.Path)
		indexMust(t, err)
		c, ok := view.Control(id)
		if !ok {
			t.Fatal("missing reply target")
		}
		r := sendFeedback(t, l, review.Submission{Replies: []review.DraftReply{{ThreadID: id, Guard: c.Guard, Body: body}}})
		return FeedbackReply{ThreadID: id, MessageID: r.ReplyIDs[0], Body: body}
	}
	earlier := reply("First follow-up")
	move := func(start int) {
		t.Helper()
		_, err := session.LocalApply(l.Path, session.Action{Op: "reattach", ID: id, Quote: "one", Start: &start})
		indexMust(t, err)
	}
	// A reply refers to the discussion, not the opener's original range.
	move(strings.LastIndex(source, "one"))
	page := pollFeedback(t, l, 0)
	if !page.Events[0].Comments[0].Stale || !reflect.DeepEqual(page.Events[1].Replies, []FeedbackReply{earlier}) {
		t.Fatalf("reattachment substituted an occurrence for a reply: %+v", page)
	}
	indexMust(t, os.WriteFile(l.Path, []byte(source+" again"), 0600))
	move(0)
	current := reply("Current follow-up")
	earlier.Stale = true
	page = pollFeedback(t, l, 1)
	if len(page.Events) != 2 || !reflect.DeepEqual(page.Events[0].Replies, []FeedbackReply{earlier}) ||
		!reflect.DeepEqual(page.Events[1].Replies, []FeedbackReply{current}) {
		t.Fatalf("shared the wrong revision across replies to the same thread: %+v", page)
	}
}

func TestFeedbackPromotedEdge(t *testing.T) {
	home := indexEnv(t)
	const original = "# First\n\n```mermaid\nflowchart LR\n%% id: pipe\n%% edge: send\nA --> B\n```\n"
	l, err := Create("", strings.NewReader(original), "", "", true)
	indexMust(t, err)
	defer l.Close()
	var edge artifact.Element
	for _, e := range artifact.Build(l.Path, []byte(original), nil).Entries()[0].Elements {
		if e.Kind == "edge" {
			edge = e
			break
		}
	}
	if edge.Target.IsZero() {
		t.Fatal("expected selectable edge")
	}
	req := review.Submission{Comments: []review.DraftComment{
		{Start: edge.Start, Quote: original[edge.Start:edge.End], Body: "which path?", Target: edge.Target},
		{Start: edge.Start, Quote: original[edge.Start:edge.End], Body: "which wording?"},
	}}
	receipt := sendFeedback(t, l, req)
	first := pollFeedback(t, l, 0)
	c := first.Events[0].Comments[0]
	if c.Stale || c.Target != edge.Target || c.Heading != "First" || c.CurrentHeading != "First" ||
		c.CurrentQuote != c.Quote || c.CurrentRevision != receipt.Revision || c.Location.State != "attached" ||
		!first.Events[0].Comments[1].Target.IsZero() {
		t.Fatalf("wrong submitted meaning: %+v", first)
	}
	indexMust(t, l.Close())
	saved, err := Promote(receipt.ReviewID, filepath.Join(home, "saved"))
	indexMust(t, err)
	resumed, err := Resume(saved.ReviewID)
	indexMust(t, err)
	defer resumed.Close()
	if got := pollFeedback(t, resumed, 0); !reflect.DeepEqual(first, got) {
		t.Fatalf("promotion changed feedback: %+v", got)
	}

	const moved = "# Café revisited\n\n```mermaid\nflowchart TD\n%% id: pipe\n%% edge: send\nA -->|later| B\n```\n"
	for _, tc := range []struct{ source, state string }{
		{moved, "attached"}, {original + moved, "ambiguous"}, {"# Gone\n\nA --> B\n", "detached"},
	} {
		indexMust(t, os.WriteFile(saved.Path, []byte(tc.source), 0600))
		e := pollFeedback(t, resumed, 0).Events[0]
		got := e.Comments[0]
		if !got.Stale || e.Revision != receipt.Revision || got.Target != c.Target || got.ThreadID != c.ThreadID ||
			got.Start != c.Start || got.End != c.End || got.Quote != c.Quote || got.Heading != "" ||
			got.SectionID != c.SectionID || got.SectionStart != c.SectionStart ||
			got.CurrentRevision != (document.Snapshot{Markdown: []byte(tc.source)}).Revision() || got.Location.State != tc.state {
			t.Fatalf("expected %s on original delivery: %+v", tc.state, e)
		}
		if tc.state == "attached" {
			if got.CurrentHeading != "Café revisited" || !strings.Contains(got.CurrentQuote, "later") ||
				tc.source[*got.Location.Start:*got.Location.End] != got.CurrentQuote {
				t.Fatalf("wrong current context: %+v", got)
			}
		} else if got.Location.Reason == "" || got.Location.Start != nil || got.Location.End != nil || got.CurrentQuote != "" || got.CurrentHeading != "" {
			t.Fatalf("guessed placement or no explanation: %+v", got)
		}
	}

	// A deliberate retry in the resumed session acknowledges even a now
	// missing edge. Changing just that target must not reuse the receipt.
	req.ReviewID, req.DocumentID = saved.ReviewID, saved.DocumentID
	req.SubmissionID, req.Revision = receipt.SubmissionID, receipt.Revision
	req.Author, req.Instance = "Jo", "new-listener"
	retry := func() (review.Receipt, error) {
		var got review.Receipt
		err := resumed.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
			var write bool
			var err error
			got, write, err = f.Submit(doc, req, nil)
			return write, err
		})
		return got, err
	}
	receipt.Instance = req.Instance
	if got, err := retry(); err != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatalf("lost original receipt: %+v, %v", got, err)
	}
	req.Comments[0].Target = artifact.Target{}
	if _, err := retry(); !errors.Is(err, review.ErrSubmissionConflict) {
		t.Fatalf("accepted changed intent: %v", err)
	}
	_, err = session.LocalApply(saved.Path, session.Action{Op: "reply", ID: c.ThreadID, Author: "Sam", Body: "answer"})
	indexMust(t, err)
	indexMust(t, os.WriteFile(saved.Path, []byte(original), 0600))
	if got := pollFeedback(t, resumed, 0); !reflect.DeepEqual(first, got) {
		t.Fatalf("retry or reply changed delivery: %+v", got)
	}
}

func TestFeedbackRejectsDamagedTargetBeforePromotion(t *testing.T) {
	l := newFeedbackReview(t, "```go\nrun()\n```\n")
	doc, _, err := l.Store.Read(nil)
	indexMust(t, err)
	entry := artifact.Build(doc.Path, doc.Markdown, nil).Entries()[0]
	sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{{
		Target: entry.Target, Start: entry.Start, Quote: string(doc.Markdown[entry.Start:entry.End]), Body: "hidden",
	}}})
	_, file, err := l.Store.Read(nil)
	indexMust(t, err)
	file.Deliveries[0].Items[0].TargetDigest = ""
	bad, err := json.Marshal(file)
	indexMust(t, err)
	indexMust(t, os.WriteFile(l.Path+".doct.json", bad, 0600))
	if p, err := l.Feedback(t.Context(), 0, false); err == nil || p.Events != nil {
		t.Fatalf("disclosed unbound selection: %+v, %v", p, err)
	}
	indexMust(t, l.Close())
	dest := filepath.Join(os.Getenv("HOME"), "saved")
	if _, err := Promote(l.ReviewID, dest); err == nil {
		t.Fatal("promoted unbound selection")
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("published invalid review: %v", err)
	}
	if host, err := Resume(l.ReviewID); err == nil {
		host.Close()
		t.Fatal("resumed unbound selection")
	}
}

func TestFeedbackLongHeadingPreview(t *testing.T) {
	prefix := strings.Repeat("x", 508)
	quote := prefix + "世界"
	l := newFeedbackReview(t, "# "+quote)
	sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{{Start: 2, Quote: quote, Body: quote}}})
	c := pollFeedback(t, l, 0).Events[0].Comments[0]
	if c.Heading != prefix+"…" || c.Quote != quote || c.Body != quote || c.Stale {
		t.Fatalf("invalid preview or clipped evidence: %+v", c)
	}
}

func TestFeedbackReplayAfterModeration(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		checkModeratedFeedback(t, newFeedbackReview(t, "one two"), []review.DraftComment{
			{Quote: "one", Body: "old"}, {Start: 4, Quote: "two", Body: "hidden"},
		})
	})
	t.Run("typed", func(t *testing.T) {
		const source = "![one](one.svg)\n\n![two](two.svg)\n"
		l := newFeedbackReview(t, source)
		var comments []review.DraftComment
		for _, e := range artifact.Build(l.Path, []byte(source), nil).Entries() {
			comments = append(comments, review.DraftComment{
				Quote: source[e.Start:e.End], Start: e.Start, Target: e.Target, Body: "question",
			})
		}
		if len(comments) != 2 || comments[0].Target.IsZero() || comments[1].Target.IsZero() {
			t.Fatalf("missing image choices: %+v", comments)
		}
		checkModeratedFeedback(t, l, comments)
	})
}

func checkModeratedFeedback(t *testing.T, l *Lease, comments []review.DraftComment) {
	t.Helper()
	r := sendFeedback(t, l, review.Submission{Note: "shared", Comments: comments})
	replay := func() Event {
		t.Helper()
		p := pollFeedback(t, l, 0)
		if p.Cursor != 1 || len(p.Events) != 1 || p.Events[0].Note != "shared" || p.Events[0].SubmissionID != r.SubmissionID {
			t.Fatalf("lost submission boundary: %+v", p)
		}
		return p.Events[0]
	}
	manage := func(op, id, body string) {
		t.Helper()
		v, err := session.LocalView(l.Path)
		if err != nil {
			t.Fatal(err)
		}
		c, ok := v.Control(id)
		if !ok {
			t.Fatalf("missing %s control for %s", op, id)
		}
		a := session.Action{Op: op, ID: id, Guard: c.Guard, Body: body}
		if op == "undo" {
			a.Undo = c.Undo
		}
		if _, err := session.LocalApply(l.Path, a); err != nil {
			t.Fatal(err)
		}
	}
	original := replay().Comments
	for i, want := range comments {
		if original[i].Target != want.Target || original[i].Stale {
			t.Fatalf("lost target: %+v", original[i])
		}
	}
	if _, err := session.LocalApply(l.Path, session.Action{Op: "reply", ID: r.ThreadIDs[0], Author: "agent", Body: "not the opener"}); err != nil {
		t.Fatal(err)
	}
	manage("edit", original[0].MessageID, "corrected")
	manage("delete-thread", r.ThreadIDs[1], "")
	original[0].Body = "corrected"
	if got := replay().Comments; !reflect.DeepEqual(got, original[:1]) {
		t.Fatalf("superseded body, reply or hidden discussion: %+v", got)
	}
	manage("delete", original[0].MessageID, "")
	if got := replay().Comments; got == nil || len(got) != 0 {
		t.Fatalf("withdrawal replaced by another message: %+v", got)
	}
	manage("undo", r.ThreadIDs[1], "")
	if got := replay().Comments; !reflect.DeepEqual(got, original[1:]) {
		t.Fatalf("restored wrong discussion: %+v", got)
	}
	manage("delete-thread", r.ThreadIDs[1], "")
	manage("purge", r.ThreadIDs[1], "")
	if got := replay().Comments; got == nil || len(got) != 0 {
		t.Fatalf("purged content disclosed: %+v", got)
	}
}

func TestFeedbackWaitAndCursorScope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newFeedbackReview(t, "one")
		sendFeedback(t, l, review.Submission{ReviewID: rand.Text(), Finish: true})
		if p := pollFeedback(t, l, 0); p.Cursor != 0 || p.Events == nil || len(p.Events) != 0 || p.Finished {
			t.Fatalf("another presentation leaked: %+v", p)
		}
		for _, n := range []int{-1, 1} {
			if _, err := l.Feedback(t.Context(), n, true); !errors.Is(err, ErrCursor) {
				t.Fatalf("accepted cursor %d: %v", n, err)
			}
		}
		first := sendFeedback(t, l, review.Submission{Comments: []review.DraftComment{{Quote: "one", Body: "question"}}})
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var got Page
		done := make(chan error, 1)
		go func() {
			var err error
			got, err = l.Feedback(ctx, 1, true)
			done <- err
		}()
		synctest.Wait()
		if _, err := session.LocalApply(l.Path, session.Action{Op: "reply", ID: first.ThreadIDs[0], Author: "agent", Body: "answer"}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(l.Path, []byte("edited"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * feedbackInterval)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("ordinary activity woke waiter: %+v, %v", got, err)
		default:
		}
		for _, note := range []string{"next", "last"} {
			sendFeedback(t, l, review.Submission{Note: note})
		}
		sendFeedback(t, l, review.Submission{Finish: true})
		if err := <-done; err != nil || !got.Finished || got.Cursor != 4 || len(got.Events) != 3 || got.ReviewID != l.ReviewID || got.DocumentID != l.DocumentID {
			t.Fatalf("missed deliveries: %+v, %v", got, err)
		}
		for i, kind := range []string{"review.submitted", "review.submitted", "review.finished"} {
			e := got.Events[i]
			if e.Cursor != i+2 || e.Event != kind || e.ReviewID != l.ReviewID || e.DocumentID != l.DocumentID || e.Comments == nil || len(e.Comments) != 0 {
				t.Fatalf("wrong event: %+v", e)
			}
		}
		if replay := pollFeedback(t, l, 1); !reflect.DeepEqual(replay, got) {
			t.Fatalf("wait consumed events: %+v", replay)
		}
		if p, err := l.Feedback(ctx, 4, true); err != nil || !p.Finished || p.Cursor != 4 || p.Events == nil || len(p.Events) != 0 {
			t.Fatalf("wait at finish: %+v, %v", p, err)
		}
	})
}

func TestPresentationWaitAcrossUnarchive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		indexEnv(t)
		r := lifecycleReview(t, true)
		_, err := Archive(r.ReviewID)
		indexMust(t, err)
		reader, err := Open(r.ReviewID)
		indexMust(t, err)
		defer reader.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var got Page
		done := make(chan error, 1)
		go func() {
			var err error
			got, err = reader.Feedback(ctx, 0, true)
			done <- err
		}()
		synctest.Wait()
		host, err := Resume(r.ReviewID)
		indexMust(t, err)
		defer host.Close()
		time.Sleep(2 * feedbackInterval)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("unarchiving ended the wait: %+v, %v", got, err)
		default:
		}

		// A bound commenter can still use the original store, concurrently
		// with another reader checking the same lease.
		checked := make(chan error, 1)
		go func() { checked <- reader.Store.Check(nil) }()
		_, err = session.BoundApplyAs(reader.Store, session.Action{
			Op: "comment", Quote: "Café", Body: "still here", Author: "Sam",
		}, review.Access{})
		indexMust(t, <-checked)
		indexMust(t, err)
		receipt := sendFeedback(t, host, review.Submission{Note: "after resume"})
		if err := <-done; err != nil || len(got.Events) != 1 || got.Events[0].SubmissionID != receipt.SubmissionID {
			t.Fatalf("wait missed the resumed review's submission: %+v, %v", got, err)
		}
	})
}

func TestPresentationCleanupRevokesOpenLease(t *testing.T) {
	indexEnv(t)
	r := lifecycleReview(t, true)
	_, err := Archive(r.ReviewID)
	indexMust(t, err)
	reader, err := Open(r.ReviewID)
	indexMust(t, err)
	defer reader.Close()
	l, release, err := lockInactive(r.ReviewID)
	indexMust(t, err)
	_, _, err = l.beginCleanup()
	release() // Interrupted before the first unlink.
	indexMust(t, err)
	if _, err := reader.Feedback(t.Context(), 0, false); err == nil || reader.MatchPath(r.Path) {
		t.Error("existing reader retained access during cleanup")
	}
	if _, err := session.BoundApplyAs(reader.Store, session.Action{
		Op: "comment", Quote: "Café", Body: "too late", Author: "Sam",
	}, review.Access{}); err == nil {
		t.Error("bound commenter published after cleanup intent")
	}
	indexMust(t, Cleanup(r.ReviewID))
}

func TestFeedbackRejectsLossOfPrivateBinding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newFeedbackReview(t, "source")
		sendFeedback(t, l, review.Submission{Note: "no longer available"})
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := l.Feedback(ctx, 1, true)
			done <- err
		}()
		synctest.Wait()
		// The source and review are still readable, but the private
		// registration is no longer safe. Neither wait nor replay can use it.
		if err := os.Chmod(filepath.Dir(l.Path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("wait failed to detect lost access: %v", err)
		}
		if p, err := l.Feedback(ctx, 0, false); err == nil || p.Events != nil || p.DocumentID != "" || strings.Contains(err.Error(), "no longer available") {
			t.Fatalf("replayed after access loss: %+v, %v", p, err)
		}
	})
}

func TestFeedbackWaitInterruptedOrReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newFeedbackReview(t, "source")
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if p, err := l.Feedback(ctx, 0, true); !errors.Is(err, context.DeadlineExceeded) || p.Events != nil {
			t.Fatalf("idle timeout: %+v, %v", p, err)
		}
		for _, replace := range []bool{false, true} {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			done := make(chan error, 1)
			var p Page
			go func() {
				var err error
				p, err = l.Feedback(ctx, 0, true)
				done <- err
			}()
			synctest.Wait()
			if replace {
				other, err := json.Marshal(review.NewFile())
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(l.Path+".doct.json", other, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				cancel()
			}
			err := <-done
			cancel()
			if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) == replace || p.Events != nil || p.DocumentID != "" {
				t.Fatalf("replace=%v: %+v, %v", replace, p, err)
			}
		}
	})
}
