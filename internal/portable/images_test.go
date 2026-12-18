//go:build darwin || linux

package portable

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/boundfs"
)

const wire = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="30"><rect width="20" height="10"/></svg>`

func imageDir(t *testing.T) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.MkdirAll("notes/img", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "notes/plan.md", "![Panel](img/map.svg)")
	put(t, "notes/img/map.svg", wire)
}

func rejectImages(t *testing.T, document string, names []string, private ...string) {
	t.Helper()
	got, err := Images(document, names, private...)
	if err == nil || got != nil {
		t.Fatalf("accepted all or part of %q for %s", names, document)
	}
	if !strings.Contains(err.Error(), "asset") || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("unsafe or unhelpful diagnostic: %v", err)
	}
}

func TestImagesOnlyExplicitSnapshots(t *testing.T) {
	imageDir(t)
	if images, err := Images("missing.md", nil, "missing-credential"); err != nil || len(images) != 0 {
		t.Fatalf("without grants: %v", err)
	}
	put(t, "notes/plan.md"+sidecar, "invalid private review")
	if err := os.Chmod("notes/plan.md"+sidecar, 0); err != nil {
		t.Fatal(err)
	}
	put(t, "notes/img/unlisted.svg", wire)
	if err := os.Mkdir("img", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "img/map.svg", "not an image")
	const name = "img/map.svg"
	images, err := Images("notes/plan.md", []string{name})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("notes/" + name); err != nil {
		t.Fatal(err)
	}
	put(t, "notes/"+name, "replacement")
	if len(images) != 1 || images[name].Digest() != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(wire))) || !strings.HasPrefix(images[name].DataURL(), "data:image/svg+xml;base64,") {
		t.Fatal("grant did not preserve exactly the document-relative snapshot")
	}
	wantFile(t, "notes/plan.md", "![Panel](img/map.svg)")
	rejectImages(t, "notes/plan.md", []string{name})
}

func TestImagesRejectWholeInventory(t *testing.T) {
	imageDir(t)
	const doc = "notes/plan.md"
	put(t, doc, wire) // Even image-shaped source and metadata are private.
	for _, name := range []string{"plan.md" + sidecar, "plan.md" + journal, "SECRET.doct.jſon", ".hidden.svg", "doct.workspace.json", "nul.svg", "url#part", "%2e.svg", "Img/other.svg"} {
		if err := os.MkdirAll(filepath.Dir("notes/"+name), 0700); err != nil {
			t.Fatal(err)
		}
		put(t, "notes/"+name, wire)
		rejectImages(t, doc, []string{"img/map.svg", name})
	}
	put(t, "notes/SECRET.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script>SECRET()</script></svg>`)
	put(t, "outside.svg", wire)
	abs, err := filepath.Abs("notes/img/map.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "img", "img/map.svg", "img/../img/map.svg", "./img/map.svg", "../outside.svg", abs, "//host/path", "https://SECRET.invalid/x", "SECRET-missing", "SECRET.svg", "plan.md"} {
		rejectImages(t, doc, []string{"img/map.svg", name})
	}
	for _, path := range []string{"notes/page.HtMl", "notes/page.HTM", "notes/.doct/reviews/plan.md", "notes/doct/sessions/other/plan.md"} {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		put(t, path, "review")
		put(t, dir+"/SECRET.svg", wire)
		rejectImages(t, path, []string{"SECRET.svg"})
	}
	rejectImages(t, doc, []string{"doct/sessions/other/SECRET.svg"})
	for _, name := range []string{"Doct/Revisions/prior/SECRET.svg", "old/doct/passes/map.svg", "Doct/Rounds/SECRET.svg"} {
		if err := os.MkdirAll(filepath.Dir("notes/"+name), 0700); err != nil {
			t.Fatal(err)
		}
		put(t, "notes/"+name, wire)
		rejectImages(t, doc, []string{name})
		// A stored target is evidence, not a grant to open that file.
		target := artifact.Target{
			Kind: "region", Artifact: artifact.Ref{Kind: "image", Key: "id:panel"},
			Image: artifact.Image{Path: name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(wire)))},
			Rect:  artifact.Rect{Width: 100, Height: 100},
		}
		if err := target.Validate(); err != nil {
			t.Fatalf("invalidated an existing target for %s: %v", name, err)
		}
	}
}

