package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
)

func invoke(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatalf("%q: %v", args, err)
	}
	return out.String()
}

func TestAgentCommandArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "Display Name")
	const path = "draft.md"
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	var r agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, "highlight", path, "--quote", "source", "--json")), &r); err != nil {
		t.Fatal(err)
	}
	id := r.Thread.ID
	for _, args := range [][]string{
		{"suggest", path, id}, {"suggest", path, id, "--with"}, {"suggest", path, id, "--with", "--json"},
		{"suggest", path, id, "--with=", "--with=text"}, {"suggest", path, id, "--with=", "--author", " "},
		{"suggest", path, id, "--with=", "--quote", "x"}, {"assign", path, id}, {"assign", path, id, "--to", ""},
		{"unassign", path, id, "--to", "Lee"}, {"inbox", path}, {"inbox", path, "--as=@Lee"},
		{"accept", path}, {"reject", path, "--json"}, {"section", path}, {"outline", path, "--revision", "old"},
		{"changes", path, "--since="}, {"changes", path, "--since", "bad"}, {"watch", path},
		{"mcp", path}, {"mcp", path, "--as", "sam", "--role", "admin"}, {"mcp", path, "--as", "sam", "--json"},
		{"search"}, {"search", path, "--query"}, {"search", path, "--query=", "--query=other"},
		{"search", path, "--author", " "}, {"search", path, "--assignee=@sam"}, {"search", path, "--assignee="},
		{"search", path, "--status="}, {"search", path, "--status", "all"}, {"search", path, "--unread"},
		{"search", path, "--open"}, {"search", path, "--revision", "old"}, {"threads", path, "--status", "open"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: expected failure without output, got %v and %q", args, err, out.String())
		}
	}
	for _, with := range [][]string{{"--with", ""}, {"--with="}} {
		args := append([]string{"suggest", path, id, "--json"}, with...)
		var proposal agentops.SuggestionResult
		if err := json.Unmarshal([]byte(invoke(t, args...)), &proposal); err != nil {
			t.Fatal(err)
		}
		if proposal.Suggestion.Author != "Display Name" || proposal.Suggestion.Replacement != "" || proposal.Diff != "- source" {
			t.Fatalf("unexpected deletion: %+v", proposal)
		}
	}
}

func TestAgentTerminalAndJSONDetails(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "draft.md"
	const source = "# Heading\x1b[2J\n\nUse old text.\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var r agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, "highlight", path, "--quote", "old", "--author", "Lee", "--json")), &r); err != nil {
		t.Fatal(err)
	}
	id := r.Thread.ID
	invoke(t, "assign", path, id, "--to=sam")
	const replacement = "new\nsecond\x1b[2J\r"
	var proposal agentops.SuggestionResult
	if err := json.Unmarshal([]byte(invoke(t, "suggest", path, id, "--with", replacement, "--author", "Ada\a", "--json")), &proposal); err != nil {
		t.Fatal(err)
	}
	var detail agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, "thread", path, id, "--json")), &detail); err != nil {
		t.Fatal(err)
	}
	s := proposal.Suggestion
	if detail.Thread.Assignee != "sam" || len(detail.Thread.Suggestions) != 1 || detail.Thread.Suggestions[0].ID != s.ID ||
		detail.Thread.Suggestions[0].Replacement != replacement || detail.Diffs[s.ID] != proposal.Diff {
		t.Fatalf("missing assignment or proposal: %+v", detail)
	}
	for _, out := range []string{invoke(t, "thread", path, id), invoke(t, "changes", path)} {
		for _, part := range []string{"sam", s.ID, "pending", "Ada", "- old", "+ new", "+ second"} {
			if !strings.Contains(out, part) {
				t.Errorf("missing %q in %q", part, out)
			}
		}
		if strings.ContainsAny(out, "\x1b\r\a") {
			t.Errorf("raw controls in %q", out)
		}
	}
	for _, out := range []string{invoke(t, "outline", path), invoke(t, "reject", path, s.ID)} {
		if strings.ContainsAny(out, "\x1b\r\a") {
			t.Errorf("raw controls in %q", out)
		}
	}
}

func TestSearchKeepsFiltersLocalAndEscapesRemoteDisplay(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/api/document" || r.ContentLength != 0 {
			t.Errorf("unexpected search request: %s %s", r.Method, r.RequestURI)
		}
		io.WriteString(w, `{"revision":"rev\u001b[2J","threads":[{"id":"th\r","author":"Jo","status":"open",
			"location":{"state":"detached"},"messages":[{"id":"msg","author":"Lee\u0007","body":"what\u001b[2J"}]}]}`)
	}))
	defer server.Close()
	out := invoke(t, "search", server.URL, "--author", "Jo", "--query", "what")
	if !strings.Contains(out, "msg") || !strings.Contains(out, `what\x1b[2J`) || strings.ContainsAny(out, "\x1b\r\a") {
		t.Fatalf("expected escaped search result, got %q", out)
	}
}

func TestAgentTerminalEscapesSessionSuggestionRevision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"revision":"current","threads":[{"id":"thread","location":{"state":"detached"},
			"suggestions":[{"id":"edit","status":"pending","anchor":{"revision":"old\u001b[2J\r","start":4,"quote":"one"},"replacement":"two"}]}]}`)
	}))
	defer server.Close()
	out := invoke(t, "thread", server.URL, "thread")
	if !strings.Contains(out, `"old\x1b[2J\r"`) || strings.ContainsAny(out, "\x1b\r") {
		t.Fatalf("expected escaped suggestion revision in %q", out)
	}
}

func TestSectionReadsExactBytesDespiteCorruptReview(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "./notes.md"
	const section = "# Café\r\n\r\n## Child\r\nBody  \r\n"
	if err := os.WriteFile(path, []byte("intro\r\n"+section+"# Next"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var outline agentops.Outline
	if err := json.Unmarshal([]byte(invoke(t, "outline", path, "--json")), &outline); err != nil {
		t.Fatal(err)
	}
	if len(outline.Sections) != 3 {
		t.Fatalf("missing headings in outline: %+v", outline)
	}
	id := outline.Sections[0].ID
	if got := invoke(t, "section", path, id); got != section {
		t.Fatalf("incorrect section bytes: %q", got)
	}
	var result agentops.Source
	if err := json.Unmarshal([]byte(invoke(t, "section", path, id, "--json")), &result); err != nil {
		t.Fatal(err)
	}
	if result.Path != path || result.ID != id || result.Revision != outline.Revision || result.Markdown != section {
		t.Fatalf("incorrect section scope: %+v", result)
	}
}

func TestLocalCommandsNeverContactSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	u := server.URL
	for _, args := range [][]string{
		{"outline", u}, {"section", u, "section"}, {"changes", u}, {"watch", u, "--json"},
		{"purge", u, "id", "--json"}, {"purge", u, "id", "--confirm=guard"},
		{"assign", u, "id", "--to=Lee"}, {"unassign", u, "id"}, {"inbox", u, "--as=Lee"},
		{"suggest", u, "id", "--with="}, {"accept", u, "id"}, {"reject", u, "id"}, {"mcp", u, "--as=Lee"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || !strings.Contains(err.Error(), "local") || out.Len() != 0 {
			t.Errorf("%q: expected local-only diagnostic, got %v and %q", args, err, out.String())
		}
	}
}

func TestWatchStopsOnOutputError(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("notes.md", []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := run([]string{"watch", "notes.md", "--json"}, w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected watch delivery failure, got %v", err)
	}
}
