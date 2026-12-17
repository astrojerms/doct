//go:build linux || darwin

package e2e

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type historyReceipt struct {
	presentationReceipt
	ReplyIDs []string `json:"reply_ids"`
}

func historyReply(t *testing.T, d draft, p *livePresentation, index int, id, body string) params {
	t.Helper()
	guard := d.detail(t, p.URL, id).control(t, id).Guard
	return params{"index": index, "thread_id": id, "guard": guard, "body": body}
}

func TestPresentationHistoryAcrossGitStorageAndSharing(t *testing.T) {
	isolatePresentation(t)
	p := newLocalProject(t)
	git, _ := newReviewRepository(t, p.draft)
	const sidecar = localDesign + ".doct.json"
	git("add", "--", ".gitattributes", localDesign, sidecar)
	git("commit", "-m", "Initialize discussion")

	git("checkout", "-b", "peer")
	peer := startPresentation(t, p.draft, "", "present", localDesign, "--title", "PrivateSessionTitle")
	comment := func(quote, body string) presentationComment {
		return presentationComment{Start: strings.Index(localSource, quote), Quote: quote, Body: body}
	}
	receipt := peer.submit(t, "operation-number-1", "Sam", "PermanentNote", false,
		comment("worker", "VisibleQuestion"), comment("queue", "PrivateHidden"), comment("one", "PrivatePurged"))
	visible, hidden, purged := receipt.ThreadIDs[0], receipt.ThreadIDs[1], receipt.ThreadIDs[2]
	next := peer.batch("operation-number-2", "Jo", "FollowUpNote", false, comment("queue", "VisibleOpener"))
	next["replies"] = []params{
		historyReply(t, p.draft, peer, 0, hidden, "PrivateHiddenReply"),
		historyReply(t, p.draft, peer, 2, visible, "VisibleFollowUp"),
		historyReply(t, p.draft, peer, 3, purged, "PrivatePurgedReply"),
	}
	sent := decode[historyReceipt](t, peer.request(t, "/api/review", next, 200))
	if sent.Cursor != 2 || len(sent.ReplyIDs) != 3 || len(sent.ThreadIDs) != 1 {
		t.Fatalf("missing mixed delivery: %+v", sent)
	}
	peer.submit(t, "operation-number-3", "Sam", "", true)
	peer.stop(t)
	for _, id := range []string{hidden, purged} {
		c := p.detail(t, localDesign, id).control(t, id)
		p.ok(t, "delete-thread", localDesign, id, "--guard", c.Guard)
	}
	preview := decode[control](t, p.ok(t, "purge", localDesign, purged, "--json"))
	p.ok(t, "purge", localDesign, purged, "--confirm", preview.Guard)
	feedback := func(id string) string { return p.ok(t, "feedback", id, "--json") }
	peerFeed := feedback(peer.ReviewID)
	contains(t, peerFeed, "VisibleQuestion", "PermanentNote", "VisibleFollowUp", sent.ReplyIDs[1], "FollowUpNote", "review.finished")
	exclude(t, peerFeed, "Private", sent.ReplyIDs[0], sent.ReplyIDs[2])
	git("commit", "-am", "Submit and moderate")

	// A new presentation on the common document has its own namespace,
	// even when both clients used the same operation ID at cursor one.
	git("checkout", "main")
	local := startPresentation(t, p.draft, "", "present", localDesign)
	local.submit(t, "operation-number-1", "Lee", "", true)
	local.stop(t)
	localFeed := feedback(local.ReviewID)
	git("commit", "-am", "Finish another presentation")
	git("merge", "--no-edit", "peer")
	if feedback(peer.ReviewID) != peerFeed || feedback(local.ReviewID) != localFeed {
		t.Fatal("Git changed the feedback of an independent presentation")
	}
	type history struct {
		Version    int
		DocumentID string `json:"document_id"`
		Deliveries []map[string]any
	}
	merged := decode[history](t, p.contents(t, sidecar))
	if merged.Version != 6 || merged.DocumentID != p.design || len(merged.Deliveries) != 4 {
		t.Fatal("Git lost a delivery or changed document identity")
	}

	// move checks both files byte for byte. A request in project storage
	// must not downgrade a review or turn an ordinary write into feedback.
	p.setStorage(t, "project")
	p.move(t, p.design, localDesign, "project")
	p.doc(t, p.design, "request", visible, "--to", "sam", "--body", "Please measure")
	p.setStorage(t, "adjacent")
	p.move(t, p.design, localDesign, "adjacent")
	before := p.contents(t, sidecar)
	contains(t, before, "PrivateHidden", "PrivateHiddenReply")
	exclude(t, before, "PrivatePurged", "PrivateSessionTitle")
	if !reflect.DeepEqual(decode[history](t, before), merged) || feedback(peer.ReviewID) != peerFeed || feedback(local.ReviewID) != localFeed {
		t.Fatal("storage round trip or ordinary request rewrote a delivery")
	}

	p.ok(t, "pack", localDesign, "-o", "clean.doct")
	p.ok(t, "unpack", "clean.doct", "-o", "clean")
	p.absentLocal(t, "clean/notes.md.doct.json")
	p.ok(t, "pack", localDesign, "--with-discussions", "-o", "shared.doct")
	p.ok(t, "unpack", "shared.doct", "-o", "shared")
	const copyPath = "shared/notes.md"
	p.ok(t, "reply", copyPath, visible, "--body", "Recipient reply")
	shared := p.contents(t, copyPath+".doct.json")
	exclude(t, shared, "Private", `"saved"`, `"prior"`, p.dir)
	contains(t, shared, "Recipient reply", "Please measure", "VisibleFollowUp", "FollowUpNote", sent.ReplyIDs[0], sent.ReplyIDs[1], sent.ReplyIDs[2])
	if !reflect.DeepEqual(decode[history](t, shared), merged) || p.contents(t, sidecar) != before || p.contents(t, copyPath) != localSource {
		t.Fatal("copy lost delivery evidence or changed the original")
	}
}

