package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func referencePair(t *testing.T, path string) (id, token string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Lee")
	if err := os.WriteFile(path, []byte("Café: plan\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	id = discussionResult(t, "highlight", path, "--quote", "plan").Thread.ID
	return id, strings.TrimSuffix(invoke(t, "reference", path, id), "\n")
}

func TestReferenceFollowCurrentDetail(t *testing.T) {
	const path = "./-our plan.MARKDOWN"
	id, token := referencePair(t, path)
	invoke(t, "comment", path, "--quote", "plan", "--body", "Unrelated question")
	const replacement = "new\nwording\x1b[2J"
	invoke(t, "suggest", path, id, "--with", replacement)
	invoke(t, "reply", path, id, "--body", "Why?\r\a")
	plain := invoke(t, "follow", path, token)
	if plain != invoke(t, "thread", path, id) || strings.ContainsAny(plain, "\x1b\r\a") || !strings.Contains(plain, "Why?") {
		t.Fatalf("expected terminal-safe current discussion, got %q", plain)
	}
	r := discussionResult(t, "follow", path, token)
	if r.Path != path || r.Thread == nil || r.Thread.ID != id || len(r.Thread.Controls) != 2 ||
		len(r.Thread.Suggestions) != 1 || r.Diffs[r.Thread.Suggestions[0].ID] != "- plan\n+ new\n+ wording\x1b[2J" {
		t.Fatalf("missing local identity, current controls or exact diff: %+v", r)
	}
	if r.Actor != nil || len(r.Work) != 1 || r.Work[0].ThreadID != id || len(r.Work[0].Items) != 2 ||
		r.Work[0].Items[0].MessageID != r.Thread.Messages[0].ID || r.Work[0].Items[1].SuggestionID != r.Thread.Suggestions[0].ID {
		t.Fatalf("expected only the referenced reply and pending proposal, without an authenticated actor: %+v", r)
	}
}

func rejectReference(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	if err == nil || out.Len() != 0 {
		t.Fatalf("%q: expected failure with no output, got %v and %q", args, err, out.String())
	}
	return diagnostic(err)
}

func TestReferenceArguments(t *testing.T) {
	const path = "./-notes.md"
	id, token := referencePair(t, path)
	for _, args := range [][]string{
		{"reference"}, {"reference", path}, {"reference", path, "\t "}, {"reference", path, "-id"},
		{"reference", path, "\xff"}, {"reference", path, id, "--json"}, {"reference", path, id, "--asset=photo.png"},
		{"follow"}, {"follow", path}, {"follow", path, token, "--json=true"}, {"follow", path, token, "--json", "--json"},
		{"follow", path, "--json", token}, {"follow", path, token, "--asset=photo.png"}, {"follow", path, token, "extra"},
	} {
		rejectReference(t, args...)
	}
	for _, bad := range []string{"-notes.md", "notes.html", "HTTP://example.invalid/p.md", "file:///p.md"} {
		for _, args := range [][]string{{"reference", bad, id}, {"follow", bad, token}} {
			if got := rejectReference(t, args...); !strings.Contains(got, "local Markdown") {
				t.Errorf("%q: expected local path error, got %s", args, got)
			}
		}
	}
	// Validate the entire untrusted token before looking up the file.
	got := rejectReference(t, "follow", "absent.md", token+"\nprivate\x1b[2J")
	if !strings.Contains(got, "invalid discussion reference") || strings.Contains(got, "private") {
		t.Fatalf("unexpected malformed-reference error: %q", got)
	}
}

func TestReferenceReadFailures(t *testing.T) {
	id, token := referencePair(t, "original.md")
	for _, tc := range []struct{ name, source, review, want string }{
		{"missing source", "", "", "broken.md"},
		{"invalid source", "partial\xff", "", "UTF-8"},
		{"missing review", "Café: plan\r\n", "", "missing adjacent review"},
		{"non-file review", "Café: plan\r\n", "directory", "regular file"},
		{"invalid review", "Café: plan\r\n", `{"private":"retained"}`, "invalid review"},
		{"future review", "Café: plan\r\n", `{"version":999,"document_id":"private","threads":[]}`, "unsupported review version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const path, sidecar = "broken.md", "broken.md.doct.json"
			if tc.source != "" {
				if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.review == "directory" {
				if err := os.Mkdir(sidecar, 0700); err != nil {
					t.Fatal(err)
				}
			} else if tc.review != "" {
				if err := os.WriteFile(sidecar, []byte(tc.review), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"reference", path, id}, {"follow", path, token, "--json"}} {
				got := rejectReference(t, args...)
				if !strings.Contains(got, tc.want) || strings.Contains(got, "private") || strings.Contains(got, "retained") {
					t.Errorf("%s: expected safe %q error, got %q", args[0], tc.want, got)
				}
			}
			if tc.review == "" {
				if _, err := os.Lstat(sidecar); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected sidecar after failed read: %v", err)
				}
			}
		})
	}
}

func TestReferenceOutputFailure(t *testing.T) {
	const path = "draft.md"
	id, token := referencePair(t, path)
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	for _, args := range [][]string{{"reference", path, id}, {"follow", path, token}, {"follow", path, token, "--json"}} {
		if err := run(args, w); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%q: expected closed pipe error, got %v", args, err)
		}
	}
}
