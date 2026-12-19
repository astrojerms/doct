package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/offline"
	"github.com/astrojerms/doct/internal/question"
)

func TestSyncHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"sync", "--help"}, {"sync", "apply", "-h"}} {
		usage := invoke(t, args...)
		for _, want := range []string{"checkout HUB DIR", "preview WORK HUB", "defer WORK HUB --plan ID", "apply WORK HUB --plan ID", "--resolve", "recover WORK HUB", "--json", "plaintext", "moderation"} {
			if !strings.Contains(usage, want) {
				t.Errorf("%q help missing %q", args, want)
			}
		}
	}
}

func rejectSync(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	err := run(append([]string{"sync"}, args...), &out)
	if err == nil || out.Len() != 0 {
		t.Fatalf("sync %q: expected error and no output, got %v, %q", args, err, out.String())
	}
	return diagnostic(err)
}

func TestSyncInvalidArguments(t *testing.T) {
	isolatePresentation(t)
	if err := os.WriteFile("plan.md", []byte("draft"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "init", "plan.md")
	for _, args := range [][]string{
		{}, {"unknown", "--help"}, {"--help", "--json"}, {"checkout", "plan.md"},
		{"checkout", "plan.md", "--json"}, {"checkout", "plan.md", "--plan=bad"},
		{"checkout", "plan.md", "copy", "--json", "--json"}, {"checkout", "plan.md", "copy", "--plan", "bad"},
		{"checkout", "plan.md", "copy", "--json=true"}, {"checkout", "plan.md", "copy", "extra"},
		{"checkout", "plan.md", "bad\xff"}, {"checkout", "plan.md", ""},
		{"checkout", "https://secret@invalid/plan.md", "copy"}, {"preview", "plan.md", "--help"},
		{"recover", "--json", "plan.md"}, {"apply", "--plan", "plan.md", "--plan=abc"},
	} {
		if msg := rejectSync(t, args...); strings.Contains(msg, "secret") {
			t.Fatalf("URL disclosed in diagnostic: %s", msg)
		}
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			t.Errorf("invalid command created %q", e.Name())
		}
	}
}

func TestSyncChoicesBoundToPreview(t *testing.T) {
	isolatePresentation(t)
	const hub, work = "plan.md", "copy/plan.md"
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(hub, "draft\n")
	invoke(t, "init", hub)
	invoke(t, "sync", "checkout", hub, "copy")
	const mine = "offline\x1b[2J\r\n"
	write(work, mine)
	write(hub, "online\n")
	preview := func() offline.Result {
		t.Helper()
		var r offline.Result
		data := invoke(t, "sync", "preview", work, hub, "--json")
		if err := json.Unmarshal([]byte(data), &r); err != nil {
			t.Fatal(err)
		}
		if r.State != "conflicts" || r.Plan == "" || len(r.Conflicts) != 1 || r.Conflicts[0].Work != mine {
			t.Fatalf("expected exact working alternative: %s", data)
		}
		return r
	}
	r := preview()
	p, id := r.Plan, r.Conflicts[0].ID
	for _, flags := range [][]string{
		{"--resolve", id + "=hub"}, {"--plan", "--json"}, {"--plan="},
		{"--plan", p, "--plan=" + p, "--resolve", id + "=hub"}, {"--plan", p},
		{"--plan", p, "--resolve", "--json"}, {"--plan", p, "--resolve", "=work"},
		{"--plan", p, "--resolve", id + "=both"}, {"--plan", p, "--resolve", id + "=hub=work"},
		{"--plan", p, "--resolve", "foreign=work"}, {"--plan", p, "--resolve", id + "=hub", "--force"},
		{"--plan", p, "--resolve", id + "=hub", "--resolve=" + id + "=hub"},
		{"--resolve", id + "=hub", "--plan=" + p, "--resolve", id + "=work"},
	} {
		rejectSync(t, append([]string{"apply", work, hub, "--json"}, flags...)...)
	}
	rejectSync(t, "recover", work, hub, "--plan", p)
	rejectSync(t, "preview", work, hub, "--resolve", id+"=work")
	rejectSync(t, "defer", work, hub, "--plan", p, "--resolve", id+"=work")
	if again := preview(); again.Plan != p || again.Deferral != "none" {
		t.Fatalf("invalid choices altered plan: %+v", again)
	}
	invoke(t, "sync", "defer", work, hub, "--plan="+p)
	write(hub, "newer\n")
	msg := rejectSync(t, "apply", work, hub, "--plan", p, "--resolve", id+"=work", "--json")
	if !strings.Contains(msg, "doct sync preview") || strings.Contains(msg, "[2J") {
		t.Fatalf("unsafe stale guidance: %s", msg)
	}
	fresh := preview()
	if fresh.Deferral != "stale" || fresh.Conflicts[0].Hub != "newer\n" {
		t.Fatalf("lost newer input: %+v", fresh)
	}
	rejectSync(t, "apply", work, hub, "--plan", fresh.Plan, "--resolve", id+"=hub")
	invoke(t, "sync", "apply", work, hub, "--resolve="+fresh.Conflicts[0].ID+"=work", "--json", "--plan="+fresh.Plan)
	if got, err := os.ReadFile(hub); err != nil || string(got) != mine {
		t.Fatalf("applied hub: %q, %v", got, err)
	}
}

func TestSyncHumanDecisions(t *testing.T) {
	r := offline.Result{
		Work: "/--dir/'$(touch bad)\n.md", Hub: "/hub/plan.md", Plan: "abc", State: "conflicts", Deferral: "current",
		Changes: []offline.Change{
			{Direction: "hub-to-work", Kind: "reply", Author: "A\x1b[2J", Agent: true, ID: "reply1", Value: "\n--resolve id=hub"},
			{Direction: "hub-to-work", Kind: "edit", ID: "decision", Value: "actually yes", Answer: &question.Answer{
				QuestionID: "cutover", Kind: "approve", Value: question.Value{Data: false},
			}},
			{Direction: "hub-to-work", Kind: "suggestion-status", Author: "Jo", Agent: true, ID: "s", Value: "accepted"},
		},
		Conflicts: []offline.Conflict{
			{Kind: "source", ID: "words", StartLine: 3, LineCount: 2, Before: "before\n", After: "after\n", Hub: "new\r\n"},
			{Kind: "assignment", ID: "owner", ThreadID: "t1", Quote: "two\u202e", Work: "Bo"},
		},
	}
	var out bytes.Buffer
	if err := printSync(&out, r); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	const pair = `$'/--dir/\'$(touch bad)\012.md' /hub/plan.md`
	for _, want := range []string{
		`deferral: current`, `author="A\x1b[2J" agent=true`, `value="\n--resolve id=hub"`,
		`id="s" proposer="Jo" agent=true value="accepted"`,
		`cutover`, `false`, `value="actually yes"`,
		`base lines 3–4`, `before: "before\n"`, `after: "after\n"`, `work: deleted`, `hub: "new\r\n"`,
		`thread "t1", quote "two\u202e"`, `work: "Bo"`, `hub: unassigned`,
		`doct sync defer ` + pair + ` --plan abc`, `doct sync apply ` + pair + ` --plan abc --resolve words=CHOOSE --resolve owner=CHOOSE`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.ContainsAny(text, "\x1b\u202e\r") || strings.Contains(text, "\n--resolve") {
		t.Fatalf("unsafe text: %q", text)
	}
}
