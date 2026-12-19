package review

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
)

const historyFence = "```doct-question\nversion: 1\nid: recovery\nkind: clarify\nprompt: What happens during recovery?\n```"

func submitHistoryChoice(t *testing.T, f *File, doc document.Snapshot, stream string, value any) (Submission, Receipt) {
	t.Helper()
	q := question.Scan(doc.Path, doc.Markdown).Questions[0]
	answer := question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: value}}
	req := Submission{
		ReviewID: stream, DocumentID: f.DocumentID, Revision: doc.Revision(), Instance: "live",
		SubmissionID: "answer-submission-1", Author: "Ada", Note: "permanent note",
		Comments: []DraftComment{{Start: q.Start, Quote: q.Quote, Answer: &answer, Body: "@reader original explanation"}},
	}
	r, added, err := f.Submit(doc, req, preambleSection)
	if err != nil || !added {
		t.Fatalf("submit answer: added=%t, %v", added, err)
	}
	return req, r
}

func checkHistoryReceipt(t *testing.T, f *File, req Submission, want Receipt) {
	t.Helper()
	before := stateDigest(f)
	got, write, err := f.Submit(document.Snapshot{}, req, nil)
	if err != nil || write || !reflect.DeepEqual(got, want) || stateDigest(f) != before {
		t.Fatalf("replaying an answer changed history or lost the receipt: write=%t, %v", write, err)
	}
}

func TestAnswerExplanationLifecycle(t *testing.T) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte("Moved here.\n\n" + historyFence)}
	f := NewFile()
	req, receipt := submitHistoryChoice(t, &f, doc, mergePresentationA, "Pause before @restart")
	f = reloadDiscussion(t, f)
	th := &f.Threads[0]
	original := th.Messages[0]
	if !original.Mentions("reader") || original.Mentions("restart") {
		t.Fatal("routing must use only the explanation, not the typed choice")
	}
	report, err := f.Address(th, "Jo", false, "Added an example", original.ID, req.Revision, AddressLink{}, doc.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	controls := func() []Control { return f.Controls(&f.Threads[0], Access{}) }
	before := controls()
	// An answer-only substitution with identical body, time and IDs must
	// invalidate both guards and must not inherit the report.
	probe := reloadDiscussion(t, f)
	other := &probe.Threads[0]
	other.Messages[0].Answer.Value.Data = "Proceed immediately"
	changed := probe.Controls(other, Access{})
	if changed[0].Guard == before[0].Guard || changed[1].Guard == before[1].Guard ||
		other.AddressStates(req.Revision)[report.ID] != AddressStale || probe.Validate() == nil {
		t.Fatal("a substituted choice inherited message, thread or address evidence")
	}
	localChange(t, &f, "edit", before[1], "Proceed immediately")
	if th.AddressStates(req.Revision)[report.ID] != AddressStale || !reflect.DeepEqual(th.Messages[0].Answer, original.Answer) {
		t.Fatal("correcting the explanation rewrote the answer or kept the old report current")
	}
	localChange(t, &f, "undo", controls()[1], "")
	if !reflect.DeepEqual(th.Messages[0], original) || th.AddressStates(req.Revision)[report.ID] != AddressCurrent || controls()[1].Guard == before[1].Guard {
		t.Fatal("undo failed to restore the exact addressed state with a new guard")
	}
	localChange(t, &f, "edit", controls()[1], "Current explanation")
	correction := th.Messages[0]
	priorMove := controls()
	moved, err := anchor.Select(doc.Markdown, req.Revision, "Moved here.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Reattach(th, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Manage("delete", original.ID, priorMove[1].Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted a pre-move message guard: %v", err)
	}
	if th.OriginalQuote != historyFence || th.Anchor != moved || controls()[0].Guard == priorMove[0].Guard ||
		f.Deliveries[0].Items[0].Start != req.Comments[0].Start || !reflect.DeepEqual(th.Messages[0], correction) {
		t.Fatal("reattachment changed the original answer evidence or kept a stale thread guard")
	}
	localChange(t, &f, "delete", controls()[1], "")
	withdrawal := controls()[1]
	if !th.Messages[0].Deleted || th.Messages[0].Body != "" || th.Messages[0].Answer != nil || th.AddressStates(req.Revision)[report.ID] != AddressUnavailable {
		t.Fatal("withdrawn opener still exposes its answer, explanation or reported state")
	}
	if err := th.Reply("Bo", "Independent reply"); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "delete-thread", controls()[0], "")
	f = reloadDiscussion(t, f)
	trash := f.Trash(Access{})
	visible, err := json.Marshal([]any{f.Threads, trash})
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, visible, "Pause before", "explanation", "Independent reply", "What happens")
	th = localChange(t, &f, "undo", trash[0], "")
	if !th.Messages[0].Deleted || th.Messages[0].Answer != nil || th.Messages[2].Body != "Independent reply" || th.Anchor != moved {
		t.Fatal("thread restoration also restored its withdrawn answer or lost the surviving reply")
	}
	current := controls()[1]
	if _, err := f.Manage("undo", original.ID, withdrawal.Guard, withdrawal.Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted a pre-hide withdrawal guard: %v", err)
	}
	if _, err := f.Manage("undo", original.ID, current.Guard, priorMove[1].Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted an earlier correction action: %v", err)
	}
	if _, err := f.Manage("undo", original.ID, current.Guard, current.Undo, "", Access{Role: "commenter", Name: original.Author}); !errors.Is(err, ErrDenied) {
		t.Fatalf("matching display name authorized recovery: %v", err)
	}
	th = localChange(t, &f, "undo", current, "")
	if !reflect.DeepEqual(th.Messages[0], correction) || len(th.Messages) != 3 || f.Version != 8 || len(f.Deliveries) != 1 {
		t.Fatal("restoring a withdrawal changed the original choice, latest wording, reply or delivery")
	}
	checkHistoryReceipt(t, &f, req, receipt)
}

