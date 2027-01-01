package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExportDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("notes.md", []byte("# Shared title"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := exportCommand([]string{"export", "notes.md", "--with-discussions", "-o", "review.htm", "--html"}, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat("notes.md.doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("export initialized a review: %v", err)
	}
	if err := os.WriteFile("notes.md.doct.json", []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := exportCommand([]string{"export", "notes.md", "--html", "-o", "plain.html"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "plain.html") {
		t.Errorf("missing destination in %q", out.String())
	}
	b, err := os.ReadFile("plain.html")
	if err != nil || !bytes.Contains(b, []byte("Shared title")) || bytes.Contains(b, []byte("corrupt")) {
		t.Fatalf("expected independent document export: %v", err)
	}
	info, err := os.Stat("plain.html")
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected private file, got %v (%v)", info, err)
	}
	out.Reset()
	err = exportCommand([]string{"export", "notes.md", "--html", "-o", "bad.html", "--with-discussions"}, &out)
	if err == nil || !strings.Contains(err.Error(), "invalid review") || out.Len() != 0 {
		t.Errorf("expected corrupt review failure, got %v, %q", err, out.String())
	}
	if _, err := os.Lstat("bad.html"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected output: %v", err)
	}
}

func TestExportImageSelection(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("checked image grants require Linux or macOS")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.Mkdir("notes", 0700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"notes/p.md":           "![First](a.svg) ![Second](b.svg)",
		"notes/p.md.doct.json": "{corrupt",
		"notes/a.svg":          `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`,
		"notes/b.svg":          `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><circle cx="10" cy="10" r="5"/></svg>`,
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"export", "notes/p.md", "--asset", "a.svg", "--html", "-o", "out.html", "--asset=b.svg"}
	var out bytes.Buffer
	err = run(append(args, "--asset", "private.svg"), &out)
	if err == nil || !strings.Contains(err.Error(), "asset") || strings.Contains(err.Error(), "private.svg") || out.Len() != 0 {
		t.Fatalf("invalid grant: %v, %q", err, out.String())
	}
	if _, err := os.Stat("out.html"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid grant published output: %v", err)
	}
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("out.html")
	if err != nil || bytes.Count(page, []byte("data:image/svg")) != 2 {
		t.Fatalf("expected both document-relative images without loading the review: %v", err)
	}
}

func TestExportHTMLImageSelection(t *testing.T) {
	isolatePresentation(t)
	const source = `<figure><img src="shown.svg" alt="Shown"><figcaption>Layout</figcaption></figure>
<img src="neighbor.svg" alt="Neighbor fallback">`
	if err := os.WriteFile("report.htm", []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shown.svg", "neighbor.svg", "unused.svg"} {
		writePresentationSVG(t, name)
	}
	for _, withDiscussions := range []bool{false, true} {
		output := "plain.html"
		if withDiscussions {
			output = "review.html"
		}
		args := []string{"export", "report.htm", "--html", "-o", output, "--asset=shown.svg", "--asset=unused.svg"}
		if withDiscussions {
			args = append(args, "--with-discussions")
		}
		var out bytes.Buffer
		if err := run(args, &out); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(output)
		if err != nil || bytes.Count(page, []byte("data:image/svg+xml;base64,")) != 1 ||
			!bytes.Contains(page, []byte("Neighbor fallback")) || !bytes.Contains(page, []byte("Layout")) ||
			bytes.Contains(page, []byte("unused.svg")) {
			t.Fatalf("%s: expected only the referenced grant and useful fallback (read error: %v)", output, err)
		}
	}
}

func TestExportRejectsUnsafeTargetsAndArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("source.html", []byte("<h1>Original</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("existing.html", []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("new.html", "link.html"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"export"}, {"export", "--html", "-o", "new.html"},
		{"export", "source.html", "--html"},
		{"export", "source.html", "-o", "new.html"},
		{"export", "source.html", "--html", "-o", ""},
		{"export", "source.html", "--html", "-o", "source.html"},
		{"export", "source.html", "--html", "-o", "link.html"},
		{"export", "source.html", "--html", "-o", "existing.html"},
		{"export", "source.html", "--html", "-o", "source.html.doct.json"},
		{"export", "source.html", "--html", "-o", "bad\xff.html"},
		{"export", "source.html", "--html", "-o", "new.html", "--with-discussions=true"},
		{"export", "source.html", "--html", "-o", "new.html", "--with-discussions", "--with-discussions"},
		{"export", "source.html", "--html", "-o", "new.html", "-o", "other.html"},
		{"export", "source.html", "--html", "-o", "new.html", "--html"},
		{"export", "source.html", "--html", "-o", "new.html", "--json"},
		{"export", "source.html", "--html", "-o", "new.html", "--asset"},
		{"export", "source.html", "--asset", "--html", "-o", "new.html"},
		{"export", "source.html", "--asset=", "--html", "-o", "new.html"},
		{"export", "-", "--asset", "private.png", "--html", "-o", "new.html"},
		{"export", "http://127.0.0.1:1", "--html", "-o", "new.html"},
	} {
		var out bytes.Buffer
		if err := exportCommand(args, &out); err == nil || out.Len() > 0 {
			t.Errorf("%q: unexpected success or output, got %v %q", args, err, out.String())
		}
	}
	for path, want := range map[string]string{"source.html": "<h1>Original</h1>", "existing.html": "keep"} {
		if b, err := os.ReadFile(path); err != nil || string(b) != want {
			t.Errorf("%s changed: %q (%v)", path, b, err)
		}
	}
	if target, err := os.Readlink("link.html"); err != nil || target != "new.html" {
		t.Errorf("link replaced, got %q (%v)", target, err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 3 {
		t.Fatalf("unexpected output or staging files: %v (%v)", entries, err)
	}
}
