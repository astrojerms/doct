//go:build linux || darwin

package offline

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

func stopExchange(t *testing.T, point string) (work, hub string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	work, hub = planFixture(t, "initial\n")
	planWrite(t, work, "away\n")
	p := wantPreview(t, work, hub, "ready", "none")
	stop := errors.New("publication interrupted")
	publicationHook = func(at string) error {
		if at == point {
			return stop
		}
		return nil
	}
	defer func() { publicationHook = nil }()
	if _, err := Apply(work, hub, p.Plan, nil); !errors.Is(err, stop) || !errors.Is(err, ErrPending) {
		t.Fatalf("at %s: %v", point, err)
	}
	return work, hub
}

func TestJournalRejectedStageSweep(t *testing.T) {
	work, hub := planFixture(t, "before\n")
	err := withPairs(work, hub, false, func(w, h *pair) error {
		state, err := loadState(w, h)
		checkoutMust(t, err)
		tx := publication{work: w, hub: h, state: state}
		o := &tx.j.Operation
		checkoutMust(t, o.Hub.Outgoing.stage(h, h.Source.Data, 0600))
		checkoutMust(t, o.Hub.Markdown.stage(h, []byte("replacement\n"), 0600))
		checkoutMust(t, o.Work.Sidecar.stage(w, w.Review.Data, 0600))
		checkoutMust(t, o.Next.stage(w, state.File.Data, 0600))

		// Losing hub authority rejects the journal. We can still unlink
		// private payloads even when their parent directories must remain.
		dir := filepath.Dir(hub)
		checkoutMust(t, os.Chmod(dir, 0500))
		defer func() { checkoutMust(t, os.Chmod(dir, 0700)) }()
		if err := tx.saveJournal(); !errors.Is(err, os.ErrPermission) || tx.record != nil {
			t.Fatalf("expected unpublished journal: %v", err)
		}
		checkoutMust(t, w.Root.Absent(journalPath))
		// A separate failure must be reported without deleting a substitute.
		sidecar := filepath.Join(filepath.Dir(work), o.Work.Sidecar.Name)
		planWrite(t, sidecar, "unrelated")
		changed := o.Work.Sidecar.file.Check()
		err = tx.stages((*retained).remove)
		if changed == nil || !errors.Is(err, changed) || os.Geteuid() != 0 && !errors.Is(err, os.ErrPermission) {
			t.Fatalf("missing cleanup error: %v", err)
		}
		for _, r := range []*retained{&o.Hub.Outgoing, &o.Hub.Markdown} {
			if _, err := os.Stat(filepath.Join(dir, r.Name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("hub stage left plaintext: %v", err)
			}
		}
		if data, err := os.ReadFile(sidecar); err != nil || string(data) != "unrelated" {
			t.Fatalf("modified substitute: %v", err)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(work), filepath.Dir(o.Next.Name))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("checkout stage abandoned: %v", err)
		}
		return nil
	})
	checkoutMust(t, err)
}

func TestJournalResumePartialStageSweep(t *testing.T) {
	work, hub := stopExchange(t, "complete")
	data, err := os.ReadFile(filepath.Join(filepath.Dir(work), journalPath))
	checkoutMust(t, err)
	var j journal
	checkoutMust(t, j.decode(data))
	outgoing := filepath.Join(filepath.Dir(hub), j.Operation.Hub.Outgoing.Name)
	unknown := filepath.Join(filepath.Dir(outgoing), "unrelated")
	planWrite(t, unknown, "private")
	if _, err := Recover(work, hub); !errors.Is(err, ErrPending) {
		t.Fatalf("released with unknown stage contents: %v", err)
	}
	if b, err := os.ReadFile(unknown); err != nil || string(b) != "private" {
		t.Fatalf("modified unknown file: %v", err)
	}
	checkoutMust(t, os.Remove(unknown))
	// Simulate a previous sweep that already removed an entire stage
	// and just the payload from another.
	checkoutMust(t, os.Remove(filepath.Join(filepath.Dir(work), filepath.Dir(j.Operation.Next.Name))))
	checkoutMust(t, os.Remove(outgoing))
	if r, err := Recover(work, hub); err != nil || r.State != "recovered" {
		t.Fatalf("resuming cleanup: %+v %v", r, err)
	}
	wantPreview(t, work, hub, "unchanged", "none")
}

func TestJournalUnarmedWriter(t *testing.T) {
	for _, writer := range []string{"sidecar", "checkpoint"} {
		t.Run(writer, func(t *testing.T) {
			work, hub := stopExchange(t, "work-marker")
			// No interlock on the hub yet. Even an inventory-only change
			// must not strand an old reservation or permit its execution.
			if writer == "checkpoint" {
				if _, err := revision.Checkpoint(revision.Options{Path: hub}); err != nil {
					t.Fatal(err)
				}
			} else {
				planWrite(t, review.ReviewPath(hub, "", false), `{"version":1,"document_id":"plan-review","threads":[]}`+"\n")
			}
			got, err := Recover(work, hub)
			if err != nil || got.State != "needs-new-preview" {
				t.Fatalf("recovery: %+v, %v", got, err)
			}
			if current, err := os.ReadFile(hub); err != nil || string(current) != "initial\n" {
				t.Fatalf("source: %q %v", current, err)
			}
			p := wantPreview(t, work, hub, "ready", "none")
			if _, err := Apply(work, hub, p.Plan, nil); err != nil {
				t.Fatal(err)
			}
			wantPreview(t, work, hub, "unchanged", "none")
		})
	}
}

func TestJournalRejectsSubstituteEvidence(t *testing.T) {
	for _, which := range []string{"lost-marker", "same-byte-stage", "same-byte-state"} {
		t.Run(which, func(t *testing.T) {
			work, hub := stopExchange(t, "hub-prepare")
			data, err := os.ReadFile(filepath.Join(filepath.Dir(work), journalPath))
			if err != nil {
				t.Fatal(err)
			}
			var j journal
			if err := j.decode(data); err != nil {
				t.Fatal(err)
			}
			path := review.JournalPath(hub, "", false)
			switch which {
			case "same-byte-stage":
				path = filepath.Join(filepath.Dir(hub), j.Operation.Hub.Markdown.Name)
			case "same-byte-state":
				path = filepath.Join(filepath.Dir(work), statePath)
			}
			held := filepath.Join(filepath.Dir(hub), "held")
			if err := os.Rename(path, held); err != nil {
				t.Fatal(err)
			}
			if which != "lost-marker" {
				b, err := os.ReadFile(held)
				if err != nil {
					t.Fatal(err)
				}
				planWrite(t, path, string(b))
			}
			if r, err := Recover(work, hub); !errors.Is(err, ErrPending) || r.State != "" {
				t.Fatalf("unsafe recovery: %+v %v", r, err)
			}
			if current, err := os.ReadFile(hub); err != nil || string(current) != "initial\n" {
				t.Fatalf("source: %q %v", current, err)
			}
			if err := os.Rename(held, path); err != nil {
				t.Fatal(err)
			}
			if r, err := Recover(work, hub); err != nil || r.State != "recovered" {
				t.Fatalf("restored: %+v %v", r, err)
			}
			wantPreview(t, work, hub, "unchanged", "none")
		})
	}
}
