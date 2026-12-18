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
		{"request", path, id, "--body=How?"}, {"request", path, id, "--to=Lee"},
		{"request", path, id, "--body=How?", "--to=@Lee"}, {"request", path, id, "--body= ", "--to=Lee"},
		{"request", path, id, "--body=How?", "--to=Lee", "--to=Sam"}, {"request", path, id, "--body=How?", "--to=Lee", "--guard= "},
		{"notifications", path}, {"notifications", path, "--as=@Lee"}, {"notifications", path, "--as=Lee", "--author=Jo"},
		{"summary", path, "--as=Lee"}, {"summary", path, "--revision=rev"},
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

func TestReviewEvidenceTerminalOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	isolatePreferences(t)
	const path = "draft.md"
	const quote, question, evidence = "café\x1b[2J", "Ready?\r\n", "--yes\a"
	if err := os.WriteFile(path, []byte(quote), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "author", "--set=Jo")
	first := discussionResult(t, "highlight", path, "--quote", quote)
	id := first.Thread.ID
	request := discussionResult(t, "request", path, id, "--to=sam", "--body", question).Thread.Messages[0]
	if request.Author != "Jo" || request.Body != question || request.Request == nil || request.Request.Quote != quote {
		t.Fatalf("missing reviewed bytes or saved author: %+v", request)
	}
	t.Setenv("DOCT_AUTHOR", "sam")
	answer := discussionResult(t, "approve", path, request.ID, "--revision", first.Revision, "--body="+evidence).Thread.Messages[1]
	if answer.Author != "sam" || answer.Body != evidence || answer.Response == nil || answer.Response.RequestID != request.ID {
		t.Fatalf("missing response reference or evidence: %+v", answer)
	}
	for _, args := range [][]string{{"thread", path, id}, {"changes", path}, {"summary", path}, {"notifications", path, "--as=Jo"}} {
		out := invoke(t, args...)
		for _, part := range []string{id, request.ID, answer.ID, "approve", "sam"} {
			if !strings.Contains(out, part) {
				t.Errorf("missing %q from %s output: %q", part, args[0], out)
			}
		}
		if strings.ContainsAny(out, "\x1b\r\a") {
			t.Errorf("raw terminal control in %s: %q", args[0], out)
		}
	}
}

func TestSessionAgentAttribution(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"revision":"now","threads":[{"id":"th","location":{"state":"detached"},"messages":[
			{"id":"q","author":"Jo","body":"Why?","request":{"quote":"a","start":0,"to":"sam","revision":"old\u001b[2J"}},
			{"id":"m","agent":true,"author":"sam","body":"Proof","response":{"request_id":"q","outcome":"complete"}}],
			"suggestions":[
				{"id":"s","agent":true,"author":"sam","status":"pending","anchor":{"revision":"old","quote":"a"},"replacement":"b"},
				{"id":"legacy","agent":true,"author":"bot","status":"accepted","anchor":{"revision":"old","quote":"a"},"replacement":"c"},
				{"id":"other","author":"Lee","status":"rejected","anchor":{"revision":"old","quote":"a"},"replacement":"d"}]}]}`)
	}))
	defer server.Close()
	for _, args := range [][]string{{"thread", server.URL, "th"}, {"summary", server.URL}, {"notifications", server.URL, "--as=Jo"}, {"search", server.URL, "--query=Proof"}} {
		out := invoke(t, args...)
		if !strings.Contains(out, `by agent "sam"`) || strings.ContainsAny(out, "\x1b\r\a") {
			t.Errorf("%s: missing agent label or unsafe output: %q", args[0], out)
		}
		requests, work, _ := strings.Cut(out, "Remaining work:")
		if args[0] == "summary" && (!strings.Contains(requests, "Stale") || !strings.Contains(requests, "Pending suggestion") ||
			strings.Count(requests, `by agent "sam"`) != 2 || strings.Count(work, `suggestion "s" by agent "sam"`) != 2) {
			t.Errorf("stale completion or pending proposal missing attribution: %q", out)
		}
		if args[0] == "summary" && (!strings.Contains(work, `suggestion "legacy" proposed by agent "bot": accepted, result unknown`) ||
			!strings.Contains(work, `suggestion "other" proposed by "Lee": rejected`)) {
			t.Errorf("missing proposer or decision in remaining work: %s", work)
		}
		if args[0] == "thread" && (!strings.Contains(out, `Suggestion "legacy": accepted; proposed by agent "bot" at `) ||
			!strings.Contains(out, `Suggestion "other": rejected; proposed by "Lee" at `)) {
			t.Errorf("proposal authorship confused with decision: %s", out)
		}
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

func TestUnsafeCommandsNeverContactSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	u := server.URL
	for _, args := range [][]string{
		{"purge", u, "id", "--json"}, {"purge", u, "id", "--confirm=guard"}, {"mcp", u, "--as=Lee"},
		{"artifacts", u, "--asset=x.svg"}, {"threads", u, "--asset=x.svg"}, {"thread", u, "id", "--asset=x.svg"},
		{"comment", u, "--quote=text", "--body=question", "--asset=x.svg"},
		{"comment", u, "--target", `{"kind":"artifact","artifact":{"kind":"code","key":"id:panel"}}`, "--revision=rev", "--expected-document-id=", "--body=question"},
		{"comment", u, "--quote=text", "--instance=server", "--body=question"},
		{"tui", u, "--asset=x.svg"}, {"mcp", u, "--as=Lee", "--asset=x.svg"},
		{"accept", u, "id"}, {"accept", u, "id", "--guard=g"}, {"accept", u, "id", "--revision=rev"},
		{"complete", u, "id", "--body=proof"}, {"approve", u, "id", "--body=proof", "--revision= "},
		{"suggest", u, "id"}, {"request", u, "id", "--to=Lee", "--body= "},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: expected failure without output, got %v and %q", args, err, out.String())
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
