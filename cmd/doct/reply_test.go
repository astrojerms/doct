package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Supply real, seekable stdin so rejected invocations can prove they did
// not consume the caller's draft.
func replyStdin(t *testing.T, body string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "draft")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	t.Cleanup(func() {
		os.Stdin = old
		f.Close()
	})
	if _, err := f.WriteString(body); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	os.Stdin = f
	return f
}

func TestGuardedReplyRejectsArgumentsBeforeStdin(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Ada")
	const path = "notes.md"
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	first := discussionResult(t, "highlight", path, "--quote=source")
	id := first.Thread.ID
	guard := "--guard=" + first.Thread.Controls[0].Guard
	rev := "--revision=" + first.Revision
	const stdin = "--body-stdin"
	input := replyStdin(t, "private draft")
	reject := func(args ...string) {
		t.Helper()
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatalf("%q: got %v, stdout %q", args, err, out.String())
		}
	}
	for _, flags := range [][]string{
		{stdin}, {guard, stdin}, {rev, stdin}, {guard, "--body=x"}, {guard, rev},
		{guard, rev, "--body=x", stdin}, {stdin, guard, rev, "--body=x"},
		{guard, rev, "--body=", stdin}, {guard, rev, "--body", stdin},
		{guard, rev, "--body=  "}, {guard, rev, "--body=\xff"},
		{guard, rev, stdin, stdin}, {guard, rev, stdin + "=true"},
		{guard, rev, "--body=x", "--body=y"}, {guard, rev, stdin, guard},
		{guard, rev, stdin, rev}, {guard, rev, stdin, "--author=a", "--author=b"},
		{"--guard=", rev, stdin}, {"--guard= ", rev, stdin}, {"--guard", rev, stdin},
		{guard, "--revision=", stdin}, {guard, "--revision=\t", stdin},
		{guard, rev, stdin, "--author= "}, {guard, rev, stdin, "--json", "--json"},
		{guard, rev, stdin, "--asset=private.png"}, {guard, rev, stdin, "extra"},
	} {
		reject(append([]string{"reply", path, id}, flags...)...)
	}
	reject("reply", path, "--guard", guard, rev, stdin)
	reject("reply", "notes.txt", id, guard, rev, stdin)
	reject("reply", "HtTpS://", id, guard, rev, stdin)
	reject("reply", "file:///notes.md", id, guard, rev, stdin)
	reject("workspace", "project.md", "doc", "A", "reply", id, guard, rev, stdin)
	reject("comment", path, "--quote=source", stdin)
	// An option-looking inline value is still literal, not a second flag.
	second := discussionResult(t, "reply", path, id, rev, guard, "--body=--body-stdin", "--author=--Ada")
	third := discussionResult(t, "reply", path, id, rev, "--body=--guard")
	if got := second.Thread.Messages; len(got) != 1 || got[0].Body != stdin || got[0].Author != "--Ada" {
		t.Fatalf("guarded reply: %+v", got)
	}
	if got := third.Thread.Messages; len(got) != 2 || got[1].Body != "--guard" || got[1].Author != "Ada" {
		t.Fatalf("ordinary reply: %+v", got)
	}
	if offset, err := input.Seek(0, io.SeekCurrent); err != nil || offset != 0 {
		t.Fatalf("draft consumed: offset %d, error %v", offset, err)
	}
}

func TestGuardedReplyHTML(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Ada")
	const path = "notes.HtM"
	const quote = "Café <em>plan</em>."
	const source = "<p>" + quote + "</p><p>" + quote + "</p>"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	start := strings.LastIndex(source, quote)
	first := discussionResult(t, "comment", path, "--quote", quote, "--start", strconv.Itoa(start), "--body=Which one?")
	id := first.Thread.ID
	const body = "The second one.\r\nλ\n"
	replyStdin(t, body)
	args := []string{"reply", path, id, "--guard", first.Thread.Controls[0].Guard, "--revision", first.Revision, "--body-stdin"}
	sent := discussionResult(t, args...)
	if sent.Thread.ID != id || sent.Thread.Anchor.Quote != quote ||
		sent.Thread.Anchor.Start != start || len(sent.Thread.Messages) != 2 ||
		sent.Thread.Messages[1].Author != "Ada" || sent.Thread.Messages[1].Body != body {
		t.Fatalf("wrong guarded HTML reply: %+v", sent.Thread)
	}
	replyStdin(t, "stale reply")
	var out bytes.Buffer
	if err := run(args, &out); err == nil || out.Len() != 0 {
		t.Fatalf("stale guard accepted: %v, stdout %q", err, out.String())
	}
}

func TestGuardedReplyStdin(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Ada")
	const path = "notes.MaRkDoWn"
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	first := discussionResult(t, "highlight", path, "--quote=source")
	args := []string{"reply", path, first.Thread.ID, "--body-stdin", "--guard", first.Thread.Controls[0].Guard, "--revision", first.Revision, "--json"}
	for _, tc := range []struct {
		name, input string
		closed      bool
	}{
		{"empty", "", false}, {"blank", " \r\n\t\u2003", false},
		{"invalid", "private text\xff", false}, {"unreadable", "private text", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := replyStdin(t, tc.input)
			if tc.closed {
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			err := run(args, &out)
			if err == nil || out.Len() != 0 || !strings.Contains(err.Error(), "--body-stdin") || strings.Contains(err.Error(), "private text") {
				t.Fatalf("unsafe or missing rejection: %v, stdout %q", err, out.String())
			}
			if tc.closed && !errors.Is(err, os.ErrClosed) {
				t.Fatalf("lost input error: %v", err)
			}
		})
	}
	if got := discussionResult(t, "thread", path, first.Thread.ID).Thread.Messages; len(got) != 0 {
		t.Fatalf("failed stdin published messages: %+v", got)
	}
	const body = " \r\nλ and 漢字\r\n"
	replyStdin(t, body)
	sent := discussionResult(t, "reply", path, first.Thread.ID, "--revision", first.Revision,
		"--guard", first.Thread.Controls[0].Guard, "--body-stdin")
	if got := sent.Thread.Messages; len(got) != 1 || got[0].Author != "Ada" || got[0].Body != body {
		t.Fatalf("stdin reply: %+v", got)
	}
}
