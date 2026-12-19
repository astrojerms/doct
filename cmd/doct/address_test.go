package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/session"
)

func TestThreadJSONWorkTracksSelectedDiscussion(t *testing.T) {
	r := workspaceReview(t, "one two")
	a := discussionResult(t, "comment", "notes.md", "--quote=one", "--body=Why?")
	b := discussionResult(t, "comment", "notes.md", "--quote=two", "--body=When?")
	check := func(args []string, want string) {
		t.Helper()
		var got struct {
			Actor json.RawMessage     `json:"actor"`
			Work  []session.WorkGroup `json:"work"`
		}
		if err := json.Unmarshal([]byte(invoke(t, args...)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Actor != nil || got.Work == nil || want == "" && len(got.Work) != 0 ||
			want != "" && (len(got.Work) != 1 || got.Work[0].ThreadID != b.Thread.ID ||
				len(got.Work[0].Items) != 1 || got.Work[0].Items[0].MessageID != want) {
			t.Errorf("wrong thread evidence: %+v", got)
		}
	}
	check([]string{"thread", "notes.md", b.Thread.ID, "--json"}, b.Thread.Messages[0].ID)
	invoke(t, "resolve", "notes.md", a.Thread.ID)
	check([]string{"workspace", ".", "doc", r.DocumentID, "thread", a.Thread.ID, "--json"}, "")
}

func TestThreadRefusesRejectedAppliedRevision(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"revision":"now","threads":[{"id":"t","suggestions":[{"id":"s","status":"rejected","applied_revision":"sha256:` + strings.Repeat("a", 64) + `"}]}]}`))
	}))
	defer server.Close()
	for _, args := range [][]string{{"thread", server.URL, "t"}, {"thread", server.URL, "t", "--json"}} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("exposed impossible decision: %v, %q", err, out.String())
		}
	}
}

func TestAddressHistoryOnFeedbackAndProposal(t *testing.T) {
	workspaceReview(t, "beta")
	const path = "notes.md"
	th := discussionResult(t, "comment", path, "--quote=beta", "--body=Why beta?").Thread
	id, question := th.ID, th.Messages[0].ID
	invoke(t, "suggest", path, id, "--with=gamma")
	report := func() *session.Thread {
		t.Helper()
		r := discussionResult(t, "thread", path, id)
		return discussionResult(t, "address", path, id, "--message", question, "--body=See proposal.",
			"--revision", r.Revision, "--guard", r.Thread.Controls[0].Guard, "--suggestion", r.Thread.Suggestions[0].ID).Thread
	}
	th = report()
	first := th.Messages[1].ID
	invoke(t, "edit", path, question, "--guard", th.Controls[1].Guard, "--body=When will beta change?")
	th = report()
	second := th.Messages[2].ID

	// The same proposal now has one historical report and one current
	// report. Each reverse link must tell the two apart without relying on
	// the proposal's own staleness or the state of the thread.
	check := func(text string, count int, labels ...string) {
		t.Helper()
		for _, label := range labels {
			if strings.Count(text, label) != count {
				t.Errorf("want %d occurrences of %q:\n%s", count, label, text)
			}
		}
	}
	stale, current := `Stale address report "`+first+`"`, `Reported addressed by "`+second+`"`
	check(invoke(t, "thread", path, id), 2, stale, current)
	check(invoke(t, "changes", path), 2, stale, current)
	check(invoke(t, "summary", path), 1, stale, current)
	invoke(t, "delete", path, question, "--guard", th.Controls[1].Guard)
	unavailable := []string{`Unavailable address report "` + first + `"`, `Unavailable address report "` + second + `"`}
	check(invoke(t, "thread", path, id), 2, unavailable...)
	invoke(t, "resolve", path, id)
	check(invoke(t, "summary", path), 1, unavailable...)
}

func TestAddressCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DOCT_AUTHOR", "lee")
	const path = "draft.md"
	if err := os.WriteFile(path, []byte("alpha beta\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var r agentops.ReviewResult
	if err := json.Unmarshal([]byte(invoke(t, "comment", path, "--quote", "beta", "--body", "Why beta?", "--json")), &r); err != nil {
		t.Fatal(err)
	}
	id, comment := r.Thread.ID, r.Thread.Messages[0].ID
	invoke(t, "suggest", path, id, "--with", "gamma", "--author", "jo")
	if err := json.Unmarshal([]byte(invoke(t, "thread", path, id, "--json")), &r); err != nil {
		t.Fatal(err)
	}
	proposal, guard, revision := r.Thread.Suggestions[0].ID, r.Thread.Controls[0].Guard, r.Revision
	base := []string{"address", path, id, "--message", comment, "--revision", revision, "--guard", guard}
	with := func(extra ...string) []string { return append(append([]string{}, base...), extra...) }
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"address", path, id, "--message", comment, "--revision", revision, "--body", "x"},
		{"address", path, id, "--message", comment, "--guard", guard, "--body", "x"},
		{"address", path, id, "--revision", revision, "--guard", guard, "--body", "x"},
		{"address", path, "--message", comment, "--revision", revision, "--guard", guard, "--body", "x"},
		with(), with("--body", " "), with("--body", "x", "--body-stdin"),
		with("--body", "x", "--start", "0"), with("--body", "x", "--end", "3"),
		with("--body", "x", "--start", "0", "--end", "3", "--suggestion", proposal),
		with("--body", "x", "--start", "-1", "--end", "3"), with("--body", "x", "--to", "sam"),
		with("--body", "x", "--quote", "beta"), with("--body", "x", "--suggestion", "elsewhere"),
		with("--body", "x", "--start", "4", "--end", "3"), with("--body", "x", "--start", "0", "--end", "99"),
		{"address", path, id, "--message", proposal, "--revision", revision, "--guard", guard, "--body", "x"},
		{"address", path, id, "--message", comment, "--revision", "sha256:" + strings.Repeat("0", 64), "--guard", guard, "--body", "x"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: expected failure without output, got %v and %q", args, err, out.String())
		}
	}
	if after, _ := os.ReadFile(path + ".doct.json"); !bytes.Equal(after, before) {
		t.Fatal("a rejected address changed the review")
	}

	if err := json.Unmarshal([]byte(invoke(t, append(with("--body", "Proposed gamma.", "--suggestion", proposal, "--author", "jo"), "--json")...)), &r); err != nil {
		t.Fatal(err)
	}
	m := r.Thread.Messages[len(r.Thread.Messages)-1]
	if m.Author != "jo" || m.Address == nil || m.Address.SuggestionID != proposal || r.Thread.AddressState[m.ID] != "current" {
		t.Fatalf("address: %+v", r.Thread)
	}

	// The reused guard is stale: the thread changed. Inspect again.
	var out bytes.Buffer
	if err := run(with("--body", "again"), &out); err == nil || out.Len() != 0 {
		t.Fatalf("stale guard accepted: %v %q", err, out.String())
	}
	if err := json.Unmarshal([]byte(invoke(t, "thread", path, id, "--json")), &r); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.CreateTemp(t.TempDir(), "body")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.WriteString("Edited alpha by hand.\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	saved := os.Stdin
	os.Stdin = stdin
	text := invoke(t, "address", path, id, "--message", comment, "--revision", r.Revision, "--guard", r.Thread.Controls[0].Guard,
		"--body-stdin", "--start", "0", "--end", "5")
	os.Stdin = saved
	if !strings.Contains(text, "reported addressed: message "+`"`+comment+`"`+", current") || !strings.Contains(text, "bytes [0, 5)") ||
		!strings.Contains(text, "Reported addressed by") {
		t.Fatalf("human address output:\n%s", text)
	}

	var summary agentops.SummaryResult
	if err := json.Unmarshal([]byte(invoke(t, "summary", path, "--json")), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Work) != 1 || summary.Work[0].Kinds[0] != session.WorkAwaitingVerification || len(summary.Summary) != 1 {
		t.Fatalf("summary work: %+v", summary)
	}
	if text := invoke(t, "summary", path); !strings.Contains(text, "Remaining work:") || !strings.Contains(text, "awaiting_verification") ||
		!strings.Contains(text, "pending_decision: suggestion") {
		t.Fatalf("human summary:\n%s", text)
	}
	if got, _ := os.ReadFile(path); string(got) != "alpha beta\n" {
		t.Fatalf("address edited the source: %q", got)
	}

	// A listener can return a genuine feedback digest but drop a range
	// endpoint. Reject the projection before either summary renders it.
	view, err := session.LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	view.Instance = "live"
	messages := view.Threads[0].Messages
	messages[len(messages)-1].Address.End = nil
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(view)
	}))
	defer server.Close()
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, args := range [][]string{{"summary", server.URL}, {"summary", server.URL, "--json"}} {
		var result bytes.Buffer
		if err := run(args, &result); err == nil || result.Len() != 0 {
			t.Errorf("malformed evidence reached summary: %v, %q", err, result.String())
		}
	}
}
