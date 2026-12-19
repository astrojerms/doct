//go:build darwin || linux

package offline

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

const offlineQuestion = "```doct-question\nversion: 1\nid: queue\nkind: clarify\nprompt: What happens to the queue?\n```"

func submitOfflineChoice(t *testing.T, doc document.Snapshot, f *review.File, submission, value string) review.Submission {
	t.Helper()
	q := question.Scan(doc.Path, doc.Markdown).Questions[0]
	answer := question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: value}}
	req := review.Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", SubmissionID: submission, Author: "Sam", Instance: "listener",
		DocumentID: f.DocumentID, Revision: doc.Revision(), Comments: []review.DraftComment{{Start: q.Start, Quote: q.Quote, Answer: &answer}},
	}
	if _, added, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil || !added {
		t.Fatalf("submit: added=%t, %v", added, err)
	}
	return req
}

func TestOfflineDesignAnswerRecovery(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	checkoutMust(t, err)
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	hub := filepath.Join(root, "plan.md")
	planWrite(t, hub, "Other passage.\n\n"+offlineQuestion)
	doc, err := document.Read(hub)
	checkoutMust(t, err)
	const first = "Pause until drained"
	const explanation = "A superseded explanation"
	var old, next review.Submission
	manage := func(f *review.File, c review.Control, op, body string) error {
		undo := ""
		if op == "undo" {
			undo = c.Undo
		}
		_, err := f.Manage(op, c.ID, c.Guard, undo, body, review.Access{})
		return err
	}
	checkoutMust(t, review.Update(doc, func(f *review.File) error {
		old = submitOfflineChoice(t, doc, f, "offline-answer-01", first)
		return manage(f, f.Controls(&f.Threads[0], review.Access{})[1], "edit", explanation)
	}))
	out, err := Checkout(hub, filepath.Join(root, "away"))
	checkoutMust(t, err)
	work := out.Work
	workDoc, err := document.Read(work)
	checkoutMust(t, err)
	workReview := review.ReviewPath(work, "", false)
	state := filepath.Join(filepath.Dir(work), statePath)
	for _, path := range []string{workReview, state} {
		data := checkoutRead(t, path)
		if !bytes.Contains(data, []byte(first)) || bytes.Contains(data, []byte("Answer to `queue`")) || bytes.Contains(data, []byte(`"prior"`)) {
			t.Fatal("checkout omitted the current choice or copied the superseded summary")
		}
	}
	checkoutMust(t, review.Update(workDoc, func(f *review.File) error {
		return f.Threads[0].Reply("Jo", "Offline reply")
	}))
	checkoutMust(t, review.Update(doc, func(f *review.File) error {
		if err := manage(f, f.Controls(&f.Threads[0], review.Access{})[1], "delete", ""); err != nil {
			return err
		}
		next = submitOfflineChoice(t, doc, f, "offline-answer-02", "Proceed now")
		th := &f.Threads[1]
		if err := manage(f, f.Controls(th, review.Access{})[1], "edit", "New explanation"); err != nil {
			return err
		}
		moved, err := anchor.Select(doc.Markdown, doc.Revision(), "Other passage.", nil)
		if err != nil {
			return err
		}
		return f.Reattach(th, moved)
	}))
	preview := wantPreview(t, work, hub, "ready", "none")
	public, err := json.Marshal(preview)
	checkoutMust(t, err)
	if bytes.Contains(public, []byte(first)) || bytes.Contains(public, []byte(explanation)) {
		t.Fatal("withdrawn choice or wording leaked into the preview")
	}
	answers := 0
	for _, c := range preview.Changes {
		if c.Answer != nil {
			answers++
			if c.Kind != "answer" || c.Direction != "hub-to-work" || c.Quote != offlineQuestion ||
				!reflect.DeepEqual(c.Answer, next.Comments[0].Answer) || c.Value != "New explanation" {
				t.Fatal("preview inferred the choice from the wording or moved it to the new anchor")
			}
		}
	}
	if answers != 1 {
		t.Fatalf("preview has %d visible answers, want 1", answers)
	}
	// Stop after only the hub has the merged discussion. The refreshed
	// checkout and the next common state are still private stages.
	x := interruptCase{hub: hub, work: work}
	x.crash(t, "apply", "hub-review")
	x.recover(t, "recovered")
	wantPreview(t, work, hub, "unchanged", "none")
	for _, path := range []string{workReview, state} {
		data := checkoutRead(t, path)
		if bytes.Contains(data, []byte(first)) || bytes.Contains(data, []byte(explanation)) || bytes.Contains(data, []byte(`"prior"`)) {
			t.Fatal("recovery copied private content from the hub or old checkout")
		}
	}
	for _, path := range []string{hub, work} {
		f, err := review.Load(path)
		checkoutMust(t, err)
		m := f.Threads[0].Messages
		if f.Version != 8 || len(f.Deliveries) != 2 || len(f.Threads) != 2 || len(m) != 2 || !m[0].Deleted ||
			m[0].Answer != nil || m[1].Body != "Offline reply" || m[1].Answer != nil ||
			!reflect.DeepEqual(f.Threads[1].Messages[0].Answer, next.Comments[0].Answer) || f.Threads[1].Anchor.Quote != "Other passage." {
			t.Fatal("recovery lost, duplicated or revived a contribution")
		}
		for i, req := range []review.Submission{old, next} {
			receipt, write, err := f.Submit(doc, req, nil)
			if err != nil || write || receipt.Cursor != i+1 || receipt.ThreadIDs[0] != f.Threads[i].ID {
				t.Fatalf("lost answer receipt %d after recovery: %v", i+1, err)
			}
		}
	}
	// Only the hub retained the withdrawal payload. A deliberate hub undo
	// should propagate as a restoration, not a new submission.
	checkoutMust(t, review.Update(doc, func(f *review.File) error {
		return manage(f, f.Controls(&f.Threads[0], review.Access{})[1], "undo", "")
	}))
	preview = wantPreview(t, work, hub, "ready", "none")
	if len(preview.Changes) != 1 || preview.Changes[0].Kind != "restore" || !reflect.DeepEqual(preview.Changes[0].Answer, old.Comments[0].Answer) {
		t.Fatal("authorized hub undo did not restore exactly one original answer")
	}
}