func TestCheckoutEvidenceIsNotAnImageGrant(t *testing.T) {
	imageDir(t)
	for _, dir := range []string{".DOCT-SYNC", ".doct-sync"} {
		if err := os.MkdirAll("notes/"+dir, 0700); err != nil {
			t.Fatal(err)
		}
		put(t, "notes/"+dir+"/plan.md", "![Panel](state)")
		put(t, "notes/"+dir+"/state", wire)
		rejectImages(t, "notes/"+dir+"/plan.md", []string{"state"})
		rejectImages(t, "notes/plan.md", []string{dir + "/state"})
	}
	put(t, "notes/.doct-checkout", wire)
	rejectImages(t, "notes/plan.md", []string{".doct-checkout"})

	// Storage restrictions must not invalidate ordinary preexisting v5
	// targets with similar names, or open their files during validation.
	target := artifact.Target{
		Kind: "region", Artifact: artifact.Ref{Kind: "image", Key: "id:panel"},
		Image: artifact.Image{Path: "doct-sync/state", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(wire)))},
		Rect:  artifact.Rect{Width: 100, Height: 100},
	}
	if err := target.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestImagesRejectLinksAndCredentials(t *testing.T) {
	imageDir(t)
	const doc = "notes/plan.md"
	if err := unix.Mkfifo("notes/pipe", 0600); err != nil {
		t.Fatal(err)
	}
	for path, target := range map[string]string{"alias": "notes", "notes/link": "img", "notes/leaf": "img/map.svg", "notes/source.md": "plan.md"} {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"alias/plan.md", "alias/../notes/plan.md", "notes/source.md"} {
		rejectImages(t, path, []string{"img/map.svg"})
	}
	for _, name := range []string{"pipe", "leaf", "link/map.svg"} {
		rejectImages(t, doc, []string{name})
	}
	var private []string
	for _, name := range []string{"SECRET-access", "SECRET-cert", "SECRET-key"} {
		put(t, "notes/"+name, wire)
		private = append(private, "notes/img/../"+name)
	}
	if _, err := Images(doc, []string{"img/map.svg"}, private...); err != nil {
		t.Fatal(err)
	}
	for _, path := range private {
		rejectImages(t, doc, []string{"img/map.svg", filepath.Base(path)}, private...)
	}
	for _, target := range []string{doc + sidecar, doc + journal, "notes/other", "notes/SECRET-key", doc} {
		put(t, target, wire)
		if err := os.Link(target, "notes/SECRET-link"); err != nil {
			t.Fatal(err)
		}
		rejectImages(t, doc, []string{"SECRET-link"}, private...)
		if err := os.Remove("notes/SECRET-link"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBoundImagesKeepPresentationDirectory(t *testing.T) {
	imageDir(t)
	path, err := filepath.Abs("notes/plan.md")
	if err != nil {
		t.Fatal(err)
	}
	root, err := boundfs.Open("notes")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Rename("notes", "moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("notes/img", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "notes/plan.md", "replacement")
	put(t, "notes/img/map.svg", wire)
	if images, err := BoundImages(root, path, []string{"img/map.svg"}); err == nil || images != nil {
		t.Fatal("used a moved or substituted presentation root")
	}
}

func TestImagesBoundCountAndPixels(t *testing.T) {
	imageDir(t)
	var names []string
	for i := range 33 {
		name := fmt.Sprintf("img/%d.svg", i)
		put(t, "notes/"+name, wire)
		names = append(names, name)
	}
	if images, err := Images("notes/plan.md", names[:32]); err != nil || len(images) != 32 {
		t.Fatalf("at count limit: %v", err)
	}
	rejectImages(t, "notes/plan.md", names)
	for _, name := range names[:4] {
		put(t, "notes/"+name, `<svg xmlns="http://www.w3.org/2000/svg" width="4096" height="4096"><rect width="20" height="10"/></svg>`)
	}
	if _, err := Images("notes/plan.md", names[:4]); err != nil {
		t.Fatal(err)
	}
	rejectImages(t, "notes/plan.md", names[:5])
}

func TestImagesBoundInputBytes(t *testing.T) {
	imageDir(t)
	// A valid, large ancillary chunk keeps the decoded image tiny. Limits
	// must apply to bytes read, not just bytes retained for display.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8<<20, 8<<20+1)
	pad := func(dst []byte) {
		i := copy(dst, buf.Bytes()[:buf.Len()-12]) // before IEND
		chunk := dst[i : len(dst)-12]
		binary.BigEndian.PutUint32(chunk, uint32(len(chunk)-12))
		copy(chunk[4:], "tEXtNote\x00")
		for i := 13; i < len(chunk)-4; i++ {
			chunk[i] = 'a'
		}
		binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
		copy(dst[len(dst)-12:], buf.Bytes()[buf.Len()-12:])
	}
	pad(data)
	names := []string{"a.png", "b.png", "img/map.svg"}
	for _, name := range names[:2] {
		if err := os.WriteFile("notes/"+name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Images("notes/plan.md", names[:2]); err != nil {
		t.Fatalf("at byte limits: %v", err)
	}
	rejectImages(t, "notes/plan.md", names)
	// One more byte of text, still a well-formed PNG.
	data = data[:cap(data)]
	pad(data)
	if err := os.WriteFile("notes/a.png", data, 0600); err != nil {
		t.Fatal(err)
	}
	rejectImages(t, "notes/plan.md", names[:1])
}
