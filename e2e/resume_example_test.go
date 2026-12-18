//go:build linux || darwin

package e2e

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// The resume example picks up another agent's work from summary work, fresh
// thread inspections and its own saved IDs, and confirms a lost address.
func TestResumeExampleFromWork(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is required for the example")
	}
	dir := t.TempDir()
	if err := os.Symlink(binary, filepath.Join(dir, "doct")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("DOCT_AUTHOR", "lee")
	path := filepath.Join(dir, "design.md")
	if err := os.WriteFile(path, []byte("Use beta.\nKeep gamma.\nDrop delta.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) map[string]any {
		t.Helper()
		out, err := exec.Command(binary, append(args, "--json")...).Output()
		var r map[string]any
		if err != nil || json.Unmarshal(out, &r) != nil {
			t.Fatalf("doct %q: %v", args, err)
		}
		return r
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
		cmd := exec.Command("python3", append([]string{"../examples/resume.py"}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("resume.py %q: %v %s", args, err, out)
		}
		var records []map[string]any
		for scanner := bufio.NewScanner(strings.NewReader(string(out))); scanner.Scan(); {
			var r map[string]any
			if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
				t.Fatalf("resume.py output %q", scanner.Text())
			}
			records = append(records, r)
		}
		return records
	}
	script("", "plan", path, "--as", "jo", "--state", state)
	posted := script("Proposed BETA instead.\n", "address", path, "--as", "jo", "--state", state,
		"--thread", firstID, "--message", question, "--suggestion", proposal)[0]["address"].(string)

	// Lose the confirmation: the saved state only knows the attempt.
	var saved map[string]any
	data, _ := os.ReadFile(state)
	if err := json.Unmarshal(data, &saved); err != nil || len(saved["delivered"].([]any)) != 1 {
		t.Fatalf("state after address: %s", data)
	}
	revision := cli("thread", path, firstID)["revision"].(string)
	saved["delivered"] = []any{}
	saved["pending"] = []any{map[string]any{"thread": firstID, "message": question, "revision": revision,
		"before": []string{question}, "suggestion_id": proposal, "start": nil, "end": nil, "body_sha256": sha256Hex("Proposed BETA instead.\n")}}
	data, _ = json.Marshal(saved)
	if err := os.WriteFile(state, data, 0600); err != nil {
		t.Fatal(err)
	}

	// Another agent using the same handle stopped before writing the same
	// report. Its inspection already included the first agent's message.
	otherState := filepath.Join(dir, "other.json")
	saved["pending"].([]any)[0].(map[string]any)["before"] = []string{question, posted}
	data, _ = json.Marshal(saved)
	if err := os.WriteFile(otherState, data, 0600); err != nil {
		t.Fatal(err)
	}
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
