//go:build darwin || linux

package project

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// Stop at a precise boundary rather than racing a timer against publication.
func lockedMove(t *testing.T, p *Project) (*migration, func()) {
	t.Helper()
	m, err := p.prepareMigration(moveID)
	moveOK(t, err)
	moveOK(t, p.root.Dir(review.ProjectReviewDir, true))
	unlock, err := p.root.Lock("plan", review.ProjectReviewDir)
	moveOK(t, err)
	return m, unlock
}

func TestMigrationResume(t *testing.T) {
	for _, storage := range []string{Shared, Adjacent} {
		t.Run(storage, func(t *testing.T) {
			f := newMoveFixture(t)
			old, chosen := f.adjacent, f.shared
			if storage == Adjacent {
				moveOK(t, f.open(t, Shared).Migrate(moveID, Shared))
				old, chosen = chosen, old
			}
			func() {
				m, unlock := lockedMove(t, f.open(t, storage))
				defer unlock()
				moveOK(t, m.install())
			}()
			checkMoveFile(t, old, f.data)
			checkMoveFile(t, chosen, f.data)
			info := moveInfo(t, chosen)
			p := f.open(t, storage)
			store, err := p.Store(moveID)
			if err == nil {
				if _, _, err := store.Read(nil); err == nil {
					t.Fatal("ordinary read accepted split storage")
				}
			}
			moveOK(t, p.Migrate(moveID, storage))
			checkMoveFile(t, old, nil)
			checkMoveFile(t, chosen, f.data)
			if !os.SameFile(info, moveInfo(t, chosen)) {
				t.Fatal("resume overwrote a matching destination")
			}
		})
	}
}

func TestMigrationDrift(t *testing.T) {
	for _, phase := range []string{"before publication", "before removal"} {
		for _, change := range []string{"source", "configuration", "original", "destination", "journal", "parent"} {
			t.Run(phase+"/"+change, func(t *testing.T) {
				f := newMoveFixture(t)
				m, unlock := lockedMove(t, f.open(t, Shared))
				defer unlock()
				old := f.data
				var chosen []byte
				commit := m.install
				if phase == "before removal" {
					moveOK(t, m.install())
					chosen = f.data
					commit = m.finish
				}
				changed := []byte("competing data")
				switch change {
				case "source":
					writeMoveFile(t, f.source, changed)
				case "configuration":
					// Even byte-identical settings under a new inode invalidate the binding.
					name := filepath.Join(f.root, Filename)
					config, err := os.ReadFile(name)
					moveOK(t, err)
					writeMoveFile(t, name+".new", config)
					moveOK(t, os.Rename(name+".new", name))
				case "original":
					old = changed
					writeMoveFile(t, f.adjacent, old)
				case "destination":
					chosen = changed
					writeMoveFile(t, f.shared, chosen)
				case "journal":
					writeMoveFile(t, f.source+".doct.txn", changed)
				case "parent":
					original := filepath.Dir(f.shared)
					moveOK(t, os.Rename(original, original+".old"))
					moveOK(t, os.Mkdir(original, 0700))
					if chosen != nil {
						writeMoveFile(t, f.shared, chosen)
					}
				}
				if err := commit(); err == nil {
					t.Fatal("migration committed across a changed binding")
				}
				checkMoveFile(t, f.adjacent, old)
				checkMoveFile(t, f.shared, chosen)
			})
		}
	}
}

func TestMigrationRejectsUnsafeBindings(t *testing.T) {
	for _, tc := range []string{"source link", "hard link", "review directory link", "unsafe destination", "invalid UTF-8", "large source", "large review", "wrong direction", "unknown ID"} {
		t.Run(tc, func(t *testing.T) {
			f := newMoveFixture(t)
			p := f.open(t, Shared)
			id, to := moveID, Shared
			outside := t.TempDir()
			target := filepath.Join(outside, "secret")
			data := []byte("private")
			writeMoveFile(t, target, data)
			switch tc {
			case "source link":
				moveOK(t, os.Remove(f.source))
				moveOK(t, os.Symlink(target, f.source))
			case "hard link":
				moveOK(t, os.Link(f.adjacent, filepath.Join(outside, "alias")))
			case "review directory link":
				moveOK(t, os.Symlink(outside, filepath.Join(f.root, ".doct")))
			case "unsafe destination":
				moveOK(t, os.MkdirAll(filepath.Dir(f.shared), 0700))
				moveOK(t, os.Symlink(target, f.shared))
			case "invalid UTF-8":
				writeMoveFile(t, f.source, []byte{0xff})
			case "large source":
				moveOK(t, os.Truncate(f.source, review.MaxSharedBytes+1))
			case "large review":
				moveOK(t, os.Truncate(f.adjacent, review.MaxSharedBytes+1))
			case "wrong direction":
				to = Adjacent
			case "unknown ID":
				id = "Plan"
			}
			if err := p.Migrate(id, to); err == nil {
				t.Fatal("migration accepted an unsafe binding")
			}
			checkMoveFile(t, target, data)
			if tc == "large review" {
				if moveInfo(t, f.adjacent).Size() != review.MaxSharedBytes+1 {
					t.Fatal("oversized review truncated")
				}
			} else {
				checkMoveFile(t, f.adjacent, f.data)
			}
			if tc == "unsafe destination" {
				got, err := os.Readlink(f.shared)
				moveOK(t, err)
				if got != target {
					t.Fatal("destination link changed")
				}
			} else {
				checkMoveFile(t, f.shared, nil)
			}
		})
	}
}

func TestMigrationRacingGuardedAdjacentWriter(t *testing.T) {
	f := newMoveFixture(t)
	p := f.open(t, Shared)
	doc, err := document.Read(f.source)
	moveOK(t, err)
	moved := errors.New("review moved")
	result := make(chan error, 1)
	go func() {
		result <- review.UpdateChecked(doc, func(id string) error {
			if id != moveID {
				return moved
			}
			return nil
		}, func(file *review.File) (bool, error) {
			return true, file.Threads[0].Reply("Lee", "concurrent reply")
		})
	}()
	moveErr := p.Migrate(moveID, Shared)
	writeErr := <-result
	if writeErr != nil && !errors.Is(writeErr, moved) {
		t.Fatal(writeErr)
	}
	if moveErr != nil {
		// A stale pre-lock snapshot must leave the writer's complete history
		// intact. A fresh explicit move then uses that history.
		if writeErr != nil {
			t.Fatalf("both operations failed: %v; %v", moveErr, writeErr)
		}
		checkMoveFile(t, f.shared, nil)
		moveOK(t, p.Migrate(moveID, Shared))
	}
	checkMoveFile(t, f.adjacent, nil)
	data, err := os.ReadFile(f.shared)
	moveOK(t, err)
	got, err := review.DecodeShared(data)
	moveOK(t, err)
	messages := got.Threads[0].Messages
	if writeErr == nil {
		if len(messages) != 3 || messages[2].Body != "concurrent reply" {
			t.Fatal("lost or duplicated a successful reply")
		}
	} else {
		checkMoveFile(t, f.shared, f.data)
	}
}
