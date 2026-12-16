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
