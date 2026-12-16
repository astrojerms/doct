package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
)

func TestRevisionHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"edit", "--help"}, {"restore", "-h"}} {
		usage := invoke(t, args...)
		for _, want := range []string{
			"edit PATH [--asset", "edit PATH MESSAGE_ID", "checkpoint PATH", "history PATH",
			"show PATH VERSION", "compare PATH FROM TO", "--html -o NEW", "restore PATH ID",
			"--confirm GUARD", "adjacent review", "private plaintext", "current",
		} {
			if !strings.Contains(usage, want) {
				t.Errorf("%q help missing %q", args, want)
			}
		}
	}
}

func TestRevisionArguments(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("design"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", path)
	before := invoke(t, "history", path, "--json")
	for _, args := range [][]string{
		{"checkpoint"}, {"checkpoint", "-"}, {"checkpoint", path, "--asset="},
		{"checkpoint", path, "--asset", "--json"}, {"checkpoint", path, "--json", "--json"},
		{"checkpoint", path, "--force"}, {"checkpoint", path, "--asset=bad\xff"},
		{"edit", path, "--body", "message"}, {"edit", path, "--guard=abc"},
		{"edit", path, "--asset=x.png", "--body=message"}, {"edit", path, "--json"},
		{"edit", path, "msg", "--asset=x.png"}, {"edit", path, "msg", "--body=x"},
		{"history", path, "--asset=a.png"}, {"history", path, "current"},
		{"show", path}, {"show", path, "--json"}, {"show", path, "current", "--asset=a.png"},
		{"compare", path, "current"}, {"compare", path, "current", "--json"},
		{"compare", path, "current", "current", "--html"},
		{"compare", path, "current", "current", "-o", "new.html"},
		{"compare", path, "current", "current", "--html", "-o", "new.html", "--json"},
		{"compare", path, "current", "current", "--html", "-o", "new.html", "-o", "other.html"},
		{"compare", path, "current", "current", "--html", "-o", "https://example.org/a.html"},
		{"restore", path}, {"restore", path, "current"}, {"restore", path, "current", "--force"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: want failure and no output, got %v, %q", args, err, out.String())
		}
	}
	if after := invoke(t, "history", path, "--json"); before != after {
		t.Errorf("invalid arguments changed history or source: %s", after)
	}
	for _, dest := range []string{"new.html", "other.html"} {
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected comparison output at %s: %v", dest, err)
		}
	}
}

