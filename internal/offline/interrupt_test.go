//go:build linux || darwin

package offline

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

const (
	interruptBase    = "# Design\nDraft\nScope\nLeft\nDetails\nRight\n"
	interruptWork    = "# Design\nOffline wording\nScope\nAda's edit\nDetails\nRight\n"
	interruptHub     = "# Design\nTeam wording\nScope\nLeft\nDetails\nBo's edit\n"
	interruptMerged  = "# Design\nOffline wording\nScope\nAda's edit\nDetails\nBo's edit\n"
	interruptPrivate = "earlier private draft of opener"
)

type interruptCase struct {
	work, hub        string
	plan             Result
	choices          map[string]string
	previous, latest string
	proposal         string
	messages         map[string]review.Message
}

func interruptCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func interruptWrite(t *testing.T, path, text string) {
	t.Helper()
	interruptCheck(t, os.WriteFile(path, []byte(text), 0600))
}

func interruptRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	interruptCheck(t, err)
	return data
}

func interruptChoices(p Result) map[string]string {
	choices := make(map[string]string, len(p.Conflicts))
	for _, c := range p.Conflicts {
		if c.Kind == "source" {
			choices[c.ID] = "work"
		} else {
			choices[c.ID] = "hub"
		}
	}
	return choices
}

func newInterruptCase(t *testing.T) *interruptCase {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	interruptCheck(t, err)
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	x := &interruptCase{hub: filepath.Join(root, "team", "design.md"), messages: make(map[string]review.Message)}
	interruptCheck(t, os.Mkdir(filepath.Dir(x.hub), 0700))
	interruptWrite(t, x.hub, interruptBase)
	doc, err := document.Read(x.hub)
	interruptCheck(t, err)
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "Design", nil)
	interruptCheck(t, err)
	interruptCheck(t, review.Update(doc, func(f *review.File) error {
		thread, err := f.Add(a, "Lee", interruptPrivate)
		if err != nil {
			return err
		}
		s, err := thread.Suggest(a, "Lee", "Plan")
		if err != nil {
			return err
		}
		x.proposal = s.ID
		control := f.Controls(thread, review.Access{})[1]
		_, err = f.Manage("edit", control.ID, control.Guard, "", "Which design?", review.Access{})
		return err
	}))
	out, err := Checkout(x.hub, filepath.Join(root, "ada"))
	interruptCheck(t, err)
	x.work = out.Work

	// The hub's checkpoint predates its external edit. The checkout already
	// has its outgoing bytes recorded, so only the hub needs a before entry.
	prior, err := revision.Checkpoint(revision.Options{Path: x.hub})
	interruptCheck(t, err)
	interruptWrite(t, x.hub, interruptHub)
	interruptWrite(t, x.work, interruptWork)
	latest, err := revision.Checkpoint(revision.Options{Path: x.work})
	interruptCheck(t, err)
	x.previous, x.latest = prior.Entry.ID, latest.Entry.ID
	for _, path := range []string{x.work, x.hub} {
		doc, err := document.Read(path)
		interruptCheck(t, err)
		interruptCheck(t, review.Update(doc, func(f *review.File) error {
			thread := &f.Threads[0]
			name := "ada"
			if path == x.hub {
				name = "bo"
				if err := thread.Suggestions[0].Reject(); err != nil {
					return err
				}
			}
			if err := thread.Assign(name); err != nil {
				return err
			}
			if err := thread.Reply(name, "Agreed"); err != nil {
				return err
			}
			for _, m := range thread.Messages {
				x.messages[m.ID] = m
			}
			return nil
		}))
	}
	x.plan, err = Preview(x.work, x.hub)
	interruptCheck(t, err)
	if x.plan.State != "conflicts" || len(x.plan.Conflicts) != 2 {
		t.Fatalf("expected wording and assignment decisions: %+v", x.plan)
	}
	x.choices = interruptChoices(x.plan)
	_, err = Defer(x.work, x.hub, x.plan.Plan)
	interruptCheck(t, err)
	return x
}

