package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func TestReattachCandidates(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Jo")
	const path = "plan.md"
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	review := func() string {
		t.Helper()
		data, err := os.ReadFile(path + ".doct.json")
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write("Original 界界")
	id := discussionResult(t, "comment", path, "--quote=Original", "--body=Why?").Thread.ID
	invoke(t, "reply", path, id, "--body=Evidence")
	invoke(t, "reattach", path, id, "--quote=界界")
	resolved := discussionResult(t, "resolve", path, id)
	before := review()
	prefix := strings.Repeat("é", 90) + "\r\n𐐀 "
	source := prefix + strings.Repeat("界", 43) + strings.Repeat("é", 90)
	write(source)
	inspect := func(flags ...string) placementPage {
		t.Helper()
		data := invoke(t, append([]string{"reattach-candidates", path, id, "--json"}, flags...)...)
		var page placementPage
		if err := json.Unmarshal([]byte(data), &page); err != nil || page.Path != path || page.DocumentID != resolved.DocumentID ||
			page.ThreadID != id || page.Quote != "界界" || page.Revision == "" || page.Candidates == nil || strings.Contains(data, `"markdown"`) {
			t.Fatalf("unexpected page: %v, %s", err, data)
		}
		return page
	}
	page := inspect()
	revision := page.Revision
	count := 0
	for {
		if page.Revision != revision || revision == resolved.Revision || len(page.Candidates) == 0 {
			t.Fatalf("unexpected revision or empty page: %+v", page)
		}
		for _, match := range page.Candidates {
			start := len(prefix) + count*len("界")
			if match.Start != start || match.End != start+len(page.Quote) || len(match.Before) > 72 || len(match.After) > 72 ||
				!strings.HasSuffix(source[:start], match.Before) || !strings.HasPrefix(source[match.End:], match.After) {
				t.Fatalf("wrong range or context for candidate %d: %+v", count, match)
			}
			count++
		}
		if page.NextStart == nil {
			break
		}
		page = inspect("--revision", revision, "--start", strconv.Itoa(*page.NextStart))
	}
	if count != 42 || review() != before {
		t.Fatalf("inspection changed discussion or missed overlaps: %d candidates", count)
	}
	if text := invoke(t, "reattach-candidates", path, id); !strings.Contains(text, "More matches:") || !strings.Contains(text, revision) {
		t.Fatalf("missing continuation or revision: %s", text)
	}
	last := strconv.Itoa(page.Candidates[len(page.Candidates)-1].Start)
	write(source + "!") // All the inspected ranges still match.
	for _, args := range [][]string{
		{"reattach-candidates", path, id, "--start", last, "--revision", revision},
		{"reattach", path, id, "--quote", page.Quote, "--start", last, "--revision", revision},
	} {
		var out bytes.Buffer
		if err := run(args, &out); !errors.Is(err, session.ErrStale) || out.Len() != 0 || review() != before {
			t.Fatalf("stale %s: %v, %s", args[0], err, out.Bytes())
		}
	}
	write("A different sentence")
	if none := inspect(); len(none.Candidates) != 0 || none.NextStart != nil || !strings.Contains(none.Guidance, "manually") || review() != before {
		t.Fatalf("expected manual recovery, got %+v", none)
	}
	write("Other 界界 here.\x1b[1m")
	one := inspect()
	if len(one.Candidates) != 1 || one.NextStart != nil || one.Candidates[0].Before != "Other " || review() != before ||
		discussionResult(t, "thread", path, id).Thread.Location.State != "detached" || strings.Contains(invoke(t, "reattach-candidates", path, id), "\x1b") {
		t.Fatalf("a single candidate is not proof: %+v", one)
	}
	got := discussionResult(t, "reattach", path, id, "--quote", one.Quote, "--revision", one.Revision,
		"--start", strconv.Itoa(one.Candidates[0].Start)).Thread
	if got.ID != id || got.Status != "resolved" || got.OriginalQuote != "Original" || got.Location.State != "attached" ||
		got.Anchor.Start != len("Other ") || !reflect.DeepEqual(got.Messages, resolved.Thread.Messages) {
		t.Fatalf("unexpected reattached discussion: %+v", got)
	}
}

func TestReattachCandidatesRejectsInvalidScope(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("plan.md", []byte("no review"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"reattach-candidates", "plan.md", "missing"},
		{"workspace", ".", "doc", "id", "reattach-candidates", "thread"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatalf("expected rejection of %q: %v, %s", args, err, out.Bytes())
		}
	}
	for _, flag := range []string{"--start=1", "--revision=r", "--asset=secret", "--author=Sam", "--quote=other"} {
		cmd := newCommand("reattach-candidates")
		if err := cmd.parse([]string{"plan.md", "id", flag}); err == nil {
			t.Errorf("accepted %q", flag)
		}
	}
	if _, err := os.Stat("plan.md.doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inspection created a review: %v", err)
	}
}
