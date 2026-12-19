//go:build linux || darwin

package revision

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"golang.org/x/sys/unix"
)

const mediaDrawing = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="30"><rect width="20" height="10"/></svg>`

func mediaFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func mediaFixture(t *testing.T, source string) *live {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	mediaFile(t, "plan.md", source)
	root, err := boundfs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	path := filepath.Join(dir, "plan.md")
	doc := review.NewSource(document.Snapshot{Path: path, Markdown: []byte(source)}, nil)
	return &live{binding: binding{Path: path}, root: root, doc: doc}
}

func mediaEvidence(path, original string) Image {
	return Image{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(original)))}
}

func TestMediaAssetOnlyChangeAndOfflineEvidence(t *testing.T) {
	l := mediaFixture(t, "![Map][map]\n\n[map]: map.svg\n")
	without, err := loadGrants(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := without.capture(l.doc.Markdown); len(m.Images) != 0 || len(m.Assets) != 0 || len(m.Originals) != 0 {
		t.Fatal("missing evidence was filled in")
	}
	const name = "map.svg"
	mediaFile(t, name, mediaDrawing)
	first, err := loadGrants(l, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(mediaDrawing, `width="20"`, `width="25"`, 1)
	mediaFile(t, name, next)
	if err := first.check(l); err == nil {
		t.Fatal("same-length image change did not invalidate the pending write")
	}
	second, err := loadGrants(l, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, tc := range []struct {
		g        grants
		original string
	}{{first, mediaDrawing}, {second, next}} {
		m := tc.g.capture(l.doc.Markdown)
		if !slices.Equal(m.Images, []Image{mediaEvidence(name, tc.original)}) || string(m.Originals[0]) != tc.original {
			t.Fatal("did not retain the exact granted bytes and original-file identity")
		}
		stored, err := verifyMedia(l.Path, l.doc.Markdown, m.Images, m.Originals)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, stored.Assets[name].DataURL())
	}
	if urls[0] == "" || urls[1] == "" || urls[0] == urls[1] {
		t.Fatal("offline comparison lost distinct passive images")
	}
}

func TestMediaUnusedGrantGuardedButNotCaptured(t *testing.T) {
	l := mediaFixture(t, `![Main](a.svg) ![Again](a.svg) ![Not granted](missing.svg)

[Link](SECRET.svg) ![Alias](secret.svg) ![Outer ![Inner](SECRET.svg)](missing.svg)

<img src="SECRET.svg">

