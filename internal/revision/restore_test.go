//go:build linux || darwin

package revision

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/review"
)

func actionPreview(t *testing.T, opts Options, id string) Restoration {
	t.Helper()
	p, err := Restore(opts, id, "")
	if err != nil || p.State != "preview" || p.Guard == "" || p.Comparison == nil || p.Selected.ID != id {
		t.Fatalf("preview: %+v, %v", p, err)
	}
	return p
}

func TestDenseOutlineCompareAndRestore(t *testing.T) {
	const old = "# Earlier\n"
	opts := actionFile(t, old)
	first := actionCheckpoint(t, opts)
	current := strings.Repeat("# B\n", 4097)
	actionReplace(t, opts.Path, []byte(current))
	c, err := Compare(opts, "current", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []*Comparison{&c, actionPreview(t, opts, first.ID).Comparison} {
		if replay(t, current, old, result.Inline) != old || len(result.Inline) != 1 || !result.Inline[0].Coarse {
			t.Fatalf("inexact replacement: %+v", result.Inline)
		}
		if len(result.Touched.Before) != 0 || len(result.Touched.After) != 1 || result.Touched.After[0].Heading != "Earlier" {
			t.Errorf("got %d before and %d after sections", len(result.Touched.Before), len(result.Touched.After))
		}
		data, err := json.Marshal(result.Touched)
		if err != nil || !bytes.Contains(data, []byte(`"before_limited":true`)) || bytes.Contains(data, []byte(`"after_limited":true`)) {
			t.Errorf("missing or misdirected outline warning: %v", err)
		}
	}
}

func TestActionRestoreConflict(t *testing.T) {
	const old = "Café\r\n\t末  "
	opts := actionFile(t, old)
	first, second := actionCheckpoint(t, opts), actionCheckpoint(t, opts)
	current := []byte("external work")
	actionReplace(t, opts.Path, current)
	p := actionPreview(t, opts, first.ID)
	if _, err := Restore(opts, second.ID, p.Guard); err == nil {
		t.Fatal("substituted identical entry")
	}
	actionReplace(t, opts.Path, current)
	if _, err := Restore(opts, first.ID, p.Guard); err == nil || !strings.Contains(err.Error(), "current "+first.ID) || !strings.Contains(err.Error(), "preview") {
		t.Fatalf("identical file replacement: %v", err)
	}
	actionHistory(t, opts, "checkpoint", "checkpoint")

	file := review.NewFile()
	file.DocumentID = "doc"
	a, err := anchor.Select(current, sourceRevision(current), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := file.Add(a, "Anna", "Keep this?")
	if err != nil {
		t.Fatal(err)
	}
	saveReview := func() []byte {
		data, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		actionReplace(t, opts.Path+".doct.json", data)
		return data
	}
	saveReview()
	p = actionPreview(t, opts, first.ID)
	if err := thread.Reply("Pat", "Yes"); err != nil {
		t.Fatal(err)
	}
	latest := saveReview()
	r, err := Restore(opts, first.ID, p.Guard)
	if err != nil || r.State != "restored" || r.Entry == nil || r.Entry.RestoredFrom != first.ID || r.Revision != first.Revision {
		t.Fatalf("restore = %+v, %v", r, err)
	}
	if data, err := os.ReadFile(opts.Path + ".doct.json"); err != nil || !bytes.Equal(data, latest) {
		t.Fatalf("reply changed: %s, %v", data, err)
	}
	if data, err := os.ReadFile(opts.Path); err != nil || string(data) != old {
		t.Fatalf("source = %q, %v", data, err)
	}
	if _, err := Restore(opts, first.ID, p.Guard); err == nil {
		t.Fatal("replayed confirmation as a no-op")
	}
	h := actionHistory(t, opts, "checkpoint", "checkpoint", "before", "restore")
	before, err := Show(opts, h.Entries[2].ID)
	if err != nil || before.Version.Markdown != string(current) {
		t.Fatalf("lost external work: %+v, %v", before, err)
	}
}

func TestActionRestoreCurrentImages(t *testing.T) {
	const old = "![map](map.png)"
	opts := actionFile(t, old)
	opts.Assets = []string{"map.png"}
	path := filepath.Join(filepath.Dir(opts.Path), "map.png")
	writeImage := func(pixel byte) {
		im := image.NewGray(image.Rect(0, 0, 1, 1))
		im.Pix[0] = pixel
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			t.Fatal(err)
		}
		actionWrite(t, path, b.Bytes())
	}
	writeImage(1)
	entry := actionCheckpoint(t, opts)
	writeImage(2)
	unchanged, err := Restore(opts, entry.ID, "")
	if err != nil || unchanged.State != "unchanged" || unchanged.Guard != "" {
		t.Fatalf("image-only restore: %+v, %v", unchanged, err)
	}
	actionWrite(t, opts.Path, []byte("no picture"))
	e, err := OpenEditor(opts)
	if err != nil {
		t.Fatal(err)
	}
	p := actionPreview(t, opts, entry.ID)
	if len(p.Comparison.Before.Images) != 0 || len(p.Comparison.After.Images) != 1 || p.Comparison.After.Images[0] == entry.Images[0] {
		t.Fatal("preview borrowed historical image or supplied an unreferenced one")
	}
	if _, err := Restore(Options{Path: opts.Path}, entry.ID, p.Guard); err == nil {
		t.Fatal("dropped preview grant")
	}
	writeImage(3)
	if _, err := Restore(opts, entry.ID, p.Guard); err == nil {
		t.Fatal("accepted changed grant")
	}
	if _, err := e.Save([]byte(old)); err == nil {
		t.Fatal("saved against changed grant")
	}
	actionHistory(t, opts, "checkpoint")
	p = actionPreview(t, opts, entry.ID)
	r, err := Restore(opts, entry.ID, p.Guard)
	if err != nil || r.Entry == nil || len(r.Entry.Images) != 1 || r.Entry.Images[0] != p.Comparison.After.Images[0] {
		t.Fatalf("published images: %+v, %v", r, err)
	}
	h := actionHistory(t, opts, "checkpoint", "before", "restore")
	if len(h.Entries[1].Images) != 0 {
		t.Fatal("outgoing observation retained an unused grant")
	}
}
