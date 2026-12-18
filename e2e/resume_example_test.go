//go:build linux || darwin

package e2e

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupResume(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is required for the example")
	}
	dir := t.TempDir()
	if err := os.Symlink(binary, filepath.Join(dir, "doct")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
}

// Interrupt only the write, either just before posting or after the real
// command succeeded. Resume from the example's own on-disk intent.
func runResume(t *testing.T, interrupt, stdin string, args ...string) []map[string]any {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", append([]string{"../examples/resume.py"}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	if interrupt != "" {
		const interpose = `#!/bin/sh
if [ "$1" != address ]; then exec "$TEST_DOCT" "$@"; fi
if [ "$TEST_STAGE" = after ]; then "$TEST_DOCT" "$@" >/dev/null || exit 1; fi
echo interrupted >&2
exit 1
`
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "doct"), []byte(interpose), 0700); err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(cmd.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TEST_DOCT="+binary, "TEST_STAGE="+interrupt)
	}
	out, err := cmd.CombinedOutput()
	if interrupt != "" {
		if err == nil || !strings.Contains(string(out), "interrupted") {
			t.Fatalf("expected interruption %s posting: %v %s", interrupt, err, out)
		}
		return nil
	}
	if err != nil {
		t.Fatalf("resume.py %q: %v %s", args, err, out)
	}
	var records []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		records = append(records, decode[map[string]any](t, scanner.Text()))
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return records
}

