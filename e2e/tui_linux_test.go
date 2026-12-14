package e2e

import (
	"os/exec"
	"testing"
)

func TestTUI(t *testing.T) {
	for _, scenario := range []string{
		"offline", "utf8", "paste", "editor", "reader_failure", "connected",
		"author", "discussion", "live_discussion", "stale", "purge",
	} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "python3", "-I", "tui.py", binary, t.TempDir(), scenario)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("terminal session: %v\n%s", err, out)
			}
		})
	}
}
