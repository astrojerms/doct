package main

import (
	"bytes"
	"errors"
	"os"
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
