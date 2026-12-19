package review

import (
	"reflect"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func TestMergeIndependentDesignAnswers(t *testing.T) {
	const rank = "```doct-question\nversion: 1\nid: priorities\nkind: rank\nprompt: Rank these.\noption: fast Speed\noption: safe Safety\n```"
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(rank)}
	base := NewFile()
	left, right := mergeSnapshot(t, base), mergeSnapshot(t, base)
	a, ra := submitHistoryChoice(t, &left, doc, mergePresentationB, []string{"safe", "fast"})
	b, rb := submitHistoryChoice(t, &right, doc, mergePresentationA, []string{"fast", "safe"})
	merged, _ := mergeBothWays(t, base, left, right, false)
	if merged.Version != 8 || len(merged.Threads) != 2 || !reflect.DeepEqual(merged.Deliveries, []Delivery{right.Deliveries[0], left.Deliveries[0]}) {
		t.Fatal("independent answers lost their presentation, cursor or identity")
	}
	for i, req := range []Submission{a, b} {
		receipt := []Receipt{ra, rb}[i]
		th, err := merged.Find(receipt.ThreadIDs[0])
		if err != nil || !reflect.DeepEqual(th.Messages[0].Answer, req.Comments[0].Answer) {
			t.Fatalf("merged the same question ID and explanation as one vote: %v", err)
		}
		checkHistoryReceipt(t, &merged, req, receipt)
	}

	edit, reply := mergeSnapshot(t, merged), mergeSnapshot(t, merged)
	id := left.Threads[0].Messages[0].ID
	mergeAction(t, &edit, "edit", id, "Corrected explanation")
	th, err := reply.Find(ra.ThreadIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	changed := document.Snapshot{Path: doc.Path, Markdown: []byte("No question now")}
	if th.Anchor.Locate(changed.Markdown, changed.Revision()).State != "detached" {
		t.Fatal("expected detached answer discussion")
	}
	if err := th.Reply("Jo", "Follow-up by ID"); err != nil {
		t.Fatal(err)
	}
	combined, _ := mergeBothWays(t, merged, edit, reply, false)
	th, err = combined.Find(ra.ThreadIDs[0])
	if err != nil || len(th.Messages) != 2 || th.Messages[1].Body != "Follow-up by ID" || th.Messages[1].Answer != nil ||
		th.Messages[0].Body != "Corrected explanation" || !reflect.DeepEqual(th.Messages[0].Answer, a.Comments[0].Answer) {
		t.Fatal("reply or correction replaced or moved the choice")
	}
	checkHistoryReceipt(t, &combined, a, ra)
	checkHistoryReceipt(t, &combined, b, rb)

	// The checkout has a stripped edit history. A later hub withdrawal
	// cannot lose the checkout's independent reply or acquire its old answer.
	work, hub := combined.SharingCopy(), mergeSnapshot(t, combined)
	th, err = work.Find(ra.ThreadIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("Ada", "Offline follow-up"); err != nil {
		t.Fatal(err)
	}
	mergeAction(t, &hub, "delete", id, "")
	mergeAction(t, &hub, "purge", id, "")
	result := syncOK(t, combined, work, hub, false)
	th, err = result.Shared.Find(ra.ThreadIDs[0])
	if err != nil || len(th.Messages) != 3 || th.Messages[2].Body != "Offline follow-up" || !th.Messages[0].Deleted || th.Messages[0].Answer != nil {
		t.Fatal("offline reply revived the answer or was dropped")
	}
	requireAbsent(t, result.Hub, "Corrected explanation")
	checkHistoryReceipt(t, &result.Shared, a, ra)
	checkHistoryReceipt(t, &result.Shared, b, rb)
}

func TestMergeDesignAnswerConflicts(t *testing.T) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(historyFence)}
	root := NewFile()
	base := mergeSnapshot(t, root)
	req, _ := submitHistoryChoice(t, &base, doc, mergePresentationA, "Private decision")
	// Rebuild a locally valid binding for a different decision while
	// keeping the exact thread, author, timestamp and explanation.
	other := mergeSnapshot(t, base)
	d := &other.Deliveries[0]
	replacement := other.Threads[0].Messages[0].Answer
	replacement.Value.Data = "Private alternative"
	req.Comments[0].Answer = replacement
	d.Digest = req.digest()
	d.bindAnswer(0, &other.Threads[0], replacement)
	// Even two agreeing branches cannot replace a committed delivery slot.
	mergeBothWays(t, root, base, other, true)
	mergeBothWays(t, base, other, other, true)
	syncBlocked(t, base, other, base)
	syncBlocked(t, base, base, other)
	syncBlocked(t, root, other, base)

	// Adding an internally consistent answer to a preexisting highlight
	// still claims an existing thread as a newly submitted opener.
	highlight := mergeSnapshot(t, base)
	highlight.Version, highlight.Deliveries = 1, nil
	highlight.Threads[0].Messages = []Message{}
	mergeBothWays(t, highlight, base, base, true)
	syncBlocked(t, highlight, highlight, base)

	id := base.Threads[0].Messages[0].ID
	edit, withdrawn := mergeSnapshot(t, base), mergeSnapshot(t, base)
	mergeAction(t, &edit, "edit", id, "Correction")
	mergeAction(t, &withdrawn, "delete", id, "")
	mergeBothWays(t, base, edit, withdrawn, true)
	undo := mergeSnapshot(t, withdrawn)
	mergeAction(t, &undo, "undo", id, "")
	mergeBothWays(t, withdrawn, undo, withdrawn.SharingCopy(), true)
	purged := mergeSnapshot(t, withdrawn)
	mergeAction(t, &purged, "purge", id, "")
	mergeBothWays(t, withdrawn, undo, purged, true)
	syncBlocked(t, purged, undo.SharingCopy(), purged)
}
