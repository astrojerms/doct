package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

func TestRoundHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"round", "--help"}, {"round", "-h"}} {
		usage := invoke(t, args...)
		for _, want := range []string{
			"round PATH --as HANDLE [--asset RELATIVE ...] [--json | --html -o NEW.html]",
			"--mark-reviewed GUARD", "case-sensitive", "missing", "available", "unavailable",
			"never substitutes", "not a credential", "inspect again",
		} {
			if !strings.Contains(usage, want) {
				t.Errorf("%q help missing %q", args, want)
			}
		}
	}
}

func roundJSON(t *testing.T, path, handle string) revision.Round {
	t.Helper()
	var r revision.Round
	if err := json.Unmarshal([]byte(invoke(t, "round", path, "--as", handle, "--json")), &r); err != nil {
		t.Fatal(err)
	}
	if r.Handle != handle || r.Guard == "" || r.Work == nil {
		t.Fatalf("incomplete round: %+v", r)
	}
	return r
}

func TestRoundOutlineLimit(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("# Original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", path)
	invoke(t, "round", path, "--as", "Jo", "--mark-reviewed", roundJSON(t, path, "Jo").Guard)
	if err := os.WriteFile(path, []byte(strings.Repeat("\n", 4096)+"# Current\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := roundJSON(t, path, "Jo")
	if r.Comparison == nil || !r.Comparison.Touched.AfterLimited || r.Comparison.Touched.BeforeLimited {
		t.Fatal("round did not identify the limited side")
	}
	for _, tc := range []struct {
		args []string
		side string
	}{
		{[]string{"round", path, "--as", "Jo"}, "after"},
		{[]string{"compare", path, r.Baseline.Entry, "current"}, "after"},
		{[]string{"restore", path, r.Baseline.Entry}, "before"},
	} {
		text := invoke(t, tc.args...)
		label := "Touched sections " + tc.side + ":"
		if !strings.Contains(text, label+" not listed (outline limit)") || strings.Contains(text, label+" none") ||
			!strings.Contains(text, "# Original") || !strings.Contains(text, "# Current") {
			t.Errorf("%s did not distinguish an omitted outline from missing source", tc.args[0])
		}
	}
	invoke(t, "round", path, "--as", "Jo", "--html", "-o", "round.html")
	report, err := os.ReadFile("round.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(report, []byte("Sections touched after · not listed (outline limit)")) ||
		!bytes.Contains(report, []byte("<bdi>Original</bdi>")) {
		t.Error("HTML needs both the available outline and the affected side's warning")
	}
}

func TestRoundArguments(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("# Plan\n\ndesign\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", path)
	guard := roundJSON(t, path, "Jo").Guard
	history := invoke(t, "history", path, "--json")
	for _, args := range [][]string{
		{"round"}, {"round", "-"}, {"round", "--as", "Jo"}, {"round", path},
		{"round", "https://example.org/plan.md", "--as", "Jo"},
		{"round", path, "--as"}, {"round", path, "--as="}, {"round", path, "--as", "--json"},
		{"round", path, "--as", "@Jo"}, {"round", path, "--as", "Jo Doe"}, {"round", path, "--as", "Jo\x1b"},
		{"round", path, "--as", "Jo", "--as", "Lee"}, {"round", path, "--as=bad\xff"},
		{"round", path, "--as", "Jo", "--json", "--json"}, {"round", path, "--as", "Jo", "--json=true"},
		{"round", path, "--as", "Jo", "--html"}, {"round", path, "--as", "Jo", "-o", "new.html"},
		{"round", path, "--as", "Jo", "--html", "-o", "new.html", "--json"},
		{"round", path, "--as", "Jo", "--html", "-o", "new.html", "-o", "other.html"},
		{"round", path, "--as", "Jo", "--html", "-o", "https://example.org/a.html"},
		{"round", path, "--as", "Jo", "--mark-reviewed"}, {"round", path, "--as", "Jo", "--mark-reviewed="},
		{"round", path, "--as", "Jo", "--mark-reviewed", " "},
		{"round", path, "--as", "Jo", "--mark-reviewed", guard, "--mark-reviewed", guard},
		{"round", path, "--as", "Jo", "--mark-reviewed", guard, "--html", "-o", "new.html"},
		{"round", path, "--as", "Jo", "--asset="}, {"round", path, "--as", "Jo", "--asset", "--json"},
		{"round", path, "--as", "Jo", "current"}, {"round", path, "--as", "Jo", "--force"},
		{"round", path, "--mark-reviewed", guard},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: want failure and no output, got %v, %q", args, err, out.String())
		}
	}
	if after := invoke(t, "history", path, "--json"); after != history {
		t.Errorf("invalid arguments changed history: %s", after)
	}
	if r := roundJSON(t, path, "Jo"); r.Baseline.State != "missing" {
		t.Errorf("invalid arguments marked a pass: %+v", r.Baseline)
	}
	for _, dest := range []string{"new.html", "other.html"} {
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected report at %s: %v", dest, err)
		}
	}
}

func TestRoundMarkAndInspect(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("# Plan\n\nAlpha line.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "comment", path, "--quote", "Alpha line.", "--body", "Why alpha?")

	first := roundJSON(t, path, "Jo")
	if first.Baseline.State != "missing" || first.Baseline.Entry != "" || first.Comparison != nil || len(first.New)+len(first.Changed) != 0 || len(first.Work) != 1 {
		t.Fatalf("first pass: %+v", first)
	}
	text := invoke(t, "round", path, "--as", "Jo")
	for _, want := range []string{"Baseline: missing. Nothing to compare against yet", "Outstanding work by thread", "Nothing was marked", "--mark-reviewed " + first.Guard} {
		if !strings.Contains(text, want) {
			t.Errorf("human first pass missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Source changes") {
		t.Errorf("first pass reported source changes:\n%s", text)
	}

	var marked revision.Marked
	if err := json.Unmarshal([]byte(invoke(t, "round", path, "--as", "Jo", "--mark-reviewed", first.Guard, "--json")), &marked); err != nil {
		t.Fatal(err)
	}
	if !marked.Checkpointed || marked.Handle != "Jo" || marked.Entry.ID == "" || marked.Entry.Revision != first.Revision {
		t.Fatalf("first mark: %+v", marked)
	}
	// The same guard authorizes nothing once the pass it covered has moved.
	var out bytes.Buffer
	if err := run([]string{"round", path, "--as", "Jo", "--mark-reviewed", first.Guard}, &out); !errors.Is(err, revision.ErrStaleGuard) || !strings.Contains(err.Error(), "inspect again with: doct round plan.md --as Jo") || out.Len() != 0 {
		t.Fatalf("repeated guard: %v, %q", err, out.String())
	}

	if other := roundJSON(t, path, "jo"); other.Baseline.State != "missing" {
		t.Fatalf("handles must be case-sensitive: %+v", other.Baseline)
	}
	again := roundJSON(t, path, "Jo")
	if again.Baseline.State != "available" || again.Baseline.Entry != marked.Entry.ID || again.Baseline.Revision != first.Revision || again.Comparison == nil || len(again.Comparison.Inline) != 0 {
		t.Fatalf("returning round: %+v", again)
	}
	// With a review, doct show can inspect either side as well.
	text = invoke(t, "round", path, "--as", "Jo")
	if !strings.Contains(text, "Full current document: doct read plan.md") || !strings.Contains(text, "Both sides in full: doct round plan.md --as Jo --html -o NEW.html") || !strings.Contains(text, "doct show PATH VERSION") {
		t.Errorf("human round views:\n%s", text)
	}

	// The reviewer's own reply invalidates a guard read before it.
	threads := invoke(t, "threads", path, "--json")
	var listed struct{ Threads []struct{ ID string } }
	if err := json.Unmarshal([]byte(threads), &listed); err != nil || len(listed.Threads) != 1 {
		t.Fatalf("threads: %s, %v", threads, err)
	}
	invoke(t, "reply", path, listed.Threads[0].ID, "--body", "Answered.", "--author", "Jo")
	history := invoke(t, "history", path, "--json")
	if err := run([]string{"round", path, "--as", "Jo", "--mark-reviewed", again.Guard}, &out); !errors.Is(err, revision.ErrStaleGuard) {
		t.Fatalf("stale mark after own reply: %v", err)
	}
	if after := invoke(t, "history", path, "--json"); after != history {
		t.Errorf("refused mark changed history: %s", after)
	}
	fresh := roundJSON(t, path, "Jo")
	if fresh.Baseline.Entry != marked.Entry.ID || len(fresh.New) != 1 || fresh.New[0].Kind != "message" {
		t.Fatalf("own reply must stay new since the pass: %+v", fresh)
	}
	text = invoke(t, "round", path, "--as", "Jo", "--mark-reviewed", fresh.Guard)
	if !strings.Contains(text, "reused the matching history entry") {
		t.Errorf("unchanged file must reuse its entry: %s", text)
	}
	if after := invoke(t, "history", path, "--json"); after != history {
		t.Errorf("reusing a checkpoint added history: %s", after)
	}
}

func TestRoundResolvedDecisions(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("Alpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	id := discussionResult(t, "comment", path, "--quote", "Alpha", "--body", "Private question").Thread.ID
	invoke(t, "suggest", path, id, "--with", "Beta")
	invoke(t, "round", path, "--as", "Jo", "--mark-reviewed", roundJSON(t, path, "Jo").Guard)

	invoke(t, "suggest", path, id, "--with", "Private alternative")
	suggestions := discussionResult(t, "thread", path, id).Thread.Suggestions
	accepted, rejected := suggestions[0].ID, suggestions[1].ID
	invoke(t, "accept", path, accepted)
	applied := discussionResult(t, "thread", path, id).Revision
	invoke(t, "reject", path, rejected)
	invoke(t, "resolve", path, id)
	// Neither selected side is the revision produced by acceptance.
	if err := os.WriteFile(path, []byte("Gamma\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var result struct {
		New, Changed []map[string]string
		Work         []json.RawMessage
	}
	if err := json.Unmarshal([]byte(invoke(t, "round", path, "--as", "Jo", "--json")), &result); err != nil {
		t.Fatal(err)
	}
	if result.Work == nil || len(result.Work) != 0 {
		t.Errorf("resolved discussion in work: %s", result.Work)
	}
	if len(result.Changed) != 2 || result.Changed[1]["id"] != accepted || result.Changed[1]["status"] != "accepted" ||
		result.Changed[1]["result"] != "applied" || result.Changed[1]["applied_revision"] != applied {
		t.Errorf("changed: %v", result.Changed)
	}
	if len(result.New) != 1 || result.New[0]["id"] != rejected || result.New[0]["status"] != "rejected" ||
		result.New[0]["result"] != "rejected" || result.New[0]["applied_revision"] != "" {
		t.Errorf("new: %v", result.New)
	}
	text := invoke(t, "round", path, "--as", "Jo")
	for _, want := range []string{accepted + " in thread " + id + ": accepted, produced revision " + applied,
		rejected + " in thread " + id + ": rejected", "Outstanding work: none"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}

	thread := discussionResult(t, "thread", path, id).Thread
	invoke(t, "delete-thread", path, id, "--guard", thread.Controls[0].Guard)
	hidden := roundJSON(t, path, "Jo")
	if len(hidden.New)+len(hidden.Changed)+len(hidden.Work) != 0 {
		t.Fatalf("hidden decisions: %+v", hidden)
	}
}

func TestRoundLegacyAcceptance(t *testing.T) {
	isolatePresentation(t)
	const path = "draft.md"
	if err := os.WriteFile(path, []byte("Alpha"), 0600); err != nil {
		t.Fatal(err)
	}
	id := discussionResult(t, "comment", path, "--quote", "Alpha", "--body", "Question").Thread.ID
	invoke(t, "round", path, "--as", "Jo", "--mark-reviewed", roundJSON(t, path, "Jo").Guard)
	invoke(t, "suggest", path, id, "--with", "Beta")

	// A pre-v7 writer accepted the proposal. Matching source bytes aren't
	// proof of which revision that acceptance actually produced.
	data, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := review.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	f.Threads[0].Suggestions[0].Status = "accepted"
	data, err = json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Beta"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "resolve", path, id)
	r := roundJSON(t, path, "Jo")
	if len(r.New) != 1 || r.New[0].Status != "accepted" || r.New[0].Result != "unknown" || r.New[0].AppliedRevision != "" || len(r.Work) != 0 {
		t.Fatalf("legacy acceptance: %+v, work %+v", r.New, r.Work)
	}
	invoke(t, "round", path, "--as", "Jo", "--html", "-o", "legacy.html")
	report, err := os.ReadFile("legacy.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{invoke(t, "round", path, "--as", "Jo"), string(report)} {
		if !strings.Contains(out, "accepted, applied result unknown") || strings.Contains(out, "produced revision") {
			t.Error("missing or incorrect applied result for legacy acceptance")
		}
	}
}

func TestRoundReport(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	if err := os.WriteFile(path, []byte("# Plan\n\nAlpha line.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "comment", path, "--quote", "Alpha line.", "--body", "Secret question body")
	r := roundJSON(t, path, "Jo")
	if text := invoke(t, "round", path, "--as", "Jo", "--html", "-o", "round.html"); !strings.Contains(text, "sensitive copy") {
		t.Errorf("report confirmation: %q", text)
	}
	report, err := os.ReadFile("round.html")
	if err != nil {
		t.Fatal(err)
	}
	group := r.Work[0]
	for _, id := range []string{group.ThreadID, group.Items[0].MessageID} {
		if id == "" || !bytes.Contains(report, []byte(id)) {
			t.Errorf("report missing ID for open discussion: %q", id)
		}
	}
	for _, private := range []string{r.Guard, "Secret question body"} {
		if bytes.Contains(report, []byte(private)) {
			t.Errorf("report leaked %q", private)
		}
	}
	var out bytes.Buffer
	if err := run([]string{"round", path, "--as", "Jo", "--html", "-o", "round.html"}, &out); err == nil || out.Len() != 0 {
		t.Fatalf("report must not replace a file: %v", err)
	}
	if again, _ := os.ReadFile("round.html"); !bytes.Equal(again, report) {
		t.Error("refused report changed the existing file")
	}
}
