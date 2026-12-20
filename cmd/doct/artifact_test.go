package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/artifact"
)

func artifactList(t *testing.T, args ...string) agentops.ArtifactsResult {
	t.Helper()
	var r agentops.ArtifactsResult
	if err := json.Unmarshal([]byte(invoke(t, append(args, "--json")...)), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func targetJSON(t *testing.T, target artifact.Target) string {
	t.Helper()
	data, err := json.Marshal(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func rejectArtifactCommand(t *testing.T, args ...string) {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, &out); err == nil || out.Len() != 0 {
		t.Fatalf("%q: expected failure with no output, got %v and %q", args, err, out.String())
	}
}

func TestArtifactCommentRequiresOneSelectionAndExactBinding(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Lee")
	const path = "plan.md"
	const source = "<!-- id: panel -->\n```go\nold()\n```\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	view := artifactList(t, "artifacts", path)
	if view.Path != path || view.DocumentID != "" || view.Instance != "" || view.Revision == "" || len(view.Artifacts) != 1 || view.Artifacts[0].Target.Kind != "artifact" {
		t.Fatalf("unexpected discovery: %+v", view)
	}
	target := targetJSON(t, view.Artifacts[0].Target)
	rev := "--revision=" + view.Revision
	const empty = "--expected-document-id="
	for _, flags := range [][]string{
		{"--target", target, rev}, {"--target", target, empty},
		{"--target", target, rev, empty, "--start=0"}, {"--target", target, rev, empty, "--quote=old"},
		{"--target", target, rev, empty, "--instance=other"}, {"--target", target, rev, empty, empty},
		{"--target", target, rev, empty, "--target", target}, {"--target", target, rev, "--expected-document-id=wrong"},
		{"--target", target, "--revision=old", empty}, {"--quote=old", empty},
		{"--target=null", rev, empty}, {"--target", target + " {}", rev, empty},
		{"--target", `{"kind":"artifact",` + target[1:], rev, empty},
		{"--target", `{"label":"old",` + target[1:], rev, empty},
		{"--target", target, rev, empty, "--asset=missing.svg"},
	} {
		rejectArtifactCommand(t, append([]string{"comment", path, "--body=Question", "--json"}, flags...)...)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discovery or rejection initialized a review: %v", err)
	}
	added := discussionResult(t, "comment", path, "--target="+target, rev, "--expected-document-id", "", "--body=Question")
	if added.DocumentID == "" || added.Thread == nil || added.Thread.Target != view.Artifacts[0].Target || added.Thread.Anchor.Revision != view.Revision {
		t.Fatalf("wrong initial selection: %+v", added)
	}
	before := invoke(t, "threads", path, "--json")
	rejectArtifactCommand(t, "reattach-candidates", path, added.Thread.ID, "--json")
	rejectArtifactCommand(t, "comment", path, "--target", target, rev, empty, "--body=Stale")
	if after := invoke(t, "threads", path, "--json"); before != after {
		t.Fatalf("explicit empty expectation replaced after initialization: %s", after)
	}
}

func TestArtifactOutputAfterMoveAndLoss(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Jo")
	const path = "design.md"
	const diagram = "```mermaid\nflowchart LR\n%% id: choices\nA[Run] --> B[Run]\n```\n"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(diagram)
	v := artifactList(t, "artifacts", path)
	if len(v.Artifacts) != 1 {
		t.Fatalf("missing diagram: %+v", v)
	}
	listing := invoke(t, "artifacts", path)
	var edge artifact.Target
	for _, part := range v.Artifacts[0].Elements {
		if !strings.Contains(listing, part.Key) || !strings.Contains(listing, part.Kind) {
			t.Fatalf("missing %s %q in %q", part.Kind, part.Key, listing)
		}
		if part.Kind == "edge" {
			edge = part.Target
		}
	}
	if edge.IsZero() {
		t.Fatal("missing selectable edge")
	}
	posted := discussionResult(t, "comment", path, "--target", targetJSON(t, edge), "--body=Why?", "--expected-document-id=", "--revision", v.Revision)
	id := posted.Thread.ID
	write("# Café\n\n" + strings.Replace(diagram, "A[Run]", "A[Start here]", 1))
	current := discussionResult(t, "thread", path, id)
	if current.Thread.Location.State != "attached" || current.Thread.Target != edge || !strings.Contains(current.Thread.CurrentQuote, "Start here") || current.Thread.Anchor != posted.Thread.Anchor {
		t.Fatalf("wrong current evidence: %+v", current.Thread)
	}
	for _, args := range [][]string{{"thread", path, id}, {"threads", path}, {"changes", path}} {
		text := invoke(t, args...)
		for _, part := range []string{v.Revision, current.Revision, "Run", "Start here", edge.Artifact.Key, edge.Element} {
			if !strings.Contains(text, part) {
				t.Fatalf("missing %q from %s: %q", part, args[0], text)
			}
		}
	}
	write(diagram + "\n" + diagram)
	if text := invoke(t, "artifacts", path); !strings.Contains(text, "unavailable") {
		t.Fatalf("duplicate choices offered without warning: %q", text)
	}
	if text := invoke(t, "thread", path, id); !strings.Contains(text, "ambiguous") || !strings.Contains(text, "unplaced") || !strings.Contains(text, edge.Element) {
		t.Fatalf("lost uncertainty or identity: %q", text)
	}
	write("No diagram.\n")
	if open := artifactList(t, "artifacts", path); open.Artifacts == nil || len(open.Artifacts) != 0 || open.DocumentID != posted.DocumentID {
		t.Fatalf("empty inventory lost binding: %+v", open)
	}
	answer := discussionResult(t, "reply", path, id, "--body=Because.")
	if answer.Thread.Target != edge || answer.Thread.Location.State != "detached" || answer.Thread.Location.Reason == "" || answer.Thread.Location.Start != nil || answer.Thread.CurrentQuote != "" || len(answer.Thread.Messages) != 2 {
		t.Fatalf("unplaced reply redirected or lost: %+v", answer.Thread)
	}
}

func TestWorkspaceArtifactIdentityAndTerminalOutput(t *testing.T) {
	const code = "<!-- id: panel -->\n```go\nrun()\x1b[2J\n```\n"
	r := workspaceReview(t, code)
	prefix := []string{"workspace", ".", "doc", r.DocumentID}
	v := artifactList(t, append(prefix, "artifacts")...)
	if v.DocumentID != r.DocumentID || len(v.Artifacts) != 1 {
		t.Fatalf("unexpected workspace discovery: %+v", v)
	}
	target := v.Artifacts[0].Target
	args := append(prefix, "comment", "--target", targetJSON(t, target), "--revision", v.Revision, "--body=Review this")
	rejectArtifactCommand(t, append(args, "--expected-document-id=other")...)
	post := discussionResult(t, args...)
	if post.DocumentID != r.DocumentID || post.Thread.Target != target {
		t.Fatalf("wrong workspace comment: %+v", post)
	}
	for _, cmd := range [][]string{append(prefix, "artifacts"), append(prefix, "thread", post.Thread.ID), {"workspace", ".", "search", "--query=Review"}} {
		text := invoke(t, cmd...)
		if !strings.Contains(text, target.Artifact.Key) || !strings.Contains(text, r.DocumentID) || strings.ContainsAny(text, "\x1b\r") {
			t.Fatalf("incomplete or unsafe workspace output: %q", text)
		}
	}
}

func TestArtifactImageGrantsAreExplicitPerCommand(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("checked image grants require Linux or macOS")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("DOCT_AUTHOR", "Jo")
	if err := os.Mkdir("design", 0700); err != nil {
		t.Fatal(err)
	}
	const path = "design/notes.md"
	const drawing = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`
	for file, data := range map[string]string{path: "![First](a.svg) ![Second](b.svg)", "design/a.svg": drawing, "design/b.svg": drawing, "design/private.svg": drawing} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out := invoke(t, "artifacts", path, "--asset=a.svg", "--asset", "b.svg", "--asset=private.svg", "--json")
	var v agentops.ArtifactsResult
	if err := json.Unmarshal([]byte(out), &v); err != nil || len(v.Artifacts) != 2 || strings.Contains(out, "private.svg") || strings.Contains(out, "base64") {
		t.Fatalf("wrong disclosure: %v, %q", err, out)
	}
	for i, name := range []string{"a.svg", "b.svg"} {
		im := v.Artifacts[i].Image
		if im.Path != name || im.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(drawing))) {
			t.Fatalf("wrong grant: %+v", im)
		}
	}
	b := v.Artifacts[1]
	region := artifact.Target{Kind: "region", Artifact: b.Target.Artifact, Image: b.Image, Rect: artifact.Rect{X: 5000, Width: 5000, Height: 5000}}
	args := []string{"comment", path, "--body=Why here?", "--target", targetJSON(t, region), "--revision", v.Revision, "--expected-document-id="}
	rejectArtifactCommand(t, args...)
	rejectArtifactCommand(t, append(args, "--asset=a.svg")...)
	post := discussionResult(t, append(args, "--asset=b.svg")...)
	if post.Thread.Target != region || post.Thread.Location.State != "attached" {
		t.Fatalf("wrong region: %+v", post.Thread)
	}
	for _, cmd := range [][]string{{"thread", path, post.Thread.ID}, {"threads", path, "--open"}} {
		without := invoke(t, cmd...)
		with := invoke(t, append(cmd, "--asset", "b.svg")...)
		if !strings.Contains(without, "unplaced") || !strings.Contains(with, "attached") || !strings.Contains(with, "5000") || !strings.Contains(without, b.Image.SHA256) {
			t.Fatalf("expected explicit verification: %q then %q", without, with)
		}
	}
	rejectArtifactCommand(t, "reply", path, post.Thread.ID, "--body=Changed?", "--asset=b.svg")
}
