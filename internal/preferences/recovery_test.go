//go:build darwin || linux

package preferences

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	testReview   = "review-identity"
	testDocument = "document-identity"
	testAuthor   = "Zoë Reviewer "
	testDraft    = `{"note":"private cover note","reply":"unfinished question","target":"private quote"}`
)

func recoveryMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func recoveryProfile(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	recoveryMust(t, err)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	dir, err := preferencePath("recovery")
	recoveryMust(t, err)
	return dir
}

func saveRecovery(t *testing.T, text string) (*Recovery, string) {
	t.Helper()
	r, code, err := ProtectReview(testReview, testDocument, testAuthor)
	recoveryMust(t, err)
	recoveryMust(t, r.Save([]byte(text)))
	return r, code
}

func unlockRecovery(t *testing.T, code, want string) *Recovery {
	t.Helper()
	r, data, err := UnlockReview(testReview, testDocument, testAuthor, code)
	recoveryMust(t, err)
	if string(data) != want {
		t.Fatal("restored different work")
	}
	return r
}

func refuseUnlock(t *testing.T, review, document, author, code string) {
	t.Helper()
	r, data, err := UnlockReview(review, document, author, code)
	if !errors.Is(err, ErrUnlock) || r != nil || data != nil {
		t.Fatalf("expected no work and an unlock failure, got error %v", err)
	}
}

func recoveryBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	recoveryMust(t, err)
	return data
}

func TestRecoveryPrivateEnrollmentAndExactScope(t *testing.T) {
	dir := recoveryProfile(t)
	r, code, err := ProtectReview(testReview, testDocument, testAuthor)
	recoveryMust(t, err)
	_, otherCode, err := ProtectReview(testReview, testDocument, testAuthor)
	recoveryMust(t, err)
	refuseUnlock(t, testReview, testDocument, testAuthor, code)
	if _, err := os.Stat(filepath.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("offering a code or trying to unlock wrote to the profile")
	}
	recoveryMust(t, r.Save([]byte(testDraft)))
	seed, err := base64.RawURLEncoding.DecodeString(code)
	recoveryMust(t, err)
	entries, err := os.ReadDir(dir)
	recoveryMust(t, err)
	if len(entries) != 1 {
		t.Fatal("unexpected draft index or staging files")
	}
	name := entries[0].Name()
	file := filepath.Join(dir, name)
	for path, mode := range map[string]os.FileMode{dir: os.ModeDir | 0700, file: 0600} {
		info, err := os.Lstat(path)
		recoveryMust(t, err)
		if info.Mode() != mode {
			t.Fatalf("recovery permissions: %v, want %v", info.Mode(), mode)
		}
	}
	frame := recoveryBytes(t, file)
	for _, secret := range []string{testReview, testDocument, testAuthor, "private cover note", "unfinished question", "private quote", code, string(seed)} {
		if strings.Contains(name, secret) || bytes.Contains(frame, []byte(secret)) {
			t.Fatal("draft identity, content or recovery code exposed on disk")
		}
	}
	for _, wrong := range []string{"", code[1:], otherCode, code + "=", code[:12] + "\n" + code[13:]} {
		refuseUnlock(t, testReview, testDocument, testAuthor, wrong)
	}
	refuseUnlock(t, testReview+"2", testDocument, testAuthor, code)
	refuseUnlock(t, testReview, testDocument+"2", testAuthor, code)
	refuseUnlock(t, testReview, testDocument, strings.ToLower(testAuthor), code)
	refuseUnlock(t, testReview, testDocument, strings.TrimSpace(testAuthor), code)
	if !bytes.Equal(frame, recoveryBytes(t, file)) {
		t.Fatal("failed unlock modified the checkpoint")
	}
	other, second := saveRecovery(t, "second draft")
	recoveryMust(t, unlockRecovery(t, code, testDraft).Discard())
	refuseUnlock(t, testReview, testDocument, testAuthor, code)
	unlockRecovery(t, second, "second draft")
	recoveryMust(t, other.Discard())
}

