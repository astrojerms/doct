//go:build darwin || linux

package review

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func TestPendingSyncBlocksReviewWriters(t *testing.T) {
	b := newBoundCase(t, false)
	before := storeBytes(t, b.reviewPath)
	marker := SyncMarker("pending exchange", "directory", b.doc.Path)
	if err := os.WriteFile(b.journal, marker, 0600); err != nil {
		t.Fatal(err)
	}
	_, f, err := b.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	base, theirs := b.doc.Path+".base", b.doc.Path+".theirs"
	writeMergeInput(t, base, f)
	f.Threads[0].Assignee = "Ada"
	writeMergeInput(t, theirs, f)
	blocked := func(err error) {
		t.Helper()
		if !errors.Is(err, ErrSyncPending) || !strings.Contains(err.Error(), "doct sync recover") || strings.Contains(err.Error(), "accept") {
			t.Fatalf("expected sync recovery guidance, got %v", err)
		}
		if !bytes.Equal(storeBytes(t, b.journal), marker) || !bytes.Equal(storeBytes(t, b.reviewPath), before) || !bytes.Equal(storeBytes(t, b.doc.Path), b.doc.Markdown) {
			t.Fatal("competing writer changed a pending exchange")
		}
	}
	blocked(Update(b.doc, func(f *File) error { return f.Threads[0].Reply("Ada", "late") }))
	blocked(b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
		return true, f.Threads[0].Reply("Ada", "late")
	}))
	_, err = Accept(b.doc.Path, b.proposal.ID, b.doc.Revision())
	blocked(err)
	_, err = b.AcceptChecked(b.proposal.ID, b.doc.Revision(), AcceptGuard{}, nil)
	blocked(err)
	blocked(Merge(base, b.reviewPath, theirs))
	_, _, err = PresentationID(b.root, b.Path(), false, func() error { return nil })
	blocked(err)
}

func TestAcceptanceCannotReleaseSubstitutedSyncMarker(t *testing.T) {
	b := newBoundCase(t, false)
	before := storeBytes(t, b.reviewPath)
	marker := SyncMarker("exchange", "directory", b.doc.Path)
	_, err := LocalWriter{Path: b.doc.Path}.AcceptChecked(b.proposal.ID, b.doc.Revision(), AcceptGuard{}, func(string) error {
		if _, err := os.Lstat(b.journal); errors.Is(err, os.ErrNotExist) {
			return nil // Initial authorization; replace only once staged.
		} else if err != nil {
			return err
		}
		if err := os.WriteFile(b.journal+".new", marker, 0600); err != nil {
			return err
		}
		return os.Rename(b.journal+".new", b.journal)
	})
	if err == nil || !bytes.Equal(storeBytes(t, b.doc.Path), b.doc.Markdown) ||
		!bytes.Equal(storeBytes(t, b.reviewPath), before) || !bytes.Equal(storeBytes(t, b.journal), marker) {
		t.Fatalf("published acceptance after its journal was replaced: %v", err)
	}
}

func TestPendingSyncBeforeReviewCommit(t *testing.T) {
	b := newBoundCase(t, false)
	before := storeBytes(t, b.reviewPath)
	marker := SyncMarker("exchange", "directory", b.doc.Path)
	err := Update(b.doc, func(f *File) error {
		if err := os.WriteFile(b.journal, marker, 0600); err != nil {
			return err
		}
		return f.Threads[0].Reply("Rae", "late")
	})
	if !errors.Is(err, ErrSyncPending) || !bytes.Equal(storeBytes(t, b.reviewPath), before) || !bytes.Equal(storeBytes(t, b.journal), marker) {
		t.Fatalf("late marker did not protect the review: %v", err)
	}
}
