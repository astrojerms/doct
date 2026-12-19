package e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The thread fields that rounds add, read as a CLI or MCP consumer.
type roundSuggestion struct {
	ID, Status, Replacement string
	AppliedRevision         string `json:"applied_revision"`
	Agent                   bool
}

type roundMessage struct {
	ID, Author, Body string
	Agent            bool
	Request          *struct{ To, Revision string }
	Address          *struct {
		MessageID      string `json:"message_id"`
		FeedbackDigest string `json:"feedback_digest"`
		Revision       string
		SuggestionID   string `json:"suggestion_id"`
		Start, End     *int
	}
}

type roundThread struct {
	ID, Status    string
	OriginalQuote string `json:"original_quote"`
	Location      struct{ State string }
	Messages      []roundMessage
	Suggestions   []roundSuggestion
	Controls      []control
	AddressState  map[string]string   `json:"address_state"`
	AddressedBy   map[string][]string `json:"addressed_by"`
}

type roundThreadResult struct {
	Revision string
	Thread   roundThread
}

func (th roundThread) guard(t *testing.T) string {
	t.Helper()
	for _, c := range th.Controls {
		if c.ID == th.ID && c.Guard != "" {
			return c.Guard
		}
	}
	t.Fatalf("no whole-thread guard on %s", th.ID)
	return ""
}

func (th roundThread) suggestion(t *testing.T, id string) roundSuggestion {
	t.Helper()
	for _, s := range th.Suggestions {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("suggestion %s missing from %s", id, th.ID)
	return roundSuggestion{}
}

func (d draft) roundThread(t *testing.T, id string) roundThreadResult {
	t.Helper()
	return decode[roundThreadResult](t, d.ok(t, "thread", path, id, "--json"))
}

// The terminal reviewer: round_journey.py in a real Linux PTY, one JSON
// step at a time, pausing at checkpoints for the other clients to act.
type roundTerminal struct {
	in     *json.Encoder
	out    *bufio.Scanner
	stderr *bytes.Buffer
}

func startRoundTerminal(t *testing.T, d draft) *roundTerminal {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "round_journey.py", binary, d.dir, "go", path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		if err := cmd.Wait(); err != nil && t.Context().Err() == nil {
			t.Errorf("terminal driver: %v\n%s", err, stderr.String())
		}
	})
	return &roundTerminal{in: json.NewEncoder(stdin), out: bufio.NewScanner(stdout), stderr: &stderr}
}