// The resume example picks up another agent's work from summary work, fresh
// thread inspections and its own saved IDs, and confirms a lost address.
func TestResumeExampleFromWork(t *testing.T) {
	dir := setupResume(t)
	t.Setenv("DOCT_AUTHOR", "lee")
	path := filepath.Join(dir, "design.md")
	if err := os.WriteFile(path, []byte("Use beta.\nKeep gamma.\nDrop delta.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) map[string]any {
		t.Helper()
		out, err := exec.Command(binary, append(args, "--json")...).Output()
		if err != nil {
			t.Fatalf("doct %q: %v", args, err)
		}
		return decode[map[string]any](t, string(out))
	}
	thread := func(r map[string]any) map[string]any { return r["thread"].(map[string]any) }
	first := thread(cli("comment", path, "--quote", "beta", "--body", "Why beta?"))
	second := thread(cli("comment", path, "--quote", "gamma", "--body", "Why keep gamma?"))
	third := thread(cli("comment", path, "--quote", "delta", "--body", "Is delta used?"))
	firstID := first["id"].(string)
	question := first["messages"].([]any)[0].(map[string]any)["id"].(string)
	proposal := cli("suggest", path, firstID, "--with", "BETA", "--author", "jo")["suggestion"].(map[string]any)["id"].(string)

	state := filepath.Join(dir, "jo.json")
	script := func(stdin string, args ...string) []map[string]any {
		t.Helper()
		return runResume(t, "", stdin, args...)
	}
	interrupt := func(file, stage string) {
		t.Helper()
		script("", "plan", path, "--as", "jo", "--state", file)
		runResume(t, stage, "Proposed BETA instead.\n", "address", path, "--as", "jo", "--state", file,
			"--thread", firstID, "--message", question, "--suggestion", proposal)
	}
	interrupt(state, "after")
	posted := thread(cli("thread", path, firstID))["messages"].([]any)[1].(map[string]any)["id"].(string)

	// Another agent using the same handle stopped before writing the same
	// report. Its inspection already included the first agent's message.
	otherState := filepath.Join(dir, "other.json")
	interrupt(otherState, "before")
	if got := script("", "plan", path, "--as", "jo", "--state", otherState); got[0]["attempt"] != "absent" {
		t.Errorf("claimed a report that predates the attempt: %v", got[0])
	}

	// The reviewer accepts the edit, and another save detaches a discussion.
	cli("accept", path, proposal)
	source, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(source), "Drop delta.\n", "", 1)), 0600); err != nil {
		t.Fatal(err)
	}

	records := script("", "plan", path, "--as", "jo", "--state", state)
	if len(records) != 4 || records[0]["attempt"] != "posted" || records[0]["id"] != posted {
		t.Fatalf("lost address not confirmed by ID and target: %v", records)
	}
	byThread := map[string]map[string]any{}
	for _, r := range records[1:] {
		byThread[r["thread"].(string)] = r
	}
	count := func(id, kind string) int { return len(byThread[id][kind].([]any)) }
	addressed := byThread[firstID]
	if count(firstID, "awaiting_verification") != 1 || count(firstID, "pending_decision") != 0 ||
		addressed["decided"].([]any)[0].(map[string]any)["result"] != "applied" ||
		addressed["delivered"].([]any)[0].(map[string]any)["addresses"] != question {
		t.Fatalf("addressed thread: %v", addressed)
	}
	if count(second["id"].(string), "needs_response") != 1 || count(third["id"].(string), "placement_check") != 1 {
		t.Fatalf("unanswered or detached discussion missing: %v", records)
	}
	for _, id := range []string{firstID, second["id"].(string), third["id"].(string)} {
		if thread(cli("thread", path, id))["status"] != "open" {
			t.Fatalf("resume resolved %s", id)
		}
	}
	// A second plan has nothing left to reconcile and never posts again.
	if again := script("", "plan", path, "--as", "jo", "--state", state); len(again) != 3 {
		t.Fatalf("second plan: %v", again)
	}

	// Do not silently refresh the guard or revision for an old plan.
	refuse := func(target map[string]any, reason string) {
		t.Helper()
		id := target["id"].(string)
		message := target["messages"].([]any)[0].(map[string]any)["id"].(string)
		cmd := exec.Command("python3", "../examples/resume.py", "address", path, "--as", "jo", "--state", state,
			"--thread", id, "--message", message, "--start", "0", "--end", "3")
		cmd.Stdin = strings.NewReader("Checked the wording.")
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), reason) {
			t.Errorf("expected refusal for %s: %v %s", reason, err, out)
		}
		if messages := thread(cli("thread", path, id))["messages"].([]any); len(messages) != 1 {
			t.Errorf("posted evidence despite %s: %v", reason, messages)
		}
	}
	refuse(third, "placement")
	secondID := second["id"].(string)
	control := thread(cli("thread", path, secondID))["controls"].([]any)[1].(map[string]any)
	cli("edit", path, control["id"].(string), "--guard", control["guard"].(string), "--body", "Should gamma change?")
	refuse(second, "changed")
	script("", "plan", path, "--as", "jo", "--state", state)
	if err := os.WriteFile(path, []byte("New text.\nUse BETA.\nKeep gamma.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	refuse(second, "changed")

	// An identical report may legitimately predate a new attempt. A fresh
	// state has no delivered IDs, so only the pre-write inspection can tell
	// the two receipts apart.
	report := func(file string) string {
		t.Helper()
		script("", "plan", path, "--as", "jo", "--state", file)
		return script("Rechecked gamma.", "address", path, "--as", "jo", "--state", file,
			"--thread", secondID, "--message", control["id"].(string))[0]["address"].(string)
	}
	oldID, newID := report(state), report(otherState)
	messages := thread(cli("thread", path, secondID))["messages"].([]any)
	if len(messages) != 3 || messages[1].(map[string]any)["id"] != oldID || messages[2].(map[string]any)["id"] != newID {
		t.Fatalf("matched the wrong report: %s, %s, %v", oldID, newID, messages)
	}
}

func TestResumeExampleChangedFeedback(t *testing.T) {
	for _, change := range []string{"corrected", "restored", "ambiguous"} {
		t.Run(change, func(t *testing.T) {
			dir := setupResume(t)
			d := newDraft(t, "Ship now.\n")
			th := d.json(t, "comment", path, "--quote", "Ship", "--body", "Why now?", "--json").Thread
			id := th.Messages[0].ID
			file := filepath.Join(d.dir, path)
			state := filepath.Join(dir, "pending.json")
			plan := func() []map[string]any {
				return runResume(t, "", "", "plan", file, "--as", "jo", "--state", state)
			}
			plan()
			runResume(t, "before", "Checked.", "address", file, "--as", "jo", "--state", state,
				"--thread", th.ID, "--message", id)
			if change != "ambiguous" {
				d.ok(t, "edit", path, id, "--guard", th.control(t, id).Guard, "--body", "Why today?")
			}
			post := func() {
				current := d.json(t, "thread", path, th.ID, "--json")
				d.ok(t, "address", path, th.ID, "--author", "jo", "--body", "Checked.", "--message", id,
					"--guard", current.Thread.control(t, th.ID).Guard, "--revision", current.Revision)
			}
			post()
			switch change {
			case "restored":
				d.undo(t, path, d.detail(t, path, th.ID).control(t, id))
			case "ambiguous":
				post()
			}
			before := d.contents(t, path+".doct.json")
			for range 2 {
				got := plan()
				if len(got) != 2 || got[0]["attempt"] != "conflicting" && got[0]["attempt"] != "inconclusive" ||
					len(got[1]["delivered"].([]any)) != 0 {
					t.Fatalf("did not retain uncertain attempt: %v", got)
				}
			}
			if d.contents(t, path+".doct.json") != before {
				t.Fatal("replayed an uncertain write")
			}
		})
	}
}

func TestResumeExampleAttribution(t *testing.T) {
	requireTestTrust(t)
	dir := setupResume(t)
	s := newAccess(t)
	initial := s.json(t, "comment", path, "--quote", "Ship", "--body", "When?", "--json")
	s.enableAgents(t, initial.DocumentID)
	s.start(t, "127.0.0.1")
	t.Setenv("DOCT_TOKEN", s.checker)
	th := initial.Thread
	plan := func(target, state string) []map[string]any {
		return runResume(t, "", "", "plan", target, "--as", "checker", "--state", filepath.Join(dir, state))
	}
	post := func(target, state, stage string) {
		plan(target, state)
		runResume(t, stage, "Checked.", "address", target, "--as", "checker", "--state", filepath.Join(dir, state),
			"--thread", th.ID, "--message", th.Messages[0].ID)
	}
	// Two intents with the same handle. Only the authenticated agent
	// published, but the CLI inspection cannot prove its original identity.
	local := filepath.Join(s.dir, path)
	post(local, "local", "before")
	post(s.base, "protected", "after")
	for _, got := range [][]map[string]any{plan(local, "local"), plan(s.base, "protected")} {
		if got[0]["attempt"] != "inconclusive" && got[0]["attempt"] != "conflicting" {
			t.Errorf("claimed ambiguous attribution: %v", got)
		}
	}
	post(s.base, "confirmed", "")
	messages := s.detail(t, path, th.ID).Messages
	got := plan(s.base, "confirmed")
	if len(messages) != 3 || !messages[1].Agent || !messages[2].Agent || len(got) != 1 ||
		got[0]["delivered"].([]any)[0].(map[string]any)["id"] != messages[2].ID {
		t.Fatalf("lost a confirmed protected receipt: %v", got)
	}
}
