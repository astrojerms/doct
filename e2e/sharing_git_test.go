package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestSharingGitMerge(t *testing.T) {
	d := newDraft(t, "# Design\n\nUse one worker.\n")
	// Do not inherit GIT_DIR, the user's config, hooks or attributes. Run the
	// binary built by TestMain even if another doct is installed on PATH.
	home := t.TempDir()
	runGit := func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = d.dir
		cmd.Env = []string{
			"HOME=" + home, "PATH=" + os.Getenv("PATH"), "DOCT_BINARY=" + binary,
			"GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1",
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := runGit(args...)
		if err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
		return out
	}
	git("init", "--template=", "-b", "main")
	git("config", "--local", "user.name", "Reviewer")
	git("config", "--local", "user.email", "reviewer@example.invalid")
	git("config", "--local", "merge.doct.driver", `"$DOCT_BINARY" merge %O %A %B`)
	git("config", "--local", "merge.doct-base.driver", `"$DOCT_BINARY" merge %O %A %B || { echo 'Conflicting review ancestors' >%A; exit 1; }`)
	git("config", "--local", "merge.doct.recursive", "doct-base")
	d.writeFixture(t, ".gitattributes", "*.doct.json merge=doct\n")
	sidecar := filepath.Base(path) + ".doct.json"
	base := d.json(t, "comment", path, "--quote", "one", "--body", "How many?", "--json")
	id := base.Thread.ID
	proposed := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "two", "--json")).Suggestion
	git("add", "--", path, sidecar, ".gitattributes")
	git("commit", "-m", "Start the review")

	// Both branches append to the same message array. Preserve both replies
	// as well as each branch's independent change to the existing thread.
	git("checkout", "-b", "peer")
	peer := d.json(t, "reply", path, id, "--author", "Sam", "--body", "One is enough.", "--json").Thread
	d.ok(t, "reject", path, proposed.ID)
	git("commit", "-am", "Decline the proposal")
	git("checkout", "main")
	local := d.json(t, "reply", path, id, "--body", "Please measure.", "--json").Thread
	d.ok(t, "assign", path, id, "--to", "Pat")
	git("commit", "-am", "Request measurements")
	git("merge", "--no-edit", "peer")
	got := decode[struct {
		DocumentID string `json:"document_id"`
		Thread     agentThread
	}](t, d.ok(t, "thread", path, id, "--json"))
	th := got.Thread
	proposed.Status = "rejected"
	if got.DocumentID != base.DocumentID || th.ID != id || th.Assignee != "Pat" || !slices.Equal(th.Suggestions, []suggestion{proposed}) ||
		len(base.Thread.Messages) != 1 || len(peer.Messages) != 2 || len(local.Messages) != 2 ||
		len(th.Messages) != 3 || th.Messages[0] != base.Thread.Messages[0] ||
		!slices.Contains(th.Messages[1:], peer.Messages[1]) || !slices.Contains(th.Messages[1:], local.Messages[1]) {
		t.Fatalf("semantic merge lost review data: %+v", got)
	}
	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("merge left uncommitted files: %s", status)
	}

	// Diverging assignments must be resolved by a person. Git should retain
	// all three stages and leave a usable, marker-free local copy on disk.
	ancestor := d.contents(t, sidecar)
	git("checkout", "-b", "handoff")
	d.ok(t, "assign", path, id, "--to", "Sam")
	theirs := d.contents(t, sidecar)
	git("commit", "-am", "Assign Sam")
	git("checkout", "main")
	d.ok(t, "assign", path, id, "--to", "Jo")
	ours := d.contents(t, sidecar)
	git("commit", "-am", "Assign Jo")
	mergeConflict := func(branch string) string {
		t.Helper()
		out, err := runGit("merge", "--no-edit", branch)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Fatalf("expected a Git merge conflict with %s, got %v\n%s", branch, err, out)
		}
		return out
	}
	git("branch", "jo")
	contains(t, mergeConflict("handoff"), "merge conflict", "assignee")
	for stage, want := range map[string]string{":1:": ancestor, ":2:": ours, ":3:": theirs} {
		if git("show", stage+sidecar) != want {
			t.Errorf("lost original sidecar at index stage %s", stage)
		}
	}
	if d.contents(t, sidecar) != ours || d.contents(t, path) != d.source {
		t.Fatal("conflict modified the local discussion or document")
	}

	// Criss-cross: each branch merges the other's original assignment, keeps
	// its own and adds a reply. Neither resolution is a common ancestor.
	d.ok(t, "reply", path, id, "--body", "Jo can take this.")
	ours = d.contents(t, sidecar)
	git("commit", "-am", "Keep Jo")
	git("checkout", "handoff")
	contains(t, mergeConflict("jo"), "merge conflict", "assignee")
	d.ok(t, "reply", path, id, "--body", "Sam has time.")
	theirs = d.contents(t, sidecar)
	git("commit", "-am", "Keep Sam")
	git("checkout", "main")
	bases := git("merge-base", "--all", "main", "handoff")
	contains(t, bases, git("rev-parse", "jo"), git("rev-parse", "handoff^1"))
	mergeConflict("handoff")
	contains(t, git("show", ":1:"+sidecar), "Conflicting review ancestors")
	if git("show", ":2:"+sidecar) != ours || git("show", ":3:"+sidecar) != theirs ||
		d.contents(t, sidecar) != ours || d.contents(t, path) != d.source {
		t.Fatal("criss-cross merge lost a resolution or changed the working copy")
	}
}
