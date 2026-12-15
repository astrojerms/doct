//go:build linux || darwin

package review

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func managedDocument(t *testing.T, source string) document.Snapshot {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "doct", "sessions", "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	doc := document.Snapshot{Path: filepath.Join(dir, "review.md"), Markdown: []byte(source)}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestPresentationManagedReviewLimit(t *testing.T) {
	doc := managedDocument(t, "X")
	s := propose(t, doc, 0, "X", "Y")
	name := doc.Path + sidecarSuffix
	// An exact-fit review must remain writable up to the last byte. Even
	// recording "accepted" instead of "pending" costs one more byte.
	room := MaxSharedBytes - len(storeBytes(t, name))
	if err := Update(doc, func(f *File) error {
		f.Threads[0].Messages[0].Body += strings.Repeat("x", room)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := storeBytes(t, name)
	if len(before) != MaxSharedBytes {
		t.Fatalf("expected an exact-fit review, got %d bytes", len(before))
	}
	if err := Update(doc, func(f *File) error {
		return f.Threads[0].Reply("reader", "more")
	}); !errors.Is(err, ErrReviewCapacity) {
		t.Fatalf("oversized ordinary reply: %v", err)
	}
	if _, err := Accept(doc.Path, s.ID, ""); !errors.Is(err, ErrReviewCapacity) {
		t.Fatalf("oversized decision: %v", err)
	}
	if !bytes.Equal(storeBytes(t, name), before) || !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) {
		t.Fatal("rejected update changed the review or Markdown")
	}
	storeFiles(t, filepath.Dir(doc.Path), "review.md", "review.md.doct.json")
}

func TestPresentationManagedRecoveryLimit(t *testing.T) {
	// A previous writer published oversized Markdown but not the decision.
	// Recovery must check the actual source, not just the reverse splice.
	source := "X" + strings.Repeat(" ", MaxSharedBytes-1)
	doc := managedDocument(t, source)
	s := propose(t, doc, 0, "X", "XX")
	tx, markdown, sidecar := stagedAcceptance(t, doc, s, "X"+source)
	if err := tx.publish(markdown, &tx.source); err != nil {
		t.Fatal(err)
	}
	sidecar.discard()
	if _, err := Accept(doc.Path, s.ID, ""); err == nil {
		t.Fatal("finished an interrupted acceptance with an oversized managed source")
	}
	for _, f := range []diskFile{tx.source, tx.review, tx.marker} {
		if err := f.check(); err != nil {
			t.Fatalf("failed recovery changed %s: %v", f.name, err)
		}
	}
	// The same evidence in an ordinary directory is still recoverable.
	dir := filepath.Dir(doc.Path)
	ordinary := filepath.Join(t.TempDir(), filepath.Base(dir))
	if err := os.Rename(dir, ordinary); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(filepath.Join(ordinary, "review.md"), s.ID, ""); err != nil {
		t.Fatal(err)
	}
	storeFiles(t, ordinary, "review.md", "review.md.doct.json")
}

func TestPresentationManagedMergeLimit(t *testing.T) {
	doc := managedDocument(t, "café")
	ours := doc.Path + sidecarSuffix
	base, theirs := filepath.Join(t.TempDir(), "base"), filepath.Join(t.TempDir(), "theirs")
	writeMergeInput(t, base, mergeExample(t))
	body := strings.Repeat("x", MaxSharedBytes/2)
	branch := func(name, id string) []byte {
		f := mergeExample(t)
		m := mergeReply(id, 3)
		m.Body = body
		f.Threads[0].Messages = append(f.Threads[0].Messages, m)
		return writeMergeInput(t, name, f)
	}
	before := branch(ours, "left")
	branch(theirs, "right")
	if err := Merge(base, ours, theirs); !errors.Is(err, ErrReviewCapacity) {
		t.Fatalf("oversized merged review: %v", err)
	}
	if !bytes.Equal(storeBytes(t, ours), before) {
		t.Fatal("oversized merge changed the managed review")
	}
}
