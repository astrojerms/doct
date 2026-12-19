//go:build darwin || linux

package preferences

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/astrojerms/doct/internal/boundfs"
)

func refusePass(t *testing.T, document, review, author, code string) {
	t.Helper()
	r, data, err := UnlockPass(document, review, author, code)
	if !errors.Is(err, ErrUnlockPass) || r != nil || data != nil {
		t.Fatalf("expected no pass and a restore failure, got error %v", err)
	}
}

func TestComparisonPassesStayApartFromReviewDrafts(t *testing.T) {
	drafts := recoveryProfile(t)
	passes := filepath.Join(filepath.Dir(drafts), "passes")
	draft, draftCode := saveRecovery(t, testDraft)

	pass, passCode, err := ProtectPass(testDocument, testReview, testAuthor)
	recoveryMust(t, err)
	recoveryMust(t, pass.Save([]byte(`{"revision":"pass"}`)))
	entries, err := os.ReadDir(passes)
	recoveryMust(t, err)
	if len(entries) != 1 {
		t.Fatal("expected exactly one pass record in its own directory")
	}
	if info, err := os.Lstat(passes); err != nil || info.Mode() != os.ModeDir|0700 {
		t.Fatalf("pass directory must be private, got %v %v", info, err)
	}

	// No code opens the other kind of record, even with the same binding.
	refusePass(t, testDocument, testReview, testAuthor, draftCode)
	refuseUnlock(t, testReview, testDocument, testAuthor, passCode)

	// Discarding or losing a pass leaves the draft untouched, and vice versa.
	restored, data, err := UnlockPass(testDocument, testReview, testAuthor, passCode)
	recoveryMust(t, err)
	if string(data) != `{"revision":"pass"}` {
		t.Fatal("restored different pass")
	}
	recoveryMust(t, restored.Discard())
	unlockRecovery(t, draftCode, testDraft)
	refusePass(t, testDocument, testReview, testAuthor, passCode)
	recoveryMust(t, draft.Discard())
}

func TestComparisonPassUncertainPublication(t *testing.T) {
	recoveryProfile(t)
	pass, code, err := ProtectPass(testDocument, "", testAuthor)
	recoveryMust(t, err)
	recoveryMust(t, pass.Save([]byte("first")))
	old, _, err := UnlockPass(testDocument, "", testAuthor, code)
	recoveryMust(t, err)
	recoveryMust(t, pass.Save([]byte("second")))

	// A failed sync after rename returns the new file AND an error. Feed
	// this result to a handle still comparing against the old generation.
	err = old.locked(false, func(root *boundfs.Root) error {
		file, err := old.read(root)
		if err != nil {
			return err
		}
		return old.saveResult(2, file, syscall.EIO)
	})
	if !errors.Is(err, ErrRecoveryUncertain) || !errors.Is(err, syscall.EIO) {
		t.Fatalf("lost post-rename failure: %v", err)
	}
	recoveryMust(t, old.Save([]byte("third")))
	_, data, err := UnlockPass(testDocument, "", testAuthor, code)
	recoveryMust(t, err)
	if string(data) != "third" {
		t.Fatal("save after uncertain publication lost the checkpoint")
	}
	recoveryMust(t, old.Discard())
	refusePass(t, testDocument, "", testAuthor, code)
}

func TestComparisonPassExactBinding(t *testing.T) {
	recoveryProfile(t)
	// Outside a presentation the review ID is empty, and stays distinct.
	pass, code, err := ProtectPass(testDocument, "", testAuthor)
	recoveryMust(t, err)
	recoveryMust(t, pass.Save([]byte("kept")))
	refusePass(t, testDocument, testReview, testAuthor, code)
	refusePass(t, testDocument+"2", "", testAuthor, code)
	refusePass(t, testDocument, "", "zoë Reviewer ", code)
	refusePass(t, testDocument, "", testAuthor, code[1:]+"A")
	refusePass(t, testDocument, "", testAuthor, "")
	if _, _, err := ProtectPass(testDocument, "", " "); !errors.Is(err, ErrUnlockPass) {
		t.Fatal("enrolled a pass without a reviewer")
	}
	if _, data, err := UnlockPass(testDocument, "", testAuthor, code); err != nil || string(data) != "kept" {
		t.Fatalf("exact binding did not restore: %v", err)
	}
}