func (r *roundTerminal) step(t *testing.T, request params, at map[string]func() params) {
	t.Helper()
	if err := r.in.Encode(request); err != nil {
		t.Fatal(err)
	}
	for r.out.Scan() {
		var line struct{ Stage, Done string }
		if err := json.Unmarshal(r.out.Bytes(), &line); err != nil {
			t.Fatalf("terminal driver: %q: %v", r.out.Text(), err)
		}
		if line.Done == request["step"] {
			return
		}
		act, ok := at[line.Stage]
		if !ok {
			t.Fatalf("terminal step %v: unexpected %q", request["step"], r.out.Text())
		}
		reply := act()
		if reply == nil {
			reply = params{}
		}
		if err := r.in.Encode(reply); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("terminal step %v failed: %v\n%s", request["step"], r.out.Err(), r.stderr.String())
}

func TestRoundTerminalLaunchImages(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Map review\n\n![Map](map.svg)\n")
	d.ok(t, "init", path)
	d.ok(t, "comment", path, "--quote", "Map review", "--author", "Jo", "--body", "Check the route.")
	const original = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="40" height="20"/></svg>`
	d.writeFixture(t, "map.svg", original)
	tty := startRoundTerminal(t, d)
	tty.step(t, params{"step": "image_pass"}, nil)
	before := d.cliRound(t, "Jo")
	history := d.revisions(t)
	if len(history.Entries) != 1 || len(history.Entries[0].Images) != 1 || history.Entries[0].Images[0].Path != "map.svg" {
		t.Fatalf("missing terminal mark evidence: %+v", history)
	}
	before.available(t, history.Entries[0])
	for _, change := range []string{"replace", "remove"} {
		d.writeFixture(t, "map.svg", strings.Replace(original, `width="40"`, `width="45"`, 1))
		tty.step(t, params{"step": "image_pass", "stale": true}, map[string]func() params{
			"launched": func() params {
				if change == "replace" {
					d.writeFixture(t, "map.svg", original)
				} else if err := os.Remove(filepath.Join(d.dir, "map.svg")); err != nil {
					t.Fatal(err)
				}
				return nil
			},
		})
		if after := d.cliRound(t, "Jo"); after.Guard != before.Guard || after.Baseline != before.Baseline {
			t.Fatalf("%s: refused mark changed history or pass: %+v", change, after.Baseline)
		}
	}
}

// Replaying inline edits in order onto the pass's side must give today's
// source exactly: no change is omitted, invented or attributed elsewhere.
func replayInline(t *testing.T, r cliRound, before, after string) {
	t.Helper()
	var b strings.Builder
	at := 0
	for _, e := range r.Comparison.Inline {
		if e.Before.Start < at || e.Before.End > len(before) || e.After.End > len(after) {
			t.Fatalf("inline edit out of order or range: %+v", e)
		}
		b.WriteString(before[at:e.Before.Start])
		b.WriteString(after[e.After.Start:e.After.End])
		at = e.Before.End
	}
	b.WriteString(before[at:])
	if b.String() != after {
		t.Fatalf("inline edits from %s do not reproduce the current source", r.Baseline.Entry)
	}
}

func headingsOf(sections []struct {
	ID, Heading string
	Start       int
}) []string {
	var names []string
	for _, s := range sections {
		names = append(names, s.Heading)
	}
	return names
}

// Strip the per-observation guard to compare what a reviewer was shown.
func shown(r cliRound) cliRound {
	r.Guard = ""
	return r
}

// The work an agent reads from summary, through the CLI or MCP.
func summaryWork(t *testing.T, text string) []workGroup {
	t.Helper()
	got := decode[struct{ Work []workGroup }](t, text)
	if got.Work == nil {
		t.Fatalf("summary without work: %s", text)
	}
	return got.Work
}

func hasItem(g workGroup, want workItem) bool {
	return slices.ContainsFunc(g.Items, func(item workItem) bool {
		return item.Kind == want.Kind && (want.MessageID == "" || item.MessageID == want.MessageID) &&
			(want.RequestID == "" || item.RequestID == want.RequestID) &&
			(want.AddressID == "" || item.AddressID == want.AddressID) &&
			(want.SuggestionID == "" || item.SuggestionID == want.SuggestionID) &&
			(want.Reason == "" || item.Reason == want.Reason) && item.Stale == want.Stale
	})
}

// Demonstrate review rounds across clients: Jo reviews with the CLI, Lee in
// a PTY, an agent through bound stdio MCP, and a writer saves externally.
func TestRoundJourney(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, roundA)
	d.ok(t, "init", path)
	comment := func(quote, author, body string) thread {
		return d.json(t, "comment", path, "--quote", quote, "--author", author, "--body", body, "--json").Thread
	}
	storage := comment(roundStorage, "Jo", "Who coordinates writes?")
	recovery := comment(roundRecovery, "Lee", "How long does replay take?")
	alerts := comment(roundAlerts, "Jo", "Which rotation?")
	tty := startRoundTerminal(t, d)

	// Jo's first pass offers everything as current work, then is marked.
	first := d.cliRound(t, "Jo")
	if first.Baseline.State != "missing" || len(first.Work) != 3 {
		t.Fatalf("Jo's first round: %+v", first)
	}
	jo := d.cliMark(t, "Jo", first.Guard)
	t.Logf("executed: Jo marked %s at revision A (%s)", jo.Entry.ID, jo.Revision)

	// Before Lee's pass, Lee asks about retention and the agent answers
	// Lee's recovery question through bound stdio MCP.
	retention := comment(roundRetention, "Lee", "Is a week enough?")
	owners := comment(roundOwners, "Lee", "Which team is on call?")
	agent := d.mcp(t, "Agent", "commenter")
	var private []string // Everything a pass must never disclose to MCP.
	mcp := func(name string, args params) string {
		out := agent.call(t, name, args)
		exclude(t, out, private...)
		return out
	}
	agentReply := decode[response](t, mcp("reply", params{"id": recovery.ID, "body": "Replay takes under a minute."})).Thread
	answer := agentReply.Messages[len(agentReply.Messages)-1].ID

	// On revision A the agent also proposes two edits and reports Jo's
	// storage question addressed by the first.
	scheduler := "Use one database per worker; the scheduler coordinates writes."
	early := decode[proposal](t, mcp("suggest", params{"id": storage.ID, "replacement": scheduler})).Suggestion
	s2 := decode[proposal](t, mcp("suggest", params{"id": alerts.ID, "replacement": "Open a ticket when the queue stalls."})).Suggestion
	inspected := decode[roundThreadResult](t, mcp("thread", params{"id": storage.ID}))
	question := storage.Messages[0].ID
	reported := decode[roundThreadResult](t, mcp("address", params{
		"id": storage.ID, "message": question, "body": "Writes now go through the scheduler; see the proposal.",
		"revision": inspected.Revision, "guard": inspected.Thread.guard(t), "suggestion": early.ID,
	})).Thread
	evidence := reported.Messages[len(reported.Messages)-1]
	// Local stdio MCP names its author; only remote access stamps agents.
	if a := evidence.Address; a == nil || evidence.Author != "Agent" || a.MessageID != question || a.SuggestionID != early.ID ||
		a.Revision != inspected.Revision || a.FeedbackDigest == "" || reported.Status != "open" {
		t.Fatalf("address evidence: %+v", evidence)
	}

	// Follow the evidence both ways through the CLI and MCP alike.
	follow := func(th roundThread) {
		t.Helper()
		if !slices.Equal(th.AddressedBy[question], []string{evidence.ID}) ||
			!slices.Equal(th.AddressedBy[early.ID], []string{evidence.ID}) || th.AddressState[evidence.ID] != "current" {
			t.Fatalf("evidence links on %s: %+v %+v", th.ID, th.AddressedBy, th.AddressState)
		}
		if th.OriginalQuote != roundStorage || th.suggestion(t, early.ID).Status != "pending" || th.Messages[0].ID != question {
			t.Fatalf("evidence does not lead back to the original quote: %+v", th)
		}
	}
	follow(d.roundThread(t, storage.ID).Thread)
	follow(decode[roundThreadResult](t, mcp("thread", params{"id": storage.ID})).Thread)

	// Lee returns at revision B in the terminal: a guard refused after
	// Lee's own reply, then a mark that leaves Jo's view untouched.
	d.writeFixture(t, path, roundB)
	var leeReply string
	var joBefore cliRound
	tty.step(t, params{"step": "first_pass", "author": "Lee"}, map[string]func() params{
		"confirming": func() params {
			th := d.json(t, "reply", path, retention.ID, "--author", "Lee", "--body", "Two weeks may be safer.", "--json").Thread
			leeReply = th.Messages[len(th.Messages)-1].ID
			return nil
		},
		"ready": func() params {
			joBefore = d.cliRound(t, "Jo")
			return nil
		},
	})
	leeAtB := d.cliRound(t, "Lee")
	lee := revisionEntry{ID: leeAtB.Baseline.Entry, Revision: leeAtB.Baseline.Revision}
	leeAtB.available(t, lee)
	if lee.Revision != leeAtB.Revision || lee.Revision == jo.Revision {
		t.Fatalf("Lee's pass is not at revision B: %+v", leeAtB.Baseline)
	}
	if joAfter := d.cliRound(t, "Jo"); !reflect.DeepEqual(shown(joAfter), shown(joBefore)) {
		t.Fatalf("Lee's mark changed Jo's round:\n%+v\n%+v", joBefore, joAfter)
	}
	t.Logf("executed: Lee's stale terminal mark refused, then marked %s at revision B", lee.ID)

	// The writer saves C. Each reviewer compares from their own pass: Jo
	// sees everything since A, Lee nothing new since B.
	d.writeFixture(t, path, roundC)
	private = append(private, jo.Entry.ID, lee.ID, roundB)
	joRound, leeRound := d.cliRound(t, "Jo"), d.cliRound(t, "Lee")
	joRound.available(t, jo.Entry)
	leeRound.available(t, lee)
	replayInline(t, joRound, roundA, roundC)
	replayInline(t, leeRound, roundB, roundC)
	for _, r := range []cliRound{joRound, leeRound} {
		before, after := headingsOf(r.Comparison.Touched.Before), headingsOf(r.Comparison.Touched.After)
		if !slices.Contains(before, "Recovery") || !slices.Contains(before, "Retention") ||
			slices.Contains(after, "Recovery") || !slices.Contains(after, "Retention") {
			t.Fatalf("%s's touched sections: before %v, after %v", r.Handle, before, after)
		}
	}
	since := append(cliRecordIDs(joRound.New), cliRecordIDs(joRound.Changed)...)
	for _, id := range []string{retention.ID, leeReply, answer, evidence.ID, early.ID, s2.ID} {
		if !slices.Contains(since, id) {
			t.Fatalf("Jo's round omits %s: %v", id, since)
		}
	}
	if slices.Contains(since, question) || slices.Contains(since, alerts.Messages[0].ID) {
		t.Fatalf("Jo's round repeats records Jo already saw: %v", since)
	}
	if len(leeRound.New)+len(leeRound.Changed) != 0 {
		t.Fatalf("Lee's round repeats records Lee already saw: %+v %+v", leeRound.New, leeRound.Changed)
	}

	// Lee compares rendered and raw in the terminal and follows the evidence.
	tty.step(t, params{
		"step": "inspect_round", "author": "Lee", "current": roundKept,
		"rendered": []string{roundRecovery, roundKept},
		"raw": []string{`"## Recovery\n\n` + roundRecovery + `\n\n"`, `"sev"`, `"fourte"`,
			`"` + roundRetention + `\n"`, `"` + roundKept + `\n"`},
		"evidence": params{"suggestion": early.ID, "feedback": "Who coordinates writes?"},
	}, nil)
	t.Log("executed: Lee's terminal comparison from B, raw source and evidence round trip")

	// Proposals made before the saves stay stale: nothing rebases them.
	staleGuard := joRound.Guard
	th := d.roundThread(t, storage.ID)
	contains(t, d.reject(t, "accept", path, early.ID, "--revision", th.Revision, "--guard", th.Thread.guard(t)), "stale")
	if d.contents(t, path) != roundC || th.Thread.suggestion(t, early.ID).Status != "pending" {
		t.Fatal("a pre-save proposal was applied")
	}
	if !hasItem(workFor(t, summaryWork(t, d.ok(t, "summary", path, "--json")), storage.ID),
		workItem{Kind: "pending_decision", SuggestionID: early.ID, Stale: true}) {
		t.Fatal("work hides that the pre-save proposal is stale")
	}

	// After inspecting the round, the agent proposes afresh on C. Jo decides
	// each proposal separately and asks for another round. None of it marks;
	// the guard read before these actions is refused.
	s1 := decode[proposal](t, mcp("suggest", params{"id": storage.ID, "replacement": scheduler})).Suggestion
	th = d.roundThread(t, storage.ID)
	d.ok(t, "accept", path, s1.ID, "--revision", th.Revision, "--guard", th.Thread.guard(t), "--json")
	accepted := strings.Replace(roundC, roundStorage, scheduler, 1)
	if d.contents(t, path) != accepted {
		t.Fatal("acceptance changed more than the reviewed bytes")
	}
	th = d.roundThread(t, storage.ID)
	applied := th.Thread.suggestion(t, s1.ID)
	if applied.Status != "accepted" || applied.AppliedRevision != th.Revision || th.Thread.Status != "open" {
		t.Fatalf("accepted proposal: %+v, thread %s", applied, th.Thread.Status)
	}
	other := d.roundThread(t, alerts.ID)
	d.ok(t, "reject", path, s2.ID, "--guard", other.Thread.guard(t), "--json")
	if d.contents(t, path) != accepted || d.roundThread(t, alerts.ID).Thread.Status != "open" {
		t.Fatal("rejection changed the source or resolved the thread")
	}
	// Acceptance replaced the quoted storage passage, so another round goes
	// to the rejected proposal's passage, which is still attached.
	th = d.roundThread(t, alerts.ID)
	asked := d.json(t, "request", path, alerts.ID, "--to", "Agent", "--body", "Does a ticket page anyone?",
		"--revision", th.Revision, "--guard", th.Thread.guard(t), "--json").Thread
	request := asked.Messages[len(asked.Messages)-1].ID
	contains(t, d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", staleGuard), "inspect again")
	again := d.cliRound(t, "Jo")
	again.available(t, jo.Entry)
	since = append(cliRecordIDs(again.New), cliRecordIDs(again.Changed)...)
	for _, id := range []string{early.ID, s1.ID, s2.ID, request} {
		if !slices.Contains(since, id) {
			t.Fatalf("Jo's own action %s is not new or changed since the pass: %v", id, since)
		}
	}
	d.cliRound(t, "Lee").available(t, lee)
	jo = d.cliMark(t, "Jo", again.Guard)
	marked := d.cliRound(t, "Jo")
	marked.available(t, jo.Entry)
	if len(marked.New)+len(marked.Changed)+len(marked.Comparison.Inline) != 0 ||
		!hasItem(workFor(t, summaryWork(t, d.ok(t, "round", path, "--as", "Jo", "--json")), alerts.ID),
			workItem{Kind: "needs_response", RequestID: request}) {
		t.Fatalf("fresh mark after the request: %+v", marked)
	}
	private = append(private, jo.Entry.ID)
	t.Logf("executed: pre-save %s refused as stale; Jo accepted fresh %s (applied at %s), rejected %s, requested %s; stale mark refused; marked %s",
		early.ID, s1.ID, applied.AppliedRevision, s2.ID, request, jo.Entry.ID)

	// Lee loses an acceptance to an external save of the same passage, then
	// inspects and rejects the now-stale proposal.
	s3 := decode[proposal](t, mcp("suggest", params{"id": owners.ID, "replacement": "The platform team owns and pages for the queue."})).Suggestion
	external := strings.Replace(accepted, roundOwners, "The platform team owns and runs the queue.", 1)
	tty.step(t, params{"step": "race_decision", "author": "Lee", "suggestion": s3.ID, "threads": 5},
		map[string]func() params{"confirming": func() params {
			d.writeFixture(t, path, external)
			return nil
		}})
	if d.contents(t, path) != external {
		t.Fatal("a stale terminal decision overwrote the external save")
	}
	if th := d.roundThread(t, owners.ID).Thread; th.suggestion(t, s3.ID).Status != "rejected" || th.Status != "open" {
		t.Fatalf("Lee's second decision: %+v", th)
	}
	d.cliRound(t, "Lee").available(t, lee)
	t.Log("executed: Lee's terminal acceptance lost to an external save; Lee rejected after inspecting again")

	// The agent proposes again and reports Jo's rotation question addressed
	// by a range; a later save above the passage makes both stale.
	s4 := decode[proposal](t, mcp("suggest", params{"id": alerts.ID, "replacement": "Page the on-call engineer and open a ticket."})).Suggestion
	inspected = decode[roundThreadResult](t, mcp("thread", params{"id": alerts.ID}))
	start := strings.Index(external, roundAlerts)
	ranged := decode[roundThreadResult](t, mcp("address", params{
		"id": alerts.ID, "message": alerts.Messages[0].ID, "body": "The runbook names the rotation.",
		"revision": inspected.Revision, "guard": inspected.Thread.guard(t), "start": start, "end": start + len(roundAlerts),
	})).Thread
	rangeEvidence := ranged.Messages[len(ranged.Messages)-1].ID
	d.writeFixture(t, path, strings.Replace(external, roundWorkers, "All w"+roundWorkers[1:], 1))
	if state := d.roundThread(t, alerts.ID).Thread.AddressState[rangeEvidence]; state != "stale" {
		t.Fatalf("range evidence on an earlier revision: %q", state)
	}

	// A resumed agent reads the same work through the CLI and MCP, without
	// any pass, and can answer but not decide or resolve.
	resumed := d.mcp(t, "Agent", "commenter")
	mcpSummary := resumed.call(t, "summary", params{})
	exclude(t, mcpSummary, private...)
	work := summaryWork(t, mcpSummary)
	if cli := summaryWork(t, d.ok(t, "summary", path, "--json")); !reflect.DeepEqual(cli, work) {
		t.Fatalf("CLI and MCP work differ:\n%+v\n%+v", cli, work)
	}
	if round := summaryWork(t, d.ok(t, "round", path, "--as", "Lee", "--json")); !reflect.DeepEqual(round, work) {
		t.Fatalf("Lee's round and the agent's work differ:\n%+v\n%+v", round, work)
	}
	for _, id := range []string{storage.ID, recovery.ID, alerts.ID, retention.ID, owners.ID} {
		if g := workFor(t, work, id); g.Status != "open" {
			t.Fatalf("open thread %s: %+v", id, g)
		}
	}
	// The accepted edit replaced the quoted storage passage: its evidence
	// stays reachable beside a placement check, and the thread stays open.
	g := workFor(t, work, storage.ID)
	if !hasItem(g, workItem{Kind: "awaiting_verification", MessageID: question, AddressID: evidence.ID, SuggestionID: early.ID}) ||
		!hasItem(g, workItem{Kind: "pending_decision", SuggestionID: early.ID, Stale: true}) ||
		!slices.Contains(g.Kinds, "placement_check") ||
		!slices.ContainsFunc(g.Decided, func(x decidedItem) bool {
			return x.SuggestionID == s1.ID && x.Result == "applied" && x.AppliedRevision == applied.AppliedRevision
		}) {
		t.Fatalf("storage work: %+v", g)
	}
	if g := workFor(t, work, recovery.ID); !hasItem(g, workItem{Kind: "placement_check", Reason: "detached"}) {
		t.Fatalf("deleted passage left work: %+v", g)
	}
	g = workFor(t, work, alerts.ID)
	if !hasItem(g, workItem{Kind: "pending_decision", SuggestionID: s4.ID, Stale: true}) ||
		hasItem(g, workItem{Kind: "awaiting_verification", AddressID: rangeEvidence}) ||
		!slices.ContainsFunc(g.Items, func(item workItem) bool { return item.RequestID == request }) ||
		!slices.ContainsFunc(g.Decided, func(x decidedItem) bool { return x.SuggestionID == s2.ID && x.Result == "rejected" }) {
		t.Fatalf("alerts work: %+v", g)
	}
	// Revision C rewrote the retention passage; the external save, owners.
	if g := workFor(t, work, retention.ID); !slices.Contains(g.Kinds, "placement_check") {
		t.Fatalf("retention work: %+v", g)
	}
	if g := workFor(t, work, owners.ID); !slices.Contains(g.Kinds, "placement_check") ||
		!slices.ContainsFunc(g.Decided, func(x decidedItem) bool { return x.SuggestionID == s3.ID && x.Result == "rejected" }) {
		t.Fatalf("owners work: %+v", g)
	}
	for _, op := range []string{"accept", "reject", "resolve"} {
		resumed.denied(t, op, params{"id": s4.ID})
	}
	resumed.call(t, "reply", params{"id": recovery.ID, "body": "Replay was measured at 40 seconds."})
	d.cliRound(t, "Lee").available(t, lee)
	d.cliRound(t, "Jo").available(t, jo.Entry)
	t.Logf("executed: resumed agent read %d work groups identically through CLI, MCP and round", len(work))
}
