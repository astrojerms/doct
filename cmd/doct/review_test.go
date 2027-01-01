package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
)

func TestReviewHelp(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--help"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"serve PATH [--addr 127.0.0.1:7331]", "session URL", "tui PATH [--author NAME]",
		"read [--json] PATH", "init PATH", "highlight PATH", "comment PATH", "threads PATH",
		"thread PATH ID", "reply PATH ID", "resolve PATH ID", "reopen PATH ID", "reattach PATH ID",
		"--quote", "--start", "--body", "--author", "--revision", "--open", "--resolved",
		"artifacts PATH", "comment PATH --target JSON", "--expected-document-id ID", "--instance INSTANCE",
		"questions PATH", "doc ID questions", "version 8", "technical artifact member requires version 9",
		"whole HTML artifact comment requires version 10",
		"tui PATH [--author NAME] [--asset RELATIVE ...]", "version 5",
		"outline PATH", "section PATH ID", "changes PATH", "watch PATH", "--since CURSOR",
		"suggest PATH THREAD_ID --with TEXT", "accept PATH SUGGESTION_ID", "reject PATH SUGGESTION_ID",
		"assign PATH THREAD_ID --to NAME", "unassign PATH THREAD_ID", "inbox PATH --as NAME",
		"request PATH THREAD_ID --to NAME --body QUESTION", "summary PATH", "notifications PATH --as NAME",
		"complete PATH REQUEST_ID --body EVIDENCE --revision REV", "approve PATH REQUEST_ID --body EVIDENCE --revision REV",
		"mcp PATH --as NAME", "reader|commenter|editor", "mcp HTTPS_URL --as NAME", "reader|commenter|proposer",
	} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("missing %q in help", text)
		}
	}
}

func TestReviewRejectsBadArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "reviewer")
	const path = "a.md"
	if err := os.WriteFile(path, []byte("λ λ"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"tui"}, {"tui", path, "--json"}, {"tui", path, "--revision", "old"},
		{"tui", path, "--author", " "}, {"tui", path, "--body", "a"}, {"tui", path, path},
		{"init"}, {"init", ""}, {"init", "-"}, {"init", path, path}, {"init", "\xff"},
		{"init", path, "--author", "x"}, {"init", path, "--revision="}, {"init", path, "--json", "--json"},
		{"threads", path, "--revision", "x"}, {"threads", path, "--open", "--resolved"},
		{"threads", path, "--unknown"}, {"threads", path, "--open=false"},
		{"questions"}, {"questions", path, "other"}, {"questions", path, "--asset=x"}, {"questions", path, "--author=Jo"},
		{"questions", path, "--answer={}"}, {"comment", path, "--quote=λ", "--start=0", "--body=x", "--answer={}"},
		{"highlight", path}, {"highlight", path, "--quote", ""}, {"highlight", path, "--quote", "\xff"},
		{"highlight", path, "--quote", "λ", "--start", "0", "--body", "x"},
		{"highlight", path, "--quote", "λ", "--start", "0", "--author", "\t "},
		{"highlight", path, "--quote", "λ", "--start", "0", "--author", "\xff"},
		{"highlight", path, "--quote", "λ", "--start", "0", "--start", "3"},
		{"highlight", path, "--quote", "λ", "--start", "-1"},
		{"highlight", path, "--quote", "λ", "--start", "0x0"},
		{"highlight", path, "--quote", "λ", "--start", "18446744073709551616"},
		{"highlight", path, "--quote", "λ", "--start", "1"},
		{"comment", path, "--quote", "λ λ"}, {"comment", path, "--quote", "λ λ", "--body", "--json"},
		{"comment", path, "--quote", "λ λ", "--body", ""}, {"comment", path, "--quote", "λ λ", "--body", " \t\n"},
		{"comment", path, "--quote", "λ λ", "--body", "\xff"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatalf("args %q: want error and no output, got %v, %q", args, err, out.Bytes())
		}
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected invocation created a review: %v", err)
	}
}

func TestTUIAuthor(t *testing.T) {
	for _, tc := range []struct {
		env  string
		args []string
		want string
	}{
		{"", nil, ""}, // The TUI can load and change the saved default.
		{"Ada", nil, "Ada"},
		{"Ada", []string{"--author=Lin"}, "Lin"},
	} {
		t.Setenv("DOCT_AUTHOR", tc.env)
		cmd := newCommand("tui")
		if err := cmd.parse(append([]string{"http://127.0.0.1:7331"}, tc.args...)); err != nil || cmd.Author != tc.want {
			t.Errorf("tui %v: author %q, error %v; want %q", tc.args, cmd.Author, err, tc.want)
		}
	}
}

