package e2e

import (
	"os/exec"
	"testing"
)

func runRevisionEditor(t *testing.T, dir, scenario string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", append([]string{
		"-I", "-B", "revision_editor.py", binary, dir, scenario,
	}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Markdown editor: %v\n%s", err, out)
	}
}

func TestRevisionEditor(t *testing.T) {
	for _, scenario := range []string{"dispatch", "correction", "paste", "discard", "conflict"} {
		t.Run(scenario, func(t *testing.T) {
			runRevisionEditor(t, localProjectDir(t), scenario)
		})
	}

	t.Run("project", func(t *testing.T) {
		p := newLocalProject(t)
		p.setStorage(t, "project")
		p.move(t, p.plan, localPlan, "project")
		runRevisionEditor(t, p.dir, "project", localPlan)
		p.absentLocal(t, localPlan+".doct.json")
	})
}
