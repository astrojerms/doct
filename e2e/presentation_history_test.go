//go:build linux || darwin

package e2e

import (
	"reflect"
	"strings"
	"testing"
)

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
	peer.submit(t, "operation-number-2", "Sam", "", true)
	peer.stop(t)
	visible, hidden, purged := receipt.ThreadIDs[0], receipt.ThreadIDs[1], receipt.ThreadIDs[2]
	for _, id := range []string{hidden, purged} {
		c := p.detail(t, localDesign, id).control(t, id)
		p.ok(t, "delete-thread", localDesign, id, "--guard", c.Guard)
	}
	preview := decode[control](t, p.ok(t, "purge", localDesign, purged, "--json"))
	p.ok(t, "purge", localDesign, purged, "--confirm", preview.Guard)
	feedback := func(id string) string { return p.ok(t, "feedback", id, "--json") }
	peerFeed := feedback(peer.ReviewID)
	contains(t, peerFeed, "VisibleQuestion", "PermanentNote", "review.finished")
	exclude(t, peerFeed, "Private")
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
	if merged.Version != 4 || merged.DocumentID != p.design || len(merged.Deliveries) != 3 {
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
	contains(t, before, "PrivateHidden")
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
	contains(t, shared, "Recipient reply", "Please measure")
	if !reflect.DeepEqual(decode[history](t, shared), merged) || p.contents(t, sidecar) != before || p.contents(t, copyPath) != localSource {
		t.Fatal("copy lost delivery evidence or changed the original")
	}
}
