package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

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