func TestPresentationPromoteAndReconcilePurgedReply(t *testing.T) {
	d := sessionProject(t)
	const source = "One worker."
	p := startPresentation(t, d, source, "present")
	first := p.submit(t, "question-before-promotion", "Jo", "", false,
		presentationComment{Start: 4, Quote: "worker", Body: "Who?"})
	id := first.ThreadIDs[0]
	intent := p.batch("followup-before-promotion", "Sam", "Keep this note", false)
	intent["replies"] = []params{historyReply(t, d, p, 0, id, "PrivateFollowUp")}
	sent := decode[historyReceipt](t, p.request(t, "/api/review", intent, 200))
	if sent.Cursor != 2 || len(sent.ReplyIDs) != 1 || sent.ReplyIDs[0] == "" {
		t.Fatalf("missing submitted reply: %+v", sent)
	}
	p.submit(t, "finish-before-promotion", "Sam", "", true)
	p.stop(t)
	d.ok(t, "delete-thread", p.Path, id, "--guard", d.detail(t, p.Path, id).control(t, id).Guard)
	g := decode[control](t, d.ok(t, "purge", p.Path, id, "--json"))
	d.ok(t, "purge", p.Path, id, "--confirm", g.Guard)
	original := draft{dir: filepath.Dir(p.Path)}
	before := original.contents(t, filepath.Base(p.Path)+".doct.json")
	contains(t, before, sent.ReplyIDs[0], "Keep this note")
	exclude(t, before, "PrivateFollowUp")
	s := saved(p).promote(t, d, "promoted")
	s.checkPair(t, source, before)
	q := startPresentation(t, d, "", "resume", s.ReviewID)
	intent["instance"], sent.Instance = q.Instance, q.Instance
	got := decode[historyReceipt](t, q.request(t, "/api/review", intent, 200))
	if !reflect.DeepEqual(got, sent) {
		t.Fatalf("retry changed the original receipt: got %+v, want %+v", got, sent)
	}
	view := q.snapshot(t)
	if len(view.Threads) != 0 || !view.Presentation.Finished || view.Presentation.Cursor != 3 {
		t.Fatal("replay revived a purged discussion or changed finish")
	}
	q.stop(t)
	s.checkPair(t, source, before)
}
