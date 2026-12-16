//go:build linux || darwin

package e2e

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func planPNG(t *testing.T, width int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, width, 1))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func siteJPEG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 1)), nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Check the whole copy, not only the expected illustration positions: a
// second payload in a discussion or an unused inventory is a disclosure too.
func checkIllustrations(t *testing.T, page string, formats ...string) []string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "img" {
			continue
		}
		var src string
		for _, attr := range node.Attr {
			if attr.Key == "src" {
				src = attr.Val
			}
		}
		sources = append(sources, src)
	}
	if n := strings.Count(page, "data:image/"); len(sources) != len(formats) || n != len(formats) {
		t.Fatalf("got %d images and %d payloads, want %v", len(sources), n, formats)
	}
	for i, format := range formats {
		if !strings.HasPrefix(sources[i], "data:image/"+format+";base64,") {
			t.Errorf("expected embedded %s at position %d", format, i)
		}
	}
	return sources
}

type illustratedView struct{ Markdown, Revision, HTML string }

func TestAssetsPortableDesign(t *testing.T) {
	guide := draft{dir: "../docs/examples"}
	const wire = "img/queue.svg"
	const extra = "\n\n![Site photo](img/site.jpg) ![Plan view](img/plan.png) ![Not shared](private.png)\n"
	sender := draft{dir: localProjectDir(t)}
	sender.edit(t, guide.contents(t, "queue.md")+extra)
	if err := os.Mkdir(filepath.Join(sender.dir, "img"), 0700); err != nil {
		t.Fatal(err)
	}
	sender.writeFixture(t, wire, guide.contents(t, wire))
	sender.writeFixture(t, "img/plan.png", planPNG(t, 3))
	sender.writeFixture(t, "img/site.jpg", siteJPEG(t))
	sender.writeFixture(t, "private.png", planPNG(t, 5))
	assets := []string{"--asset", "img/plan.png", "--asset", "img/site.jpg", "--asset", wire}
	work := draft{dir: localProjectDir(t)}
	work.ok(t, append([]string{"pack", filepath.Join(sender.dir, path), "-o", "design.doct"}, assets...)...)
	work.ok(t, "unpack", "design.doct", "-o", "received")
	d := draft{dir: filepath.Join(work.dir, "received"), source: sender.source}
	for _, file := range []string{path, "img/plan.png", "img/site.jpg", wire} {
		if d.contents(t, file) != sender.contents(t, file) {
			t.Fatalf("changed %s in transit", file)
		}
	}
	d.absentLocal(t, "private.png")
	if err := os.RemoveAll(sender.dir); err != nil {
		t.Fatal(err)
	}

	// The same files are open concurrently under two different decisions.
	plain := discussionAPI{base: d.serve(t), client: presentationClient}
	shared := discussionAPI{base: d.serveWith(t, append([]string{"--addr", "127.0.0.1:0"}, assets...)...), client: presentationClient}
	for _, api := range []discussionAPI{shared, plain} {
		body := api.request(t, "", nil, 200)
		v := decode[illustratedView](t, body)
		if v.Markdown != d.source || strings.Count(v.HTML, "<svg") != 4 || !strings.Contains(v.HTML, "<table") {
			t.Fatal("expected the guide's original source, four diagrams and table")
		}
		contains(t, v.HTML, "Not shared")
		if api.base == plain.base {
			checkIllustrations(t, v.HTML)
			contains(t, v.HTML, "Site photo", "Plan view")
			exclude(t, body, "data:image/")
		} else {
			checkIllustrations(t, v.HTML, "svg+xml", "jpeg", "png")
		}
	}
	d.absentLocal(t, path+".doct.json")
	// A damaged sidecar must not prevent a document-only export.
	d.writeFixture(t, path+".doct.json", "PrivateBrokenReview")
	work.ok(t, append([]string{"export", filepath.Join("received", path), "--html", "-o", "copy.html"}, assets...)...)
	page := work.contents(t, "copy.html")
	checkIllustrations(t, page, "svg+xml", "jpeg", "png")
	contains(t, page, "Not shared", "<table", "img-src data:")
	exclude(t, page, "PrivateBrokenReview", sender.dir, work.dir)
	if d.contents(t, path) != d.source || d.contents(t, path+".doct.json") != "PrivateBrokenReview" {
		t.Fatal("export modified the restored design or review")
	}
}

