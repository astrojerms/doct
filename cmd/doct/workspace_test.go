package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/catalog"
)

func TestWorkspaceRejectsUnsafeCommandsBeforeContact(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unsafe workspace invocation contacted %s", r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	for _, args := range [][]string{
		{"init", "a.md"}, {"serve"}, {"migrate", "A", "--to=project"},
		{"list", "--allow=A"}, {"list", "--offset=0"}, {"list", "--json", "--json"},
		{"search", "--query=x", "--query=y"}, {"search", "--offset=-1"}, {"search", "--offset=18446744073709551616"},
		{"inbox", "--as=jo", "--author=jo"}, {"mcp", "--as=jo"}, {"mcp", "--allow=A"},
		{"doc"}, {"doc", "", "read"}, {"doc", "../a.md", "read"}, {"doc", "A", "read", "local.md"},
		{"doc", "A", "init"}, {"doc", "A", "purge", "m"}, {"doc", "A", "export"},
		{"doc", "A", "artifacts", "--asset=x.png"}, {"doc", "A", "threads", "--asset=x.png"},
		{"tui", "--asset=x.png"}, {"mcp", "--as=jo", "--allow=A", "--asset=x.png"},
		{"doc", "A", "migrate", "--to=project"}, {"doc", "A", "author", "--set=jo"},
		{"doc", "A", "watch"}, {"doc", "A", "accept", "s", "--guard=g"},
		{"doc", "A", "accept", "s", "--revision=r"}, {"doc", "A", "comment", "--body=hi", "--quote=\xff"},
		{"doc", "A", "comment", "--body=hi", "--quote=x", "--author=" + strings.Repeat("λ", 2049)},
		{"doc", "A", "link", "m", "--thread=t"}, {"doc", "A", "link", "--thread=t", "--start=0"},
		{"doc", "A", "link", "--revision=r", "--end=1"}, {"doc", "A", "link", "--revision=r", "--start=1", "--end=1"},
		{"doc", "A", "follow", "#document?document=B"}, {"doc", "A", "follow", server.URL},
	} {
		var out bytes.Buffer
		if err := run(append([]string{"workspace", server.URL}, args...), &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: expected failure and empty stdout, got %v and %q", args, err, out.String())
		}
	}
}

func workspaceReview(t *testing.T, source string) agentops.ReviewResult {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("workspace files require Linux or macOS")
	}
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "jo")
	if err := os.WriteFile("notes.md", []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	r := discussionResult(t, "init", "notes.md")
	invoke(t, "workspace", ".", "init", "notes.md")
	return r
}

func TestWorkspaceInitRejectsMalformedOriginEvenIfLocalDirectoryExists(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("workspace files require Linux or macOS")
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("https:review", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("https:review/notes.md", []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", "https:review/notes.md")
	var out bytes.Buffer
	if err := run([]string{"workspace", "https:review", "init", "notes.md"}, &out); err == nil || out.Len() != 0 {
		t.Fatalf("unexpected local fallback: %v, %q", err, out.String())
	}
	if _, err := os.Stat("https:review/doct.workspace.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected workspace creation: %v", err)
	}
}

func TestWorkspaceDocumentOutputAndLinks(t *testing.T) {
	const source = "λ text λ\r\n"
	r := workspaceReview(t, source)
	doc := func(args ...string) string {
		t.Helper()
		return invoke(t, append([]string{"workspace", ".", "doc", r.DocumentID}, args...)...)
	}
	if got := doc("read"); got != source {
		t.Fatalf("plain read did not preserve bytes: %q", got)
	}
	var snapshot agentops.Source
	if err := json.Unmarshal([]byte(doc("read", "--json")), &snapshot); err != nil || snapshot.Path != "notes.md" || snapshot.DocumentID != r.DocumentID || snapshot.Markdown != source {
		t.Fatalf("wrong workspace snapshot: %+v, %v", snapshot, err)
	}
	passage := strings.TrimSpace(doc("link", "--revision", r.Revision, "--start=0", "--end=2"))
	if got := doc("follow", passage); !strings.Contains(got, "bytes [0, 2)") || !strings.Contains(got, r.DocumentID) {
		t.Fatalf("wrong passage: %q", got)
	}
	const body = "@sam check\x1b[2J\r"
	added := discussionResult(t, "workspace", ".", "doc", r.DocumentID, "comment", "--quote=text", "--body", body)
	thread, message := added.Thread.ID, added.Thread.Messages[0].ID
	for _, tc := range []struct {
		args                  []string
		kind, thread, message string
	}{
		{nil, "document", "", ""},
		{[]string{"--thread", thread}, "thread", thread, ""},
		{[]string{message}, "message", thread, message},
	} {
		fragment := strings.TrimSpace(doc(append([]string{"link"}, tc.args...)...))
		var got agentops.LinkResult
		if err := json.Unmarshal([]byte(doc("follow", fragment, "--json")), &got); err != nil || got.DocumentID != r.DocumentID || got.Kind != tc.kind || got.ThreadID != tc.thread || got.MessageID != tc.message {
			t.Errorf("wrong destination for %q: %+v, %v", fragment, got, err)
		}
	}
	for _, args := range [][]string{{"search", "--query=check", "--author=jo", "--status=open"}, {"inbox", "--as=sam"}} {
		got := invoke(t, append([]string{"workspace", "."}, args...)...)
		if !strings.Contains(got, thread) || !strings.Contains(got, r.DocumentID) || !strings.Contains(got, "notes.md") || strings.ContainsAny(got, "\x1b\r") {
			t.Errorf("unsafe or incomplete %s result: %q", args[0], got)
		}
	}
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	if err := run([]string{"workspace", ".", "doc", r.DocumentID, "watch", "--json"}, writer); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("workspace watch output failure: %v", err)
	}
}

func TestWorkspaceSearchPagination(t *testing.T) {
	r := workspaceReview(t, strings.Repeat("x ", 201))
	if got := invoke(t, "workspace", ".", "search", "--query=x"); !strings.Contains(got, "--offset 200") {
		t.Fatal("missing continuation for first search page")
	}
	var page catalog.Result
	err := json.Unmarshal([]byte(invoke(t, "workspace", ".", "search", "--query=x", "--offset=200", "--json")), &page)
	if err != nil || page.HasMore || len(page.Matches) != 1 || page.Matches[0].Start != 400 || page.Matches[0].DocumentID != r.DocumentID {
		t.Fatalf("wrong search continuation: %+v, %v", page, err)
	}
	var out bytes.Buffer
	err = run([]string{"workspace", ".", "doc", r.DocumentID, "search", "--query=x", "--json"}, &out)
	if !errors.Is(err, agentops.ErrSearchLimit) || out.Len() != 0 {
		t.Fatalf("oversize document search must direct to paged workspace search, got %v and %q", err, out.String())
	}
}
