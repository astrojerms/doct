package review

import (
	"reflect"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

const (
	mergePresentationA = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	mergePresentationB = "ZYXWVUTSRQPONMLKJIHGFEDCBA"
)

func mergeSubmit(t *testing.T, f *File, presentation, operation, note string, comments ...DraftComment) {
	t.Helper()
	doc := document.Snapshot{Markdown: []byte("one worker")}
	req := Submission{
		ReviewID: presentation, DocumentID: f.DocumentID, Revision: doc.Revision(), Instance: "live",
		SubmissionID: operation, Author: "Sam", Note: note, Comments: comments,
		Finish: note == "" && len(comments) == 0,
	}
	if _, added, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil || !added {
		t.Fatalf("submit %s: added %v, %v", operation, added, err)
	}
}

func TestPresentationMergeStreams(t *testing.T) {
	legacy := mergeExample(t)
	first, peer := mergeSnapshot(t, legacy), mergeSnapshot(t, legacy)
	mergeSubmit(t, &first, mergePresentationB, "operation-number-1", "shared note",
		DraftComment{Start: 4, Quote: "worker", Body: "withdrawn opener"})
	mergeQuestion(&peer, "question", 2)
	base, _ := mergeBothWays(t, legacy, first, peer, false)
	if base.Version != 4 || !reflect.DeepEqual(base.Deliveries, first.Deliveries) || base.Threads[0].Messages[1].Request == nil {
		t.Fatal("lost delivery or older branch's request")
	}

	// Submission IDs are scoped to their own presentation. Neither an older
	// copy nor a longer delivery stream should resurrect a withdrawn body.
	left, right := mergeSnapshot(t, base), mergeSnapshot(t, base)
	item := base.Deliveries[0].Items[0]
	mergeAction(t, &left, "delete", item.MessageID, "")
	mergeAction(t, &left, "purge", item.MessageID, "")
	mergeSubmit(t, &left, mergePresentationA, "operation-number-1", "separate review",
		DraftComment{Quote: "one", Body: "another question"})
	mergeSubmit(t, &right, mergePresentationB, "operation-number-2", "second round",
		DraftComment{Start: 4, Quote: "worker", Body: "another target"})
	mergeSubmit(t, &right, mergePresentationB, "operation-number-3", "")
	if err := right.Threads[1].Reply("Jo", "independent reply"); err != nil {
		t.Fatal(err)
	}
	merged, data := mergeBothWays(t, base, left, right, false)
	want := []Delivery{base.Deliveries[0], left.Deliveries[1], right.Deliveries[1], right.Deliveries[2]}
	messages := merged.Threads[1].Messages
	if !reflect.DeepEqual(merged.Deliveries, want) || len(messages) != 2 || !messages[0].Deleted || messages[1].Body != "independent reply" {
		t.Fatal("merge lost a delivery, withdrawal or independent change")
	}
	requireAbsent(t, data, "withdrawn opener")

	// Earlier merges can interleave the same streams differently, even
	// around base records. Compare ancestry per presentation, not by index.
	other := mergeSnapshot(t, merged)
	d := other.Deliveries
	d[0], d[1] = d[1], d[0]
	mergeSubmit(t, &other, mergePresentationA, "operation-number-2", "")
	got, _ := mergeBothWays(t, merged, other, merged, false)
	if !reflect.DeepEqual(got.Deliveries, append(want, other.Deliveries[4])) {
		t.Fatal("lost base order or duplicated a shared cursor")
	}
}

func TestPresentationMergeConflicts(t *testing.T) {
	base := mergeExample(t)
	mergeSubmit(t, &base, mergePresentationA, "operation-number-1", "permanent note",
		DraftComment{Quote: "one", Body: "first"}, DraftComment{Start: 4, Quote: "worker", Body: "second"})
	mergeSubmit(t, &base, mergePresentationB, "operation-number-1", "another note")
	for name, rewrite := range map[string]func(*File){
		"note":      func(f *File) { f.Deliveries[0].Note = "replacement" },
		"digest":    func(f *File) { f.Deliveries[0].Digest = digest([]byte("other")) },
		"operation": func(f *File) { f.Deliveries[0].SubmissionID = "operation-rewritten" },
		"section": func(f *File) {
			f.Deliveries[0].Items[1].SectionID = "s0123456789abcdef01234567-1"
		},
		"dropped stream": func(f *File) { f.Deliveries = f.Deliveries[:1] },
		"replaced stream": func(f *File) {
			f.Deliveries = f.Deliveries[:1]
			mergeSubmit(t, f, mergePresentationA, "operation-number-2", "independent addition")
		},
		"downgrade": func(f *File) { f.Version, f.Deliveries = 1, nil },
	} {
		t.Run(name, func(t *testing.T) {
			forged := mergeSnapshot(t, base)
			rewrite(&forged)
			mergeBothWays(t, base, forged, base, true)
			mergeBothWays(t, base, forged, forged, true)
		})
	}
	// Even a structurally valid record cannot appropriate preexisting threads.
	before := mergeSnapshot(t, base)
	before.Version, before.Deliveries = 1, nil
	mergeBothWays(t, before, base, before, true)

	left, right := mergeSnapshot(t, base), mergeSnapshot(t, base)
	mergeSubmit(t, &left, mergePresentationA, "operation-number-2", "")
	mergeSubmit(t, &right, mergePresentationA, "operation-number-3", "another round")
	mergeBothWays(t, base, left, right, true)
}

func TestPresentationMergeSubmittedReplies(t *testing.T) {
	base := mergeExample(t)
	a, b := mergeSnapshot(t, base), mergeSnapshot(t, base)
	reqA, sentA := submitFollowups(t, &a, mergePresentationA)
	reqB, sentB := submitFollowups(t, &b, mergePresentationB)
	mergeAction(t, &a, "edit", sentA.ReplyIDs[0], "updated")
	mergeAction(t, &a, "purge", sentA.ReplyIDs[0], "")
	mergeAction(t, &b, "delete", sentB.ReplyIDs[0], "")
	mergeAction(t, &b, "purge", sentB.ReplyIDs[0], "")
	got, data := mergeBothWays(t, base, a, b, false)
	requireAbsent(t, data, "first private question")
	if got.Version != 6 || len(got.Threads[0].Messages) != 5 ||
		!reflect.DeepEqual(got.Deliveries, []Delivery{a.Deliveries[0], b.Deliveries[0]}) {
		t.Fatal("lost independent replies or changed delivery order")
	}
	for i, req := range []Submission{reqA, reqB} {
		want := []Receipt{sentA, sentB}[i]
		r, write, err := got.Submit(document.Snapshot{}, req, nil)
		if err != nil || write || !reflect.DeepEqual(r, want) {
			t.Fatalf("lost replay after merge: %+v write=%v err=%v", r, write, err)
		}
	}
	next := mergeSnapshot(t, got)
	mergeSubmit(t, &next, mergePresentationA, "finish-after-followups", "")
	extended, _ := mergeBothWays(t, a, got, next, false)
	if !reflect.DeepEqual(extended.Deliveries, next.Deliveries) || len(extended.Threads[0].Messages) != 5 {
		t.Fatal("a common delivery prefix duplicated a contribution or lost finish")
	}
}

func TestPresentationMergeSubmittedReplyPlacement(t *testing.T) {
	doc := document.Snapshot{Markdown: []byte("Red worker writes.\nBlue worker writes.")}
	selectWorker := func(start int) anchor.Anchor {
		t.Helper()
		a, err := anchor.Select(doc.Markdown, doc.Revision(), "worker", &start)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	red, blue := selectWorker(4), selectWorker(24)
	base := NewFile()
	th, err := base.Add(red, "Bo", "Writes")
	if err != nil {
		t.Fatal(err)
	}
	sent := mergeSnapshot(t, base)
	req := Submission{
		ReviewID: storageReview, SubmissionID: storageSend, DocumentID: sent.DocumentID,
		Revision: doc.Revision(), Instance: "live", Author: "Ada",
		Replies: []DraftReply{inspectedReply(&sent, 0, 0, "Which worker writes?")},
	}
	receipt, _, err := sent.Submit(doc, req, nil)
	if err != nil {
		t.Fatal(err)
	}

	// A v1 peer can move the same words without leaving an action. Neither
	// merge direction may present the question as inspected on Blue.
	legacy := mergeSnapshot(t, base)
	legacy.Threads[0].Anchor = blue
	mergeBothWays(t, base, sent, legacy, true)
	syncBlocked(t, base, legacy, sent)
	syncBlocked(t, base, sent, legacy)
	redirected := mergeSnapshot(t, sent)
	redirected.Threads[0].Anchor = blue
	if redirected.Validate() == nil {
		t.Fatal("accepted an unrecorded redirect of the submitted question")
	}
	rejectBatch(t, &redirected, doc, req, ErrPublicationUncertain)

	// A managed move preserves the evidence needed to stop a first-seen
	// continuation. An unrelated ordinary reply must also survive the merge.
	peer := mergeSnapshot(t, base)
	if err := peer.Threads[0].Reply("Ada", req.Replies[0].Body); err != nil {
		t.Fatal(err)
	}
	ordinary, _ := mergeBothWays(t, base, sent, peer, false)
	if ordinary.Reattached(th.ID) || ordinary.Threads[0].Anchor != red || len(ordinary.Threads[0].Messages) != 3 {
		t.Fatal("ordinary reply changed the inspected passage or displaced a message")
	}
	if err := peer.Reattach(&peer.Threads[0], blue); err != nil {
		t.Fatal(err)
	}
	moved, _ := mergeBothWays(t, base, sent, peer, false)
	if !moved.Reattached(th.ID) || moved.Threads[0].Anchor != blue {
		t.Fatal("lost the managed move")
	}
	for _, merged := range []File{ordinary, moved, syncOK(t, base, base, moved, false).Shared} {
		got, write, err := merged.Submit(doc, req, nil)
		if err != nil || write || !reflect.DeepEqual(got, receipt) {
			t.Fatalf("lost original receipt: %+v write=%t err=%v", got, write, err)
		}
	}
}

func TestPresentationMergeAndSyncRejectRewrittenReplies(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Suggestions = nil
	sent := mergeSnapshot(t, base)
	submitFollowups(t, &sent, storageReview)
	for _, field := range []string{"index", "message"} {
		bad := mergeSnapshot(t, sent)
		d, th := &bad.Deliveries[0], &bad.Threads[0]
		ref, msg := &d.Replies[0], &th.Messages[1]
		if field == "index" {
			ref.Index = 1
		} else {
			msg.CreatedAt = msg.CreatedAt.Add(time.Second)
		}
		// Keep each tip locally valid; it must still conflict with the
		// original contribution at this delivery cursor.
		ref.MessageID = d.replyID(ref.Index, th.ID, bad.initialMark(th), msg.CreatedAt)
		msg.ID = ref.MessageID
		mergeBothWays(t, sent, bad, sent, true)
		mergeBothWays(t, sent, bad, bad, true)
		mergeBothWays(t, base, bad, sent, true)
		syncBlocked(t, sent, sent, bad)
		syncBlocked(t, sent, bad, sent)
	}

	// A structurally valid delivery of an ordinary base message is still
	// impossible, even if both branches claim it or the parent has retired.
	base.Threads[0].Messages = sent.Threads[0].Messages
	hidden := mergeSnapshot(t, base)
	mergeAction(t, &hidden, "delete-thread", "topic", "")
	for _, prior := range []File{base, hidden, hidden.SharingCopy()} {
		bad := mergeSnapshot(t, prior)
		bad.Threads = append(bad.Threads, sent.Threads[1])
		bad.Version, bad.Deliveries = 6, sent.Deliveries
		mergeBothWays(t, prior, bad, prior, true)
		mergeBothWays(t, prior, bad, bad, true)
		syncBlocked(t, prior, prior.SharingCopy(), bad)
	}
}