func TestAssetsOnlyDocumentImages(t *testing.T) {
	d := newDraft(t, `# Sketch

[Ordinary link](other.png) ![Neighbor](private.png) ![Remote](https://example.invalid/other.png) ![Missing](missing.jpg)

<img src="other.png" onerror="runThis()">

~~~md
![Example](other.png)
~~~
`)
	d.writeFixture(t, "other.png", planPNG(t, 4))
	d.writeFixture(t, "private.png", planPNG(t, 5))
	id := d.json(t, "comment", path, "--quote", "Sketch", "--body", "Look here", "--json").Thread.ID
	d.ok(t, "reply", path, id, "--body", `![Reply](other.png)</script><script>runThis()</script>`)
	d.ok(t, "suggest", path, id, "--with", "![Proposal](other.png)")
	api := discussionAPI{base: d.serveWith(t, "--addr", "127.0.0.1:0", "--asset", "other.png"), client: presentationClient}
	body := api.request(t, "", nil, 200)
	exclude(t, body, "data:image/")
	d.ok(t, "export", path, "--html", "--with-discussions", "--asset", "other.png", "-o", "review.html")
	page := d.contents(t, "review.html")
	contains(t, page, "Look here", "Proposal")
	for _, view := range []string{decode[illustratedView](t, body).HTML, page} {
		checkIllustrations(t, view)
		contains(t, view, "Remote", "Neighbor", "Missing")
		exclude(t, view, `<script>runThis()`, `src="https://example.invalid`)
	}
}

func TestAssetsProtectedSnapshot(t *testing.T) {
	// Exercise both document and credential roots through a macOS-style
	// temp alias. A subtest gets a fresh TempDir under the new TMPDIR.
	alias := filepath.Join(t.TempDir(), "var")
	if err := os.Symlink(".", alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", alias)
	t.Run("LinkedTempDir", protectedAssetSnapshot)
}

func protectedAssetSnapshot(t *testing.T) {
	t.Helper()
	s := newAccess(t)
	s.edit(t, "Ship ![Plan](map.png)\n\n~~~mermaid\ngraph LR\nA --> B\n~~~\n")
	s.writeFixture(t, "map.png", planPNG(t, 3))
	initial := s.json(t, "init", path, "--json")
	s.enableAgents(t, initial.DocumentID)
	s.start(t, "127.0.0.1", "--asset", "map.png")
	a := s.api(t)
	for _, token := range []string{"", s.outsider} {
		exclude(t, a.request(t, token, nil, 401), "data:image/", "map.png", "Ship")
	}
	exclude(t, a.read(a.send(a.bearer("/map.png", s.reader), 404)), "data:image/", "PNG", "map.png")
	view := decode[illustratedView](t, a.request(t, s.reader, nil, 200))
	original := checkIllustrations(t, view.HTML, "png")
	if view.Markdown != s.source || view.Revision != initial.Revision {
		t.Fatal("illustrated snapshot changed the source or revision")
	}
	req := a.bearer("/api/document", s.reader)
	req.Header.Set("Doct-View", "source")
	body := a.read(a.send(req, 200))
	exclude(t, body, "data:image/", `"html"`)
	if got := decode[illustratedView](t, body); got.Markdown != s.source || got.Revision != view.Revision {
		t.Fatal("source and rendered views disagree")
	}

	// Save new Markdown after replacing the asset. Only the original bytes
	// should be available until the next launch, and only while referenced.
	s.writeFixture(t, "map.png", planPNG(t, 6))
	s.writeFixture(t, "next.png", planPNG(t, 9))
	s.edit(t, s.source+"\n![Sibling](next.png)\n")
	updated := decode[illustratedView](t, a.request(t, s.reader, nil, 200))
	current := checkIllustrations(t, updated.HTML, "png")
	contains(t, updated.HTML, "Sibling")
	if updated.Markdown != s.source || current[0] != original[0] {
		t.Fatal("source save lost or replaced the admitted image")
	}
	s.edit(t, "![Sibling](next.png)")
	exclude(t, a.request(t, s.reader, nil, 200), "data:image/", "map.png")
	s.edit(t, view.Markdown)
	if err := os.Remove(s.access); err != nil {
		t.Fatal(err)
	}
	exclude(t, a.request(t, s.reader, nil, 401), "data:image/", "map.png", "Ship")
}

func TestAssetsPresentationRenewal(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "![Plan](one.png) ![Photo](two.jpg)")
	d.writeFixture(t, "one.png", planPNG(t, 2))
	d.writeFixture(t, "two.jpg", siteJPEG(t))
	first := startPresentation(t, d, "", "present", path, "--asset", "one.png", "--asset", "two.jpg")
	checkIllustrations(t, decode[illustratedView](t, first.request(t, "/api/document", nil, 200)).HTML, "png", "jpeg")
	first.stop(t)
	review := d.contents(t, path+".doct.json")
	exclude(t, review, "one.png", "two.jpg", "data:image/")
	other := draft{dir: localProjectDir(t)}
	archived := saved(first).archive(t, other)
	exclude(t, rejectPresentation(t, other, "", "resume", first.ReviewID, "--asset", "missing-secret.png", "--json"), "missing-secret", d.dir)
	checkSessions(t, other, archived)
	plain := startPresentation(t, other, "", "resume", first.ReviewID)
	v := decode[illustratedView](t, plain.request(t, "/api/document", nil, 200))
	checkIllustrations(t, v.HTML)
	contains(t, v.HTML, "Plan", "Photo")
	plain.stop(t)
	other.writeFixture(t, "two.jpg", "not an image")
	renewed := startPresentation(t, other, "", "resume", first.ReviewID, "--asset", "two.jpg")
	checkIllustrations(t, decode[illustratedView](t, renewed.request(t, "/api/document", nil, 200)).HTML, "jpeg")
	renewed.stop(t)
	for _, p := range []*livePresentation{plain, renewed} {
		if saved(p) != saved(first) || p.Revision != first.Revision {
			t.Fatal("image grants changed presentation identity or revision")
		}
	}
	saved(first).checkPair(t, d.source, review)
}