// Kill the test process inside the real operation. No deferred cleanup runs,
// and a second crash in Recover starts with nothing but the files on disk.
func (x *interruptCase) crash(t *testing.T, operation, stage string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInterruptPublication$", "--", "interrupt", operation, stage, x.work, x.hub)
	out, err := cmd.CombinedOutput()
	var exited *exec.ExitError
	if !errors.As(err, &exited) || exited.ExitCode() != 83 {
		t.Fatalf("%s did not reach %s: %v\n%s", operation, stage, err, out)
	}
}

func TestInterruptPublication(t *testing.T) {
	if args := flag.Args(); len(args) == 5 && args[0] == "interrupt" {
		stage, work, hub := args[2], args[3], args[4]
		publicationHook = func(at string) error {
			if at == stage {
				os.Exit(83)
			}
			return nil
		}
		if args[1] == "apply" {
			p, err := Preview(work, hub)
			interruptCheck(t, err)
			_, err = Apply(work, hub, p.Plan, interruptChoices(p))
			t.Fatalf("apply returned: %v", err)
		}
		_, err := Recover(work, hub)
		t.Fatalf("recover returned: %v", err)
	}

	for _, stage := range []string{
		"before-journal", "journal", "work-marker", "hub-marker", "hub-prepare", "work-prepare",
		"hub-rename", "hub-source", "hub-finish", "hub-review",
		"work-rename", "work-source", "work-finish", "work-review",
		"state", "complete", "hub-release", "work-release", "released",
	} {
		t.Run(stage, func(t *testing.T) {
			x := newInterruptCase(t)
			before := x.pairs(t)
			x.crash(t, "apply", stage)
			pending := x.pairs(t)
			if stage == "journal" {
				// This includes all unpublished stages as well as the journal.
				interruptCheck(t, filepath.WalkDir(filepath.Dir(x.work), func(path string, d os.DirEntry, err error) error {
					if err == nil && !d.IsDir() && bytes.Contains(interruptRead(t, path), []byte(interruptPrivate)) {
						t.Fatalf("hub-only undo data staged in %s", path)
					}
					return err
				}))
			}
			p, err := Preview(x.work, x.hub)
			switch stage {
			case "before-journal":
				before.unchanged(t)
				if err != nil || p.Plan != x.plan.Plan || p.Deferral != "current" {
					t.Fatalf("failed start lost the deferred plan: %+v, %v", p, err)
				}
				_, err = Apply(x.work, x.hub, x.plan.Plan, x.choices)
				interruptCheck(t, err)
			case "released": // lost success response
				if err != nil || p.State != "unchanged" {
					t.Fatalf("completed exchange not recognized: %+v, %v", p, err)
				}
			default:
				if !errors.Is(err, ErrPending) || !strings.Contains(err.Error(), "recover") || p.Plan != "" {
					t.Fatalf("missing recovery guidance: %+v, %v", p, err)
				}
				x.recover(t, "recovered")
			}
			// Don't replace files that already reached their final state.
			for path, f := range before {
				if bytes.Equal(f.data, pending[path].data) {
					delete(pending, path)
				}
			}
			pending.unchanged(t)
			x.checkComplete(t)
		})
	}
}

type interruptFile struct {
	data []byte
	info os.FileInfo
}

type interruptFiles map[string]interruptFile

func (files interruptFiles) capture(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	interruptCheck(t, err)
	files[path] = interruptFile{interruptRead(t, path), info}
}

func (x *interruptCase) pairs(t *testing.T) interruptFiles {
	t.Helper()
	files := interruptFiles{}
	for _, path := range []string{x.work, x.hub} {
		files.capture(t, path)
		files.capture(t, review.ReviewPath(path, "", false))
	}
	return files
}

func (files interruptFiles) unchanged(t *testing.T) {
	t.Helper()
	for path, f := range files {
		info, err := os.Stat(path)
		interruptCheck(t, err)
		if !os.SameFile(info, f.info) || !bytes.Equal(f.data, interruptRead(t, path)) {
			t.Fatalf("unexpected rewrite of %s", path)
		}
	}
}