func TestRecoveryDetectsTamperingAndSwappedRecords(t *testing.T) {
	dir := recoveryProfile(t)
	r, code := saveRecovery(t, testDraft)
	other, otherCode := saveRecovery(t, "other work")
	path := filepath.Join(dir, filepath.Base(r.name))
	frame := recoveryBytes(t, path)
	refuse := func(replacement []byte) {
		t.Helper()
		recoveryMust(t, os.WriteFile(path, replacement, 0600))
		refuseUnlock(t, testReview, testDocument, testAuthor, code)
		if !errors.Is(r.Save([]byte("new work")), ErrDraftChanged) || !errors.Is(r.Discard(), ErrDraftChanged) {
			t.Fatal("allowed a change to a substituted draft")
		}
		if !bytes.Equal(replacement, recoveryBytes(t, path)) {
			t.Fatal("changed a substituted draft")
		}
	}
	refuse(frame[:2])
	for _, i := range []int{0, generationBytes, len(frame) - 1} {
		frame[i] ^= 1
		refuse(frame)
		frame[i] ^= 1
	}
	refuse(recoveryBytes(t, filepath.Join(dir, filepath.Base(other.name))))
	unlockRecovery(t, otherCode, "other work")
}

func TestRecoveryGenerationConflicts(t *testing.T) {
	dir := recoveryProfile(t)
	r, code := saveRecovery(t, testDraft)
	path := filepath.Join(dir, filepath.Base(r.name))
	first := recoveryBytes(t, path)
	stale := unlockRecovery(t, code, testDraft)
	recoveryMust(t, r.Save([]byte(testDraft)))
	second := recoveryBytes(t, path)
	if bytes.Equal(first[generationBytes:generationBytes+12], second[generationBytes:generationBytes+12]) {
		t.Fatal("reused encryption nonce")
	}
	if !errors.Is(stale.Save([]byte("pending send")), ErrDraftChanged) || !errors.Is(stale.Discard(), ErrDraftChanged) {
		t.Fatal("identical payload let a stale client replace or clear a later generation")
	}
	stale = unlockRecovery(t, code, testDraft)
	recoveryMust(t, r.Discard())
	for _, gone := range []*Recovery{r, stale} {
		if !errors.Is(gone.Save([]byte(testDraft)), ErrDraftChanged) || !errors.Is(gone.Discard(), ErrDraftChanged) {
			t.Fatal("client retained authority after removal")
		}
	}
	refuseUnlock(t, testReview, testDocument, testAuthor, code)
}

func TestRecoveryCompetingSaves(t *testing.T) {
	recoveryProfile(t)
	a, code := saveRecovery(t, testDraft)
	b := unlockRecovery(t, code, testDraft)
	done := make(chan error, 1)
	go func() { done <- a.Save([]byte("first pending send")) }()
	bErr, aErr := b.Save([]byte("second pending send")), <-done
	switch {
	case aErr == nil && errors.Is(bErr, ErrDraftChanged):
		unlockRecovery(t, code, "first pending send")
	case bErr == nil && errors.Is(aErr, ErrDraftChanged):
		unlockRecovery(t, code, "second pending send")
	default:
		t.Fatalf("expected one save and one conflict, got %v and %v", aErr, bErr)
	}
}

func TestRecoveryFailedSavePreservesLastCompleteWork(t *testing.T) {
	dir := recoveryProfile(t)
	r, code := saveRecovery(t, testDraft)
	if err := r.Save(make([]byte, maxRecord+1)); err == nil {
		t.Fatal("saved oversized checkpoint")
	}
	recoveryMust(t, os.Chmod(dir, 0500))
	if r.Save([]byte("pending")) == nil || r.Discard() == nil {
		t.Fatal("modified a read-only profile")
	}
	recoveryMust(t, os.Chmod(dir, 0700))
	unlockRecovery(t, code, testDraft)
	recoveryMust(t, r.Save([]byte("pending")))
	unlockRecovery(t, code, "pending")
}