func TestAnswerRedactionBoundaries(t *testing.T) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(historyFence)}
	f := NewFile()
	req, receipt := submitHistoryChoice(t, &f, doc, mergePresentationA, "Private decision")
	id := f.Threads[0].Messages[0].ID
	mergeAction(t, &f, "edit", id, "Revised body")
	mergeAction(t, &f, "purge", id, "")
	f = reloadDiscussion(t, f)
	requireAbsent(t, storedDiscussion(t, f), "original explanation")
	if m := f.Threads[0].Messages[0]; m.Body != "Revised body" || !reflect.DeepEqual(m.Answer, req.Comments[0].Answer) {
		t.Fatal("purging earlier corrections removed the visible choice")
	}
	mergeAction(t, &f, "edit", id, "Latest body")
	hiddenVisible := reloadDiscussion(t, f)
	mergeAction(t, &hiddenVisible, "delete-thread", receipt.ThreadIDs[0], "")
	mergeAction(t, &f, "delete", id, "")
	hidden := reloadDiscussion(t, f)
	mergeAction(t, &hidden, "delete-thread", receipt.ThreadIDs[0], "")
	for _, source := range []File{f, hidden, hiddenVisible} {
		purged := reloadDiscussion(t, source)
		private := []string{"Private decision", "original explanation", "Revised body", "Latest body", `"answer"`}
		if source.Threads[0].Hidden() {
			mergeAction(t, &purged, "purge", receipt.ThreadIDs[0], "")
			private = append(private, "What happens", "doct-question")
		} else {
			mergeAction(t, &purged, "purge", id, "")
		}
		for _, redacted := range []File{purged, source.SharingCopy()} {
			merged, data := mergeBothWays(t, source, source, redacted, false)
			requireAbsent(t, data, private...)
			if !merged.Threads[0].Hidden() {
				if c := merged.Controls(&merged.Threads[0], Access{})[1]; c.Undo != "" || c.Purge {
					t.Fatal("an older branch revived recovery of a withdrawn decision")
				}
			}
			if merged.Version != 8 || len(merged.Trash(Access{})) != 0 || !reflect.DeepEqual(merged.Deliveries, source.Deliveries) {
				t.Fatal("an older branch revived recovery or changed the delivery")
			}
			checkHistoryReceipt(t, &merged, req, receipt)
		}
	}
}
