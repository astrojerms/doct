package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
)

func TestSharingHelp(t *testing.T) {
	usage := invoke(t, "--help")
	for _, text := range []string{
		"serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY",
		"DOCT_TOKEN", "DOCT_ORIGIN", "HTTPS",
		"pack PATH -o FILE.doct", "--asset RELATIVE", "--with-discussions",
		"unpack FILE.doct -o NEW_DIRECTORY", "export PATH --html -o NEW.html",
		"merge BASE OURS THEIRS",
	} {
		if !strings.Contains(usage, text) {
			t.Errorf("missing %q in help", text)
		}
	}
}

func setupArchiveReview(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("unpack requires an exclusive directory rename on Linux or macOS")
	}
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Lee")
	if err := os.WriteFile("plan.md", []byte("# Plan\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSharedReviewRoundTrip(t *testing.T) {
	setupArchiveReview(t)
	var start agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, "highlight", "plan.md", "--quote", "Plan", "--json")), &start); err != nil {
		t.Fatal(err)
	}
	id := start.Thread.ID
	invoke(t, "pack", "plan.md", "-o", "review.doct", "--with-discussions")
	invoke(t, "unpack", "review.doct", "-o", "ours")
	invoke(t, "unpack", "review.doct", "-o", "theirs")
	invoke(t, "reply", "ours/plan.md", id, "--body", "Check ownership")
	invoke(t, "reply", "theirs/plan.md", id, "--body", "Check timing")
	invoke(t, "merge", "plan.md.doct.json", "ours/plan.md.doct.json", "theirs/plan.md.doct.json")

	invoke(t, "export", "ours/plan.md", "--html", "-o", "public.html")
	invoke(t, "export", "ours/plan.md", "--html", "-o", "review.html", "--with-discussions")
	public, err := os.ReadFile("public.html")
	if err != nil {
		t.Fatal(err)
	}
	review, err := os.ReadFile("review.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"Check ownership", "Check timing"} {
		if bytes.Contains(public, []byte(body)) || !bytes.Contains(review, []byte(body)) {
			t.Errorf("expected merged reply %q only in the export with discussions", body)
		}
	}
}

func TestDocumentOnlyCopyCannotMergeUnrelatedReview(t *testing.T) {
	setupArchiveReview(t)
	invoke(t, "init", "plan.md")
	invoke(t, "pack", "plan.md", "-o", "base.doct", "--with-discussions")
	invoke(t, "unpack", "base.doct", "-o", "base")
	invoke(t, "comment", "plan.md", "--quote", "Plan", "--body", "Private note")
	invoke(t, "pack", "plan.md", "-o", "public.doct")
	invoke(t, "unpack", "public.doct", "-o", "copy")
	if _, err := os.Stat("copy/plan.md.doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("document-only copy should have no discussion sidecar: %v", err)
	}
	invoke(t, "comment", "copy/plan.md", "--quote", "Plan", "--body", "Separate review")
	before := invoke(t, "threads", "plan.md", "--json")
	var out bytes.Buffer
	err := run([]string{"merge", "base/plan.md.doct.json", "plan.md.doct.json", "copy/plan.md.doct.json"}, &out)
	if err == nil || out.Len() != 0 {
		t.Errorf("merging unrelated reviews: got error %v and output %q", err, out.String())
	}
	if after := invoke(t, "threads", "plan.md", "--json"); after != before {
		t.Errorf("failed merge changed original review: %s", after)
	}
}

func TestBadArguments(t *testing.T) {
	for _, args := range [][]string{
		nil, {"read"}, {"read", ""}, {"read", "--json"}, {"read", "-"},
		{"write", "a.md"}, {"read", "--unknown"}, {"read", "a.md", "b.md"},
		{"read", "a.md", "--json"}, {"read", "--json", "--json", "a.md"},
	} {
		var out bytes.Buffer
		err := run(args, &out)
		if err == nil || !strings.Contains(err.Error(), "doct read") || out.Len() != 0 {
			t.Errorf("args %q: want usage and empty stdout, got %v, %q", args, err, out.Bytes())
		}
	}
}

func TestReadOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "./my notes.md"
	const markdown = "# <notes>\r\n\"λ\"\x00"
	if err := os.WriteFile(path, []byte(markdown), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"read", path}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != markdown {
		t.Errorf("plain output = %q, want %q", out.String(), markdown)
	}

	out.Reset()
	if err := run([]string{"read", "--json", path}, &out); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["path"] != path || got["markdown"] != markdown || !strings.HasPrefix(got["revision"], "sha256:") {
		t.Errorf("unexpected JSON snapshot: %q", got)
	}
}

func TestReadJSONWithCorruptReview(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a.md", []byte("source\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("a.md.doct.json", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"read", "--json", "a.md"}, &out); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["markdown"] != "source\r\n" || got["revision"] == "" {
		t.Fatalf("expected an independent Markdown snapshot, got %q (%v)", out.Bytes(), err)
	}
}

func TestJSONRejectsLossyPath(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{"read", "--json", "bad\xff.md"}, &out)
	if err == nil || !strings.Contains(err.Error(), "UTF-8") || out.Len() != 0 {
		t.Errorf("want UTF-8 path error and empty stdout, got %v, %q", err, out.Bytes())
	}
}

func TestReadOutputError(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a.md", []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	for _, args := range [][]string{{"read", "a.md"}, {"read", "--json", "a.md"}} {
		if err := run(args, w); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("args %q: got %v, want closed pipe error", args, err)
		}
	}
}