func interruptOutgoing(t *testing.T, path, want string) {
	t.Helper()
	opts := revision.Options{Path: path}
	h, err := revision.History(opts)
	interruptCheck(t, err)
	if !h.Interrupted || len(h.Entries) == 0 {
		t.Fatalf("missing pending history for %s: %+v", path, h)
	}
	last, err := revision.Show(opts, h.Entries[len(h.Entries)-1].ID)
	interruptCheck(t, err)
	if last.Version.Markdown != want {
		t.Fatalf("outgoing version = %q, want %q", last.Version.Markdown, want)
	}
}

func (x *interruptCase) recover(t *testing.T, want string) {
	t.Helper()
	r, err := Recover(x.work, x.hub)
	if err != nil || r.State != want {
		t.Fatalf("recover = %+v, %v; want %s", r, err, want)
	}
}

func (x *interruptCase) checkComplete(t *testing.T) {
	t.Helper()
	files := x.pairs(t)
	p, err := Preview(x.work, x.hub)
	if err != nil || p.State != "unchanged" || p.Deferral != "none" {
		t.Fatalf("unexpected next preview: %+v, %v", p, err)
	}
	r, err := Apply(x.work, x.hub, p.Plan, nil)
	if err != nil || r.State != "unchanged" {
		t.Fatalf("repeat = %+v, %v", r, err)
	}
	files.unchanged(t)
	x.checkPairs(t, interruptMerged)
	x.checkHistory(t, x.hub, interruptBase, interruptHub, interruptMerged)
	x.checkHistory(t, x.work, interruptWork, interruptMerged)
}

func (x *interruptCase) checkPairs(t *testing.T, want string) {
	t.Helper()
	for _, path := range []string{x.work, x.hub} {
		if got := string(interruptRead(t, path)); got != want {
			t.Fatalf("%s: got %q, want %q", path, got, want)
		}
		file, err := review.Load(path)
		interruptCheck(t, err)
		if file.DocumentID != x.plan.DocumentID || len(file.Threads) != 1 {
			t.Fatalf("unexpected review at %s: %+v", path, file)
		}
		thread := &file.Threads[0]
		if thread.Assignee != "bo" || len(thread.Suggestions) != 1 || thread.Suggestions[0].ID != x.proposal || thread.Suggestions[0].Status != "rejected" {
			t.Fatalf("lost or replayed decision: %+v", thread)
		}
		if len(thread.Messages) != len(x.messages) {
			t.Fatalf("missing or duplicated messages: %+v", thread.Messages)
		}
		for _, m := range thread.Messages {
			original := x.messages[m.ID]
			if original.Author != m.Author || original.Body != m.Body || !original.CreatedAt.Equal(m.CreatedAt) {
				t.Fatalf("unexpected message: %+v", m)
			}
		}
		if undo := file.Controls(thread, review.Access{})[1].Undo; (undo != "") != (path == x.hub) {
			t.Fatalf("opener recovery must remain only at hub: %s", path)
		}
	}
}

func (x *interruptCase) checkHistory(t *testing.T, path string, want ...string) {
	t.Helper()
	opt := revision.Options{Path: path}
	h, err := revision.History(opt)
	interruptCheck(t, err)
	first := x.previous
	if path == x.work {
		first = x.latest
	}
	if h.Interrupted || h.IncompleteStaging || len(h.Entries) != len(want) || h.Entries[0].ID != first {
		t.Fatalf("%s: expected %d versions starting at %s, got %+v", path, len(want), first, h)
	}
	for i, e := range h.Entries {
		shown, err := revision.Show(opt, e.ID)
		interruptCheck(t, err)
		if shown.Version.Markdown != want[i] || len(e.Images) != 0 || want[i] == interruptMerged && e.Kind != "sync" {
			t.Fatalf("%s: version %d = %+v, %q; want %q", path, i, e, shown.Version.Markdown, want[i])
		}
	}
}
