package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newReviewRepository(t *testing.T, d draft) (func(...string) string, func(...string) (string, error)) {
	t.Helper()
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
	return git, runGit
}

func TestSharingGitMerge(t *testing.T) {
	d := newDraft(t, "# Design\n\nUse one worker.\n")
	git, runGit := newReviewRepository(t, d)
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

func TestSharingGitManagedDiscussion(t *testing.T) {
	for _, tc := range []struct {
		name     string
		conflict bool
	}{
		{"independent edits", false},
		{"v1 peer", false},
		{"retained peer", false},
		{"stale undo", true},
		{"divergent edits", true},
		{"edit and withdrawal", true},
		{"delete and reply", true},
		{"reattach and reply", false},
		{"remove and reattach", true},
		{"remove and reattach back", true},
		{"forged parent", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDraft(t, "Use one worker.\n")
			git, runGit := newReviewRepository(t, d)
			sidecar := filepath.Base(path) + ".doct.json"
			first := d.json(t, "comment", path, "--quote", "one", "--body", "WithdrawnPrivate", "--json").Thread
			id, opener := first.ID, first.Messages[0].ID
			act := func(op, target string, args ...string) {
				t.Helper()
				c := d.detail(t, path, id).control(t, target)
				d.ok(t, append([]string{op, path, target, "--guard", c.Guard}, args...)...)
			}
			purge := func(target, scope string) {
				t.Helper()
				guard := d.previewPurge(t, target, scope, "WithdrawnPrivate", "DeletedThreadPrivate")
				d.ok(t, "purge", path, target, "--confirm", guard)
			}
			var second, third, other string
			switch tc.name {
			case "independent edits":
				d.ok(t, "reply", path, id, "--body", "left", "--author", "Sam")
				msgs := d.json(t, "reply", path, id, "--body", "right", "--author", "Jo", "--json").Thread.Messages
				second, third = msgs[1].ID, msgs[2].ID
			case "v1 peer":
				other = d.json(t, "comment", path, "--quote", "worker", "--body", "DeletedThreadPrivate", "--json").Thread.ID
			case "retained peer", "stale undo":
				act("delete", opener)
			}
			ancestor := d.contents(t, sidecar)
			git("add", "--", path, sidecar, ".gitattributes")
			git("commit", "-m", "Shared discussion")
			git("checkout", "-b", "peer")
			switch tc.name {
			case "stale undo":
				d.undo(t, path, d.detail(t, path, id).control(t, opener))
			case "divergent edits", "edit and withdrawal":
				act("edit", opener, "--body", "peer edit")
			case "reattach and reply", "remove and reattach", "remove and reattach back":
				d.ok(t, "reattach", path, id, "--quote", "worker")
				if tc.name == "remove and reattach back" {
					d.ok(t, "reattach", path, id, "--quote", "one")
				}
			default:
				if tc.name == "independent edits" {
					act("edit", third, "--body", "peer correction")
				}
				d.ok(t, "reply", path, id, "--body", "independent reply")
			}
			peer := d.contents(t, sidecar)
			if tc.name == "v1 peer" && decode[struct{ Version int }](t, peer).Version != 1 {
				t.Fatal("expected legacy reply branch")
			}
			git("commit", "-am", "Peer change")
			git("checkout", "main")
			switch tc.name {
			case "independent edits":
				act("delete", opener)
				act("edit", second, "--body", "local correction")
			case "v1 peer":
				act("delete", opener)
				purge(opener, "message")
				act("unhighlight", id)
				c := d.detail(t, path, other).control(t, other)
				d.ok(t, "delete-thread", path, other, "--guard", c.Guard)
				purge(other, "thread")
			case "retained peer", "stale undo":
				purge(opener, "message")
			case "divergent edits":
				act("edit", opener, "--body", "local edit")
			case "edit and withdrawal":
				act("delete", opener)
			case "delete and reply":
				act("delete-thread", id)
			case "reattach and reply":
				d.ok(t, "reply", path, id, "--body", "independent reply")
				d.ok(t, "resolve", path, id)
			case "remove and reattach", "remove and reattach back":
				act("unhighlight", id)
			case "forged parent":
				d.writeFixture(t, sidecar, strings.Replace(ancestor, "WithdrawnPrivate", "fabricated", 1))
				act("edit", opener, "--body", "local edit")
			}
			local := d.contents(t, sidecar)
			git("commit", "-am", "Local change")

			// Keep both branch tips fixed. Each merge starts from the original
			// commit, so both invocations of the driver see the same three files.
			var merged string
			for _, from := range []string{"main", "peer"} {
				to, ours, theirs := "peer", local, peer
				if from == "peer" {
					to, ours, theirs = "main", peer, local
				}
				git("checkout", "--detach", from)
				out, err := runGit("merge", "--no-edit", to)
				if d.contents(t, path) != d.source {
					t.Fatal("merge changed the document")
				}
				if tc.conflict {
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 1 {
						t.Fatalf("expected merge conflict: %v\n%s", err, out)
					}
					contains(t, out, "merge conflict")
					exclude(t, out, "WithdrawnPrivate", "fabricated", "peer edit", "local edit")
					if d.contents(t, sidecar) != ours || git("show", ":1:"+sidecar) != ancestor ||
						git("show", ":2:"+sidecar) != ours || git("show", ":3:"+sidecar) != theirs {
						t.Fatal("conflict replaced an input")
					}
					git("merge", "--abort")
					continue
				}
				if err != nil {
					t.Fatalf("expected clean merge: %v\n%s", err, out)
				}
				stored := d.contents(t, sidecar)
				if merged != "" && merged != stored {
					t.Fatal("reversing branch order changed merged bytes")
				}
				merged = stored
				th := d.detail(t, path, id)
				msgs := th.Messages
				if tc.name == "reattach and reply" {
					th.attached(t, 8, "worker")
					if th.OriginalQuote != "one" || th.Status != "resolved" || len(msgs) != 2 ||
						msgs[0] != first.Messages[0] || msgs[1].Body != "independent reply" {
						t.Fatal("reattachment lost discussion, resolution or independent reply")
					}
					continue
				}
				if len(msgs) < 2 || msgs[0].ID != opener || !msgs[0].Deleted || msgs[0].Body != "" || msgs[len(msgs)-1].Body != "independent reply" {
					t.Fatal("withdrawal was reversed or independent reply lost")
				}
				if tc.name == "independent edits" {
					if len(msgs) != 4 || msgs[1].ID != second || msgs[1].Body != "local correction" || msgs[1].Author != "Sam" ||
						msgs[2].ID != third || msgs[2].Body != "peer correction" || msgs[2].Author != "Jo" ||
						msgs[1].EditedAt.IsZero() || msgs[2].EditedAt.IsZero() || th.control(t, opener).Undo == "" {
						t.Fatal("independent edits lost their identity, attribution or recovery")
					}
				} else {
					exclude(t, stored, "WithdrawnPrivate", "DeletedThreadPrivate")
					if len(msgs) != 2 || th.control(t, opener).Undo != "" {
						t.Fatal("purged recovery or extra messages returned")
					}
					if other != "" {
						d.reject(t, "thread", path, other)
						if !th.Unhighlighted {
							t.Fatal("legacy branch restored the removed mark")
						}
					}
				}
			}
		})
	}
}
