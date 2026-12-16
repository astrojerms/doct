//go:build linux

package e2e

import (
	"os/exec"
	"testing"
)

func TestArtifactQueueTUI(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "# Café\n\n```mermaid\nsequenceDiagram\n%% id: dispatch\n"+
		"participant W as Worker\nparticipant Q as Queue\nW->>Q: Claim\n```\n\n"+
		"<!-- id: panel -->\n![Status](panel.png)\n\nCheck")
	d.writeFixture(t, "panel.png", planPNG(t, 2))
	p := startPresentation(t, d, "", "present", path, "--author", "Ada", "--asset", "panel.png")
	// Drop the receipt, not the write. The original typed submission must be
	// retried verbatim even after the reviewer sees a new source revision.
	target := interruptPresentationTUI(t, p.URL, "lost_send")
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "artifact_queue.py", binary,
		target, p.Path, p.ReviewID, p.Revision)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("terminal artifact review: %v\n%s", err, out)
	}
}
