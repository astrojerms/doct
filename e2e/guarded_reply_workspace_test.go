//go:build linux || darwin

package e2e

import "testing"

func TestGuardedReplyOutsideWorkspace(t *testing.T) {
	p := newLocalProject(t)
	view := p.doc(t, p.design, "comment", "--quote", "worker", "--body", "How many?")
	id := view.Thread.ID
	guard := view.Thread.control(t, id).Guard
	p.setStorage(t, "project")
	p.move(t, p.design, localDesign, "project")
	before := p.contents(t, localReview(p.design))

	// A valid guard cannot select workspace storage from a plain file path,
	// and workspace commands must not gain the editor's new reply options.
	p.reject(t, "reply", localDesign, id, "--revision", view.Revision, "--guard", guard, "--body-stdin")
	p.absentLocal(t, localDesign+".doct.json")
	args := []string{"workspace", ".", "doc", p.design, "reply", id, "--revision", view.Revision}
	p.reject(t, append(args, "--guard", guard, "--body-stdin")...)
	p.reject(t, append(args, "--guard", guard, "--body", "PrivateDraft")...)
	if p.contents(t, localReview(p.design)) != before || p.contents(t, localDesign) != localSource {
		t.Fatal("local-only reply changed the workspace document")
	}
	ordinary := p.doc(t, p.design, "reply", id, "--revision", view.Revision, "--body", "One.")
	if m := ordinary.Thread.Messages; len(m) != 2 || m[1].Body != "One." {
		t.Fatalf("ordinary workspace reply: %+v", ordinary.Thread)
	}
}
