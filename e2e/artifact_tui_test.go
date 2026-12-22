//go:build linux

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func artifactTerminal(t *testing.T, d draft, scenario string, args ...string) *exec.Cmd {
	t.Helper()
	return exec.CommandContext(t.Context(), "python3", append([]string{
		"-I", "-B", "artifact_tui.py", binary, d.dir, scenario,
	}, args...)...)
}

func TestArtifactTUI(t *testing.T) {
	d := newDraft(t, "# Café\n\n~~~mermaid\nflowchart LR\n%% id: route\n%% edge: retry\nA[Run] --> B[Run]\n~~~\n\n"+
		"~~~mermaid\nsequenceDiagram\n%% id: workers\nparticipant W as Worker\nW->>Q: Ready\n~~~\n")
	if out, err := artifactTerminal(t, d, "discussion", d.serve(t)).CombinedOutput(); err != nil {
		t.Fatalf("terminal discussion: %v\n%s", err, out)
	}
}

func TestTechnicalArtifactTUI(t *testing.T) {
	const source = "# Café Queue\r\n\r\n<!-- id: timing -->\r\n```chart-csv\r\nid,label,value\r\nhit,Hit,12\r\nmiss,Délai,28\r\n```\r\n"
	d := newDraft(t, source)
	if out, err := artifactTerminal(t, d, "technical").CombinedOutput(); err != nil {
		t.Fatalf("terminal technical member: %v\n%s", err, out)
	}
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--json"))
	parent := choice(t, source, view.Artifacts, "code", "```chart-csv")
	member := choice(t, source, parent.Elements, "chart-value", "miss,Délai,28")
	result := decode[artifactResult](t, d.ok(t, "threads", path, "--json"))
	if len(result.Threads) != 1 {
		t.Fatalf("wrong technical discussion count: %+v", result.Threads)
	}
	thread := result.Threads[0]
	thread.original(t, member, source, view.Revision)
	thread.Location.check(t, "attached", member.Start, member.End)
}
func TestArtifactTUIRegions(t *testing.T) {
	s := newAccess(t)
	example := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "docs", "examples", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const asset = "img/queue.svg"
	s.edit(t, example("queue.md"))
	if err := os.Mkdir(filepath.Join(s.dir, "img"), 0700); err != nil {
		t.Fatal(err)
	}
	image := example(asset)
	s.writeFixture(t, asset, image)
	run := func(scenario, token string) {
		t.Helper()
		cmd := artifactTerminal(t, s.draft, scenario, asset)
		cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+token)
		out, err := cmd.CombinedOutput()
		s.noSecrets(t, string(out))
		if err != nil {
			t.Fatalf("%s terminal: %v\n%s", scenario, err, out)
		}
	}
	run("offline", "")
	s.start(t, "127.0.0.1", "--asset", asset)
	run("commenter", s.commenter)
	before := s.contents(t, path+".doct.json")
	s.noSecrets(t, before)
	run("reader", s.reader)
	if s.contents(t, path+".doct.json") != before || s.contents(t, path) != s.source || s.contents(t, asset) != image {
		t.Fatal("reader changed the review or a discussion changed its source or image")
	}
}