func TestRevisionHistoryStaging(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("earlier design"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", path)
	invoke(t, "checkpoint", path)
	if err := os.WriteFile(path, []byte("external work"), 0600); err != nil {
		t.Fatal(err)
	}
	type listing struct {
		Directory, Recovery string
		Entries             []struct{ ID string }
		Interrupted         bool
		IncompleteStaging   bool `json:"incomplete_staging"`
	}
	history := func() (listing, string) {
		t.Helper()
		raw := invoke(t, "history", path, "--json")
		var h listing
		if err := json.Unmarshal([]byte(raw), &h); err != nil {
			t.Fatal(err)
		}
		return h, raw
	}
	clean, _ := history()
	if clean.Interrupted || clean.IncompleteStaging || clean.Recovery != "" || len(clean.Entries) != 1 {
		t.Fatalf("unexpected committed history: %+v", clean)
	}
	if err := os.WriteFile(filepath.Join(clean.Directory, "preparing"), []byte("private staging"), 0600); err != nil {
		t.Fatal(err)
	}
	h, raw := history()
	if !h.IncompleteStaging || h.Interrupted || h.Directory != clean.Directory || len(h.Entries) != 1 || h.Entries[0] != clean.Entries[0] {
		t.Errorf("staging not distinguished from committed or pending history: %+v", h)
	}
	human := invoke(t, "history", path)
	for _, text := range []string{raw, human} {
		for _, secret := range []string{"earlier design", "external work", "private staging"} {
			if strings.Contains(text, secret) {
				t.Error("history disclosed private content")
			}
		}
	}
	var empty bytes.Buffer
	if err := printHistory(&empty, revision.Listing{IncompleteStaging: h.IncompleteStaging, Recovery: h.Recovery}); err != nil {
		t.Fatal(err)
	}
	for _, advice := range []string{h.Recovery, human, empty.String()} {
		if !strings.Contains(advice, "staging") || !strings.Contains(advice, "blocked") || !strings.Contains(advice, "move") ||
			strings.Contains(advice, "outgoing") || strings.Contains(advice, "doct checkpoint") {
			t.Errorf("misleading staging guidance: %q", advice)
		}
	}
}

func TestRevisionSelectionAndConfirmation(t *testing.T) {
	isolatePresentation(t)
	const path = "Sam's plan.md"
	const old = "# Café\r\n\x1b[2J\told  "
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", path)
	first := invoke(t, "checkpoint", path)
	var list struct {
		Entries []struct{ ID, Revision string }
	}
	if err := json.Unmarshal([]byte(invoke(t, "history", path, "--json")), &list); err != nil || len(list.Entries) != 1 {
		t.Fatalf("history: %+v, %v", list, err)
	}
	id := list.Entries[0].ID
	if id == "" || !strings.Contains(first, id) || !strings.Contains(invoke(t, "history", path), id) {
		t.Fatalf("recorded ID %q not printed: %s", id, first)
	}
	if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	var show struct {
		Path, Revision string
		Version        struct{ Markdown, Revision string }
	}
	if err := json.Unmarshal([]byte(invoke(t, "show", path, id, "--json")), &show); err != nil || show.Path != path || show.Version.Markdown != old || show.Version.Revision != list.Entries[0].Revision || show.Revision == show.Version.Revision {
		t.Fatalf("expected exact old source, distinct from disk: %+v, %v", show, err)
	}
	for _, args := range [][]string{{"show", path, id}, {"compare", path, id, "current"}, {"restore", path, id}} {
		text := invoke(t, args...)
		if !strings.Contains(text, "old") || strings.ContainsAny(text, "\x1b\r") {
			t.Errorf("%q: missing or unsafe source: %q", args, text)
		}
	}
	var preview struct{ State, Guard string }
	if err := json.Unmarshal([]byte(invoke(t, "restore", path, id, "--json")), &preview); err != nil || preview.State != "preview" || preview.Guard == "" {
		t.Fatalf("restore preview: %+v, %v", preview, err)
	}
	command := `doct restore $'Sam\'s plan.md' ` + id + " --confirm " + preview.Guard
	if text := invoke(t, "restore", path, id); !strings.Contains(text, command) || !strings.Contains(text, "cancel") {
		t.Errorf("missing confirmation or cancellation instructions: %s", text)
	}
	for _, args := range [][]string{
		{"restore", path, id, "--confirm"}, {"restore", path, id, "--confirm="},
		{"restore", path, id, "--confirm", " "}, {"restore", path, id, "--confirm", "--json"},
		{"restore", path, id, "--confirm", preview.Guard, "--confirm=" + preview.Guard},
		{"restore", path, id, "--force"}, {"show", path, list.Entries[0].Revision},
		{"show", path, id[:len(id)-1]}, {"compare", path, id, id, "--asset=unused.png"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatalf("%q: expected failure without output, got %v, %q", args, err, out.String())
		}
	}
	if current := invoke(t, "read", path); current != "new" {
		t.Fatalf("unconfirmed restore changed the file: %q", current)
	}
	result := invoke(t, "restore", path, id, "--confirm="+preview.Guard)
	if !strings.Contains(result, id) || invoke(t, "read", path) != old {
		t.Fatalf("expected exact restore from %q: %s", id, result)
	}
	if same := invoke(t, "restore", path, id); !strings.Contains(same, "unchanged") || strings.Contains(same, "--confirm") {
		t.Fatalf("unchanged restore offered a write: %s", same)
	}
}