func TestRecoveryRejectsReplacedProfileAndFile(t *testing.T) {
	for _, replace := range []string{"directory", "file"} {
		t.Run(replace, func(t *testing.T) {
			dir := recoveryProfile(t)
			r, code := saveRecovery(t, testDraft)
			path := filepath.Join(dir, filepath.Base(r.name))
			frame := recoveryBytes(t, path)
			if replace == "directory" {
				recoveryMust(t, os.Rename(dir, dir+"-old"))
				recoveryMust(t, os.Mkdir(dir, 0700))
			} else {
				recoveryMust(t, os.Rename(path, path+"-old"))
			}
			recoveryMust(t, os.WriteFile(path, frame, 0600))
			if replace == "directory" {
				refuseUnlock(t, testReview, testDocument, testAuthor, code)
			}
			if !errors.Is(r.Discard(), ErrDraftChanged) || !errors.Is(r.Save([]byte("new")), ErrDraftChanged) {
				t.Fatal("old handle could remove or replace a copy")
			}
			if !bytes.Equal(frame, recoveryBytes(t, path)) {
				t.Fatal("modified replacement")
			}
		})
	}
}

func TestRecoveryRejectsUnsafeStorage(t *testing.T) {
	for _, unsafe := range []string{"parent", "directory", "file", "link", "hardlink", "fifo", "owner", "directory owner"} {
		t.Run(unsafe, func(t *testing.T) {
			dir := recoveryProfile(t)
			r, code := saveRecovery(t, testDraft)
			path := filepath.Join(dir, filepath.Base(r.name))
			switch unsafe {
			case "parent":
				recoveryMust(t, os.Chmod(filepath.Dir(dir), 0770))
			case "directory":
				recoveryMust(t, os.Chmod(dir, 0755))
			case "file":
				recoveryMust(t, os.Chmod(path, 0644))
			case "link":
				recoveryMust(t, os.Rename(path, path+"-other"))
				recoveryMust(t, os.Symlink(path+"-other", path))
			case "hardlink":
				recoveryMust(t, os.Link(path, path+"-other"))
			case "fifo":
				recoveryMust(t, os.Remove(path))
				recoveryMust(t, unix.Mkfifo(path, 0600))
			case "owner", "directory owner":
				if os.Geteuid() != 0 {
					t.Skip("changing ownership requires root")
				}
				name := path
				if unsafe == "directory owner" {
					name = dir
				}
				if err := os.Chown(name, 1, -1); errors.Is(err, os.ErrPermission) {
					t.Skip("cannot change ownership on this filesystem")
				} else {
					recoveryMust(t, err)
				}
			}
			before, err := os.Lstat(path)
			recoveryMust(t, err)
			if got, data, err := UnlockReview(testReview, testDocument, testAuthor, code); err == nil || data != nil || got != nil {
				t.Fatal("unlocked unsafe record")
			}
			if r.Save([]byte("new work")) == nil || r.Discard() == nil {
				t.Fatal("accepted unsafe storage for modification")
			}
			after, err := os.Lstat(path)
			recoveryMust(t, err)
			if !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Fatal("altered unsafe entry")
			}
		})
	}
}

func TestRecoveryDoesNotInitializeThroughLinks(t *testing.T) {
	dir := recoveryProfile(t)
	recoveryMust(t, os.MkdirAll(filepath.Dir(filepath.Dir(dir)), 0700))
	other := t.TempDir()
	recoveryMust(t, os.Symlink(other, filepath.Dir(dir)))
	r, _, err := ProtectReview(testReview, testDocument, testAuthor)
	recoveryMust(t, err)
	if r.Save([]byte(testDraft)) == nil {
		t.Fatal("followed shared config link")
	}
	if _, err := os.Stat(filepath.Join(other, "recovery")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created storage through a link")
	}
}