func TestAssetsRejectBeforePublication(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "![Public](ok.png)")
	good := planPNG(t, 3)
	d.writeFixture(t, "ok.png", good)
	d.writeFixture(t, "bad-secret.png", "PrivatePayload")
	d.writeFixture(t, "active-secret.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><script>PrivatePayload()</script></svg>`)
	d.writeFixture(t, "wide-secret.png", planPNG(t, 8193))
	d.writeFixture(t, "original.png", good)
	if err := os.Link(filepath.Join(d.dir, "original.png"), filepath.Join(d.dir, "hard-secret.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("ok.png", filepath.Join(d.dir, "link-secret.png")); err != nil {
		t.Fatal(err)
	}
	bad := []string{"missing-secret.png", "bad-secret.png", "active-secret.svg", "wide-secret.png", "link-secret.png", "hard-secret.png"}
	if os.Geteuid() != 0 {
		if err := os.WriteFile(filepath.Join(d.dir, "unreadable-secret.png"), []byte(good), 0); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, "unreadable-secret.png")
	}
	for _, name := range bad {
		diag := d.reject(t, "export", path, "--html", "-o", "out.html", "--asset", "ok.png", "--asset", name)
		exclude(t, diag, "secret", "PrivatePayload", d.dir, "ok.png")
		d.absentLocal(t, "out.html")
	}
	for _, cmd := range []string{"serve", "present"} {
		diag := rejectPresentation(t, d, "", cmd, path, "--addr", "127.0.0.1:0", "--asset", "ok.png", "--asset", "active-secret.svg")
		exclude(t, diag, "secret", "PrivatePayload", d.dir, "ok.png")
	}
	checkSessions(t, d)
	d.absentLocal(t, path+".doct.json")
}

func TestAssetsCredentialAlias(t *testing.T) {
	s := newAccess(t)
	const alias = "disguised-secret.png"
	if err := os.Link(s.key, filepath.Join(s.dir, alias)); err != nil {
		t.Fatal(err)
	}
	diag := rejectPresentation(t, s.draft, "", "serve", path, "--addr", "127.0.0.1:0",
		"--access", s.access, "--cert", s.cert, "--key", s.key, "--asset", alias)
	s.noSecrets(t, diag)
	exclude(t, diag, alias, s.dir, s.access, s.cert, s.key, "BEGIN PRIVATE KEY")
}

func TestAssetsWorkspaceIsolation(t *testing.T) {
	w := newRemoteProject(t)
	w.writeFixture(t, remotePaths["alpha"], "![Workspace image](secret.png)")
	w.writeFixture(t, "a/secret.png", planPNG(t, 3))
	diag := rejectPresentation(t, w.draft, "", "workspace", ".", "serve", "--addr", "127.0.0.1:0", "--asset", "a/secret.png")
	exclude(t, diag, "secret.png", w.dir)
	w.startWorkspace(t, w.dir)
	a := w.api(t)
	v := a.read(a.send(a.bearer("/d/alpha/api/document", w.editor), 200))
	exclude(t, v, "data:image/")
	contains(t, decode[illustratedView](t, v).HTML, "Workspace image")
}