func TestOfflineDesignAnswerUnsupportedChanges(t *testing.T) {
	for _, test := range []string{"new delivery", "reply to hidden thread"} {
		t.Run(test, func(t *testing.T) {
			work, hub := planFixture(t, offlineQuestion)
			doc, err := document.Read(hub)
			checkoutMust(t, err)
			checkoutMust(t, review.Update(doc, func(f *review.File) error {
				submitOfflineChoice(t, doc, f, "offline-answer-01", "Private choice")
				return nil
			}))
			preview := wantPreview(t, work, hub, "ready", "none")
			_, err = Apply(work, hub, preview.Plan, nil)
			checkoutMust(t, err)
			local, err := document.Read(work)
			checkoutMust(t, err)
			checkoutMust(t, review.Update(local, func(f *review.File) error {
				if test == "new delivery" {
					submitOfflineChoice(t, local, f, "offline-answer-02", "Private alternative")
					return nil
				}
				return f.Threads[0].Reply("Jo", "Private offline reply")
			}))
			checkoutMust(t, review.Update(doc, func(f *review.File) error {
				c := f.Controls(&f.Threads[0], review.Access{})[0]
				_, err := f.Manage("delete-thread", c.ID, c.Guard, "", "", review.Access{})
				return err
			}))
			x := interruptCase{hub: hub, work: work}
			before := x.pairs(t)
			blocked, err := Preview(work, hub)
			if !errors.Is(err, ErrUnsupported) || strings.Contains(err.Error(), "Private") || !reflect.DeepEqual(blocked, Result{}) {
				t.Fatalf("unsupported return offered or disclosed alternatives: %v", err)
			}
			before.unchanged(t)
		})
	}
}