func TestThreadArgumentErrors(t *testing.T) {
	for _, args := range [][]string{
		{"thread", "a.md"}, {"thread", "a.md", "--json"}, {"thread", "a.md", "\t "},
		{"thread", "a.md", "\xff"}, {"thread", "a.md", "id", "--open"},
		{"reply", "a.md", "id"}, {"reply", "a.md", "id", "--body", "\t"},
		{"reply", "a.md", "id", "--body", "text", "--quote", "text"},
		{"resolve", "a.md", "id", "--author", "a"}, {"reopen", "a.md", "id", "extra"},
		{"reattach", "a.md", "id"}, {"reattach", "a.md", "id", "--quote", "x", "--body", "x"},
	} {
		cmd := newCommand(args[0])
		if err := cmd.parse(args[1:]); err == nil {
			t.Errorf("accepted invalid arguments %q", args)
		}
	}
}

func TestCommentTextAndAuthors(t *testing.T) {
	t.Chdir(t.TempDir())
	isolatePreferences(t)
	if err := os.WriteFile("a.md", []byte(" a123456 "), 0600); err != nil {
		t.Fatal(err)
	}
	const body = "--keep this\r\nand trailing spaces  "
	for _, tc := range []struct{ env, flag, want string }{
		{"", "", "local"}, {"Alice", "", "Alice"}, {"Alice", "Bob", "Bob"},
		{"\xff", "Bob", "Bob"}, {"\xff", "", ""}, {" \n", "", ""},
	} {
		t.Setenv("DOCT_AUTHOR", tc.env)
		args := []string{"comment", "a.md", "--json", "--start=08", "--quote", " ", "--body=" + body}
		if tc.flag != "" {
			args = append(args, "--author", tc.flag)
		}
		var out bytes.Buffer
		err := run(args, &out)
		if tc.want == "" {
			if err == nil || out.Len() != 0 {
				t.Fatalf("invalid author %q: got %v, %q", tc.env, err, out.Bytes())
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var got agentops.ReviewResult
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		th := got.Thread
		if th == nil || th.Author != tc.want || th.OriginalQuote != " " || th.Location.Start == nil || *th.Location.Start != 8 ||
			len(th.Messages) != 1 || th.Messages[0].Author != tc.want || th.Messages[0].Body != body {
			t.Fatalf("author %q, flag %q: unexpected result %s", tc.env, tc.flag, out.Bytes())
		}
	}
}

func TestFilteredThreadsAfterEdit(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "a.md"
	if err := os.WriteFile(path, []byte("first second third"), 0600); err != nil {
		t.Fatal(err)
	}
	query := func(args ...string) agentops.ReviewResult {
		t.Helper()
		var out bytes.Buffer
		if err := run(append(args, "--json"), &out); err != nil {
			t.Fatal(err)
		}
		var r agentops.ReviewResult
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := query("highlight", path, "--quote", "first").Thread
	second := query("highlight", path, "--quote", "second").Thread
	third := query("highlight", path, "--quote", "third").Thread
	query("resolve", path, first.ID)
	query("resolve", path, third.ID)
	if err := os.WriteFile(path, []byte("second second"), 0600); err != nil {
		t.Fatal(err)
	}

	open := query("threads", path, "--open")
	if len(open.Threads) != 1 || open.Threads[0].ID != second.ID || open.Threads[0].Location.State != "ambiguous" {
		t.Fatalf("unexpected open threads: %+v", open.Threads)
	}
	detail := query("thread", path, third.ID)
	if detail.Thread == nil || detail.Thread.ID != third.ID || detail.Thread.Location.State != "detached" {
		t.Fatalf("unexpected thread: %+v", detail.Thread)
	}
	var out bytes.Buffer
	if err := run([]string{"thread", path, "unknown", "--json"}, &out); err == nil || out.Len() != 0 {
		t.Fatalf("missing ID: got %v, %q", err, out.String())
	}
}

func TestReviewTerminalOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	const quote, body, author = "passage\x1b[2J", "message\r\x07", "name\u009b"
	if err := os.WriteFile("a.md", []byte(quote), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"comment", "a.md", "--quote", quote, "--author", author, "--body", body}, &out); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"open", "attached", "[0, 11)", strconv.Quote(quote), strconv.Quote(author), strconv.Quote(body)} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("missing %q in %q", text, out.String())
		}
	}
	err := run([]string{"threads", "missing\x1b[2J"}, &out)
	if err == nil || strings.ContainsAny(out.String()+diagnostic(err), "\x1b\r\x07\u009b") {
		t.Errorf("expected safe terminal output, got %q and %v", out.String(), err)
	}
}

func TestReviewOutputFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a.md", []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	for _, args := range [][]string{{"highlight", "a.md", "--quote", "text"}, {"threads", "a.md", "--json"}} {
		if err := run(args, w); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("args %q: got %v, want closed pipe error", args, err)
		}
	}
	var out bytes.Buffer
	if err := run([]string{"threads", "a.md"}, &out); err != nil || !strings.Contains(out.String(), "text") {
		t.Fatalf("expected committed highlight despite delivery error: %v, %q", err, out.String())
	}
}
