package e2e

import (
	"os/exec"
	"testing"
)

func TestOnboardingDemoTUI(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "demo.py", binary)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("terminal demo: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