~~~
![Example](SECRET.svg)
~~~`)
	mediaFile(t, "a.svg", mediaDrawing)
	mediaFile(t, "SECRET.svg", mediaDrawing)
	names := []string{"a.svg", "SECRET.svg"}
	g, err := loadGrants(l, names)
	if err != nil {
		t.Fatal(err)
	}
	names[0] = "replacement.svg"
	if !slices.Equal(g.Images, []Image{mediaEvidence("SECRET.svg", mediaDrawing), mediaEvidence("a.svg", mediaDrawing)}) {
		t.Fatal("guard evidence omitted or reordered a grant")
	}
	for path, source := range map[string][]byte{"a.svg": l.doc.Markdown, "SECRET.svg": []byte("![New](SECRET.svg)")} {
		m := g.capture(source)
		if !slices.Equal(m.Images, []Image{mediaEvidence(path, mediaDrawing)}) || len(m.Originals) != 1 || len(m.Assets) != 1 || m.Assets[path].DataURL() == "" {
			t.Fatalf("retained the wrong grant for %q: %v", source, m.Images)
		}
	}
	if err := g.check(l); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("SECRET.svg"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.svg", "SECRET.svg"); err != nil {
		t.Fatal(err)
	}
	if err := g.check(l); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("substituted unused grant not safely rejected: %v", err)
	}
	for _, name := range []string{"SECRET.svg", "a.svg", "missing-SECRET.svg", "../SECRET.svg"} {
		if got, err := loadGrants(l, []string{"a.svg", name}); err == nil || strings.Contains(err.Error(), "SECRET") || len(got.Images) != 0 {
			t.Fatalf("invalid unused grant admitted or disclosed: %v", err)
		}
	}
}

func TestMediaPreexistingPassTreeEvidence(t *testing.T) {
	for _, name := range []string{"old/doct/passes/map.svg", "old/Doct/Rounds/map.svg"} {
		t.Run(name, func(t *testing.T) {
			opts := actionFile(t, "Current")
			current := actionCheckpoint(t, opts)
			// Seed a checksummed v0.19 entry without asking the current
			// version to admit a new grant under a private directory.
			l := roundLedger(t, opts)
			idx := l.index
			source := "![Map](" + name + ")"
			old := observation(idx.Next[0], "checkpoint", "", snapshot{
				Markdown: []byte(source),
				Media:    media{Images: []Image{mediaEvidence(name, mediaDrawing)}, Originals: [][]byte{[]byte(mediaDrawing)}},
			})
			path := filepath.Join(l.directory, old.ID)
			actionWrite(t, path, []byte(source+mediaDrawing))
			var st unix.Stat_t
			if err := unix.Lstat(path, &st); err != nil {
				t.Fatal(err)
			}
			old.Stamp = stamp(&st)
			idx.Records = append(idx.Records, old)
			idx.Next = reserveIDs()
			data, err := idx.encode()
			if err != nil {
				t.Fatal(err)
			}
			actionReplace(t, filepath.Join(l.directory, "index"), data)

			actionHistory(t, opts, "checkpoint", "checkpoint")
			c, err := Compare(opts, old.ID, current.ID)
			if err != nil || c.Before.Assets[name].DataURL() == "" || string(c.After.Markdown) != "Current" {
				t.Fatalf("cannot use stored evidence alongside other entries: %v", err)
			}
			assetPath := filepath.Join(filepath.Dir(opts.Path), name)
			if err := os.MkdirAll(filepath.Dir(assetPath), 0700); err != nil {
				t.Fatal(err)
			}
			mediaFile(t, assetPath, mediaDrawing)
			opts.Assets = []string{name}
			if _, err := Checkpoint(opts); err == nil {
				t.Fatal("stored evidence authorized a new grant")
			}
		})
	}
}

func TestMediaRejectDamagedHistory(t *testing.T) {
	document := filepath.Join(t.TempDir(), "plan.md")
	const hostile = `<svg xmlns="http://www.w3.org/2000/svg"><script>SECRET()</script></svg>`
	for _, tc := range []struct{ source, original, claimed string }{
		{"![A](a.svg)", hostile, hostile},
		{"![A](a.svg)", mediaDrawing, "different bytes"},
		{"[link](a.svg)", mediaDrawing, mediaDrawing},
	} {
		_, err := verifyMedia(document, []byte(tc.source), []Image{mediaEvidence("a.svg", tc.claimed)}, [][]byte{[]byte(tc.original)})
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatalf("invalid evidence not safely rejected: %v", err)
		}
	}
	for _, paths := range [][]string{{"a.svg", "A.svg"}, {"a.svg", "a.svg"}, {"A.svg", "a.svg"}, {"cafe\u0301.svg", "café.svg"}, {"PLAN.md"}, {"doct/revisions/id/content"}, {"../outside"}} {
		var images []Image
		for _, path := range paths {
			images = append(images, mediaEvidence(path, mediaDrawing))
		}
		if validImages(document, images) {
			t.Fatalf("accepted unsafe checkpoint paths: %q", paths)
		}
	}
	if !asset.ValidPath("doct/revisions/id/content") {
		t.Fatal("new grant restriction invalidated a possible pre-existing review target")
	}
}

func TestMediaHistoricalPixelBudget(t *testing.T) {
	large := strings.NewReplacer(`width="80"`, `width="4096"`, `height="30"`, `height="4096"`).Replace(mediaDrawing)
	var source strings.Builder
	var images []Image
	var originals [][]byte
	for i := range 5 {
		name := fmt.Sprintf("%d.svg", i)
		fmt.Fprintf(&source, "![](%s) ", name)
		images = append(images, mediaEvidence(name, large))
		originals = append(originals, []byte(large))
	}
	path := filepath.Join(t.TempDir(), "plan.md")
	if _, err := verifyMedia(path, []byte(source.String()), images[:4], originals[:4]); err != nil {
		t.Fatalf("at pixel limit: %v", err)
	}
	if _, err := verifyMedia(path, []byte(source.String()), images, originals); err == nil {
		t.Fatal("historical originals exceeded the live pixel budget")
	}
}
