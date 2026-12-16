package e2e

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Consume the public JSON as an external client. Copy targets verbatim; do
// not reproduce the implementation's key derivation or selection algorithm.
type artifactListing struct {
	Path, Revision, Instance string
	DocumentID               string `json:"document_id"`
	Artifacts                []artifactChoice
}

type artifactChoice struct {
	Kind, Description string
	Start, End        int
	Target, Image     params
	Elements          []artifactChoice
}

func choice(t *testing.T, source string, choices []artifactChoice, kind, statement string) artifactChoice {
	t.Helper()
	for _, c := range choices {
		if c.Kind != kind || c.Target == nil {
			continue
		}
		if c.Start < 0 || c.End <= c.Start || c.End > len(source) || c.Description == "" {
			t.Fatalf("invalid %s choice: %+v", kind, c)
		}
		if strings.Contains(source[c.Start:c.End], statement) {
			return c
		}
	}
	t.Fatalf("no selectable %s for %q in %+v", kind, statement, choices)
	return artifactChoice{}
}

func (v artifactListing) comment(c artifactChoice, body string) params {
	return params{"target": c.Target, "revision": v.Revision, "expected_document_id": v.DocumentID, "body": body}
}

func (v artifactListing) args(t *testing.T, c artifactChoice, body string) []string {
	t.Helper()
	return []string{"comment", v.Path, "--revision", v.Revision, "--expected-document-id", v.DocumentID,
		"--target", remoteJSON(t, c.Target), "--body", body, "--json"}
}

type artifactLocation struct {
	State, Reason string
	Start, End    *int
}

func (l artifactLocation) check(t *testing.T, state string, start, end int) {
	t.Helper()
	if state == "attached" {
		if l.State != state || l.Start == nil || l.End == nil || *l.Start != start || *l.End != end {
			t.Fatalf("expected attached [%d:%d], got %s", start, end, remoteJSON(t, l))
		}
	} else if l.State != state || l.Start != nil || l.End != nil || l.Reason == "" {
		t.Fatalf("expected %s with a reason and no offsets, got %s", state, remoteJSON(t, l))
	}
}

type artifactThread struct {
	thread
	Target params
	Anchor struct {
		Start           int
		Quote, Revision string
	}
	Location     artifactLocation
	CurrentQuote string `json:"current_quote"`
}

func (th artifactThread) original(t *testing.T, c artifactChoice, source, revision string) {
	t.Helper()
	quote := source[c.Start:c.End]
	if th.ID == "" || !reflect.DeepEqual(th.Target, c.Target) || th.Anchor.Revision != revision || th.Anchor.Start != c.Start ||
		th.OriginalQuote != quote || th.Anchor.Quote != quote {
		t.Fatalf("lost %s selection %v at %d %q: %+v", revision, c.Target, c.Start, quote, th)
	}
}

type artifactResult struct {
	Revision   string
	DocumentID string `json:"document_id"`
	Thread     artifactThread
	Threads    []artifactThread
}

const flowStart = "```mermaid\nflowchart LR\n%% id: jobs\n"
const flowSource = "# Café\n\n" + flowStart + "A[Run]\nB[Run]\nA -->|yes| B\nA -->|no| B\n```\n\nThe scheduler always records its decision.\n"

func TestArtifactMeaningAndHistory(t *testing.T) {
	d := newDraft(t, flowSource)
	bot := d.mcp(t, "sam", "commenter")
	editor := d.mcp(t, "lee", "editor")
	view := decode[artifactListing](t, bot.call(t, "artifacts", params{}))
	flow := choice(t, d.source, view.Artifacts, "flowchart", "jobs")
	a := choice(t, d.source, flow.Elements, "node", "A[Run]")
	b := choice(t, d.source, flow.Elements, "node", "B[Run]")
	yes := choice(t, d.source, flow.Elements, "edge", "|yes|")
	no := choice(t, d.source, flow.Elements, "edge", "|no|")
	if reflect.DeepEqual(a.Target, b.Target) || reflect.DeepEqual(yes.Target, no.Target) {
		t.Fatal("repeated labels or endpoints collapsed distinct choices")
	}
	bot.denied(t, "comment", params{"target": b.Target, "revision": view.Revision, "body": "Missing empty ID"})
	d.check(t, false)
	opened := decode[artifactResult](t, bot.call(t, "comment", view.comment(b, "PrivateNode")))
	id := opened.Thread.ID
	opened.Thread.original(t, b, d.source, view.Revision)
	before := d.contents(t, path+".doct.json")
	bot.denied(t, "comment", view.comment(a, "Obsolete empty binding"))
	d.rejectUpdate(t, view.args(t, a, "Obsolete empty binding")...)
	if d.contents(t, path+".doct.json") != before || opened.DocumentID == "" {
		t.Fatal("first typed comment did not invalidate the empty review binding")
	}
	view.DocumentID = opened.DocumentID
	edge := decode[artifactResult](t, d.ok(t, view.args(t, yes, "Why yes?")...)).Thread
	edge.original(t, yes, d.source, view.Revision)
	// The very same bytes are reviewable as source, but not as an edit
	// request or substitution on the edge itself.
	quote := d.source[yes.Start:yes.End]
	passage := decode[artifactResult](t, bot.call(t, "comment", params{"quote": quote, "body": "Spelling?"})).Thread
	if passage.Target != nil || passage.Anchor != edge.Anchor || passage.ID == edge.ID {
		t.Fatalf("text and edge were not independently selected: %+v", passage)
	}
	before = d.contents(t, path+".doct.json")
	editor.denied(t, "suggest", params{"id": edge.ID, "replacement": "yes"})
	editor.denied(t, "request", params{"id": edge.ID, "assignee": "sam", "body": "Explain"})
	d.rejectUpdate(t, "reattach", path, edge.ID, "--quote", "scheduler")
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("denied text operation modified an artifact discussion")
	}
	d.ok(t, "suggest", path, passage.ID, "--with", "A -->|ok| B")

	inspect := func(id string, original artifactChoice, state, current string) artifactThread {
		t.Helper()
		got := decode[artifactResult](t, bot.call(t, "thread", params{"id": id}))
		th := got.Thread
		th.original(t, original, flowSource, view.Revision)
		if th.ID != id || got.Revision == "" || (got.Revision == view.Revision) != (d.source == flowSource) {
			t.Fatalf("wrong thread or revision: %+v", got)
		}
		start := strings.Index(d.source, current)
		th.Location.check(t, state, start, start+len(current))
		if th.CurrentQuote != current {
			t.Fatalf("current statement %q, want %q", th.CurrentQuote, current)
		}
		return th
	}
	// Add a conflicting parent far beyond the text anchor's context window.
	d.edit(t, flowSource+"\n"+flowStart+"X --> Y\n```\n")
	inspect(edge.ID, yes, "ambiguous", "")
	d.detail(t, path, passage.ID).attached(t, yes.Start, quote)
	const moved = "# Rerouted\n\nBefore dispatch:\n\n```mermaid\nflowchart TD\n%% id: jobs\nB[Validate first]\nA[Run]\nA -->|no| B\nA -->|yes| B\n```\n"
	d.edit(t, moved)
	inspect(id, b, "attached", "B[Validate first]")
	inspect(edge.ID, yes, "attached", quote)
	d.rejectUpdate(t, view.args(t, a, "Old revision")...)
	d.edit(t, strings.Replace(moved, quote, quote+"\n"+quote, 1))
	inspect(edge.ID, yes, "ambiguous", "")
	inspect(id, b, "attached", "B[Validate first]")
	const removed = flowStart + "A[Run]\nC[Run]\nA -->|yes| C\n```\n"
	d.edit(t, removed)
	inspect(edge.ID, yes, "detached", "")
	inspect(id, b, "detached", "")
	bot.call(t, "reply", params{"id": id, "body": "Still asking about B"})
	th := d.detail(t, path, id)
	mid := th.Messages[0].ID
	d.ok(t, "delete", path, mid, "--guard", th.control(t, mid).Guard)
	for _, op := range []string{"unhighlight", "delete-thread"} {
		d.ok(t, op, path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	}
	bot.denied(t, "thread", params{"id": id})
	trash := editor.call(t, "trash", params{})
	exclude(t, trash, "PrivateNode", "Still asking about B", "B[Run]", `"target"`)
	ctl := decode[response](t, trash).recovery(t, id)
	undo := params{"id": id, "guard": ctl.Guard, "undo": ctl.Undo}
	bot.denied(t, "undo", undo)
	editor.call(t, "undo", undo)
	back := inspect(id, b, "detached", "")
	if !back.Unhighlighted || len(back.Messages) != 2 || !back.Messages[0].Deleted || back.Messages[0].Body != "" || back.Messages[1].Body != "Still asking about B" {
		t.Fatalf("restore changed independent history: %+v", back)
	}
	d.edit(t, flowSource)
	if !inspect(id, b, "attached", "B[Run]").Unhighlighted {
		t.Fatal("restoring the node recreated its suppressed mark")
	}
	d.check(t, true)
}

func TestArtifactProtectedReview(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	s.edit(t, flowSource)
	s.enableAgents(t, s.json(t, "init", path, "--json").DocumentID)
	s.start(t, "127.0.0.1")
	before := s.contents(t, path+".doct.json")
	cli := decode[artifactListing](t, s.cli(t, s.reader, true, "artifacts", s.base, "--json"))
	reader := s.remoteMCP(t, s.observer, "observer", "proposer")
	view := decode[artifactListing](t, reader.call(t, "artifacts", params{}))
	if cli.Path != s.base || cli.Instance == "" || view.DocumentID != cli.DocumentID || view.Revision != cli.Revision || !reflect.DeepEqual(view.Artifacts, cli.Artifacts) {
		t.Fatal("protected source-only inventories disagree")
	}
	flow := choice(t, s.source, cli.Artifacts, "flowchart", "jobs")
	args := cli.args(t, flow, "Whole diagram")
	s.cli(t, s.commenter, false, args...)
	s.cli(t, s.commenter, false, append(args, "--instance", cli.DocumentID)...)
	args = append(args, "--instance", cli.Instance)
	s.cli(t, s.reader, false, args...)
	s.cli(t, s.commenter, false, args...) // A different actor cannot reuse the reader's instance.
	reader.denied(t, "comment", view.comment(flow, "Read only"))
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("denied protected comment changed the review")
	}
	writer := decode[artifactListing](t, s.cli(t, s.commenter, true, "artifacts", s.base, "--json"))
	if writer.Instance == "" || writer.Instance == cli.Instance || writer.DocumentID != cli.DocumentID || writer.Revision != cli.Revision || !reflect.DeepEqual(writer.Artifacts, cli.Artifacts) {
		t.Fatal("commenter did not get an actor-bound instance for the same design")
	}
	args = append(writer.args(t, flow, "Whole diagram"), "--instance", writer.Instance)
	whole := decode[artifactResult](t, s.cli(t, s.commenter, true, args...)).Thread
	whole.original(t, flow, s.source, view.Revision)
	bot := s.remoteMCP(t, s.checker, "checker", "commenter")
	edge := choice(t, s.source, flow.Elements, "edge", "|no|")
	posted := decode[artifactResult](t, bot.call(t, "comment", view.comment(edge, "Why reject?"))).Thread
	s.cli(t, s.commenter, true, "reply", s.base, posted.ID, "--body", "It timed out")
	verified := decode[artifactResult](t, reader.call(t, "thread", params{"id": posted.ID})).Thread
	verified.original(t, edge, s.source, view.Revision)
	if verified.ID != posted.ID || len(verified.Messages) != 2 || !verified.Messages[0].Agent || verified.Messages[0].Author != "checker" || verified.Messages[1].Author != "Mina" || verified.Messages[1].Body != "It timed out" {
		t.Fatalf("wrong protected conversation: %+v", verified.Messages)
	}
	s.noSecrets(t, s.contents(t, path+".doct.json"))
	s.check(t, true)
}

// A failed selection or even a successful lookup must leave each older file
// untouched. Compare all existing stored data across the first v5 append.
func checkArtifactUpgrade(t *testing.T, d draft, version int) {
	t.Helper()
	const sidecar = path + ".doct.json"
	before := d.contents(t, sidecar)
	old := decode[params](t, before)
	if old["version"] != float64(version) {
		t.Fatalf("wanted v%d fixture, got %v", version, old["version"])
	}
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--json"))
	flow := choice(t, d.source, view.Artifacts, "flowchart", "jobs")
	args := view.args(t, flow, "What changed?")
	d.reject(t, append(args, "--quote", "scheduler")...)
	d.ok(t, "threads", path, "--json")
	if d.contents(t, sidecar) != before {
		t.Fatalf("discovery or failed selection rewrote v%d", version)
	}
	posted := decode[artifactResult](t, d.ok(t, args...)).Thread
	upgraded := decode[params](t, d.contents(t, sidecar))
	threads := upgraded["threads"].([]any)
	if upgraded["version"] != float64(5) || len(threads) != len(old["threads"].([]any))+1 || threads[len(threads)-1].(map[string]any)["id"] != posted.ID {
		t.Fatalf("did not append a v5 discussion to v%d", version)
	}
	upgraded["threads"] = threads[:len(threads)-1]
	upgraded["version"] = old["version"]
	if !reflect.DeepEqual(upgraded, old) {
		t.Fatalf("lost v%d evidence: got %v, want %v", version, upgraded, old)
	}
	d.check(t, true)
}

func TestArtifactUpgradeTextHistory(t *testing.T) {
	for version := 1; version <= 3; version++ {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			d := newDraft(t, flowSource)
			th := d.json(t, "comment", path, "--quote", "scheduler", "--body", "Verify", "--json").Thread
			d.ok(t, "assign", path, th.ID, "--to", "Pat")
			d.ok(t, "suggest", path, th.ID, "--with", "dispatcher")
			if version >= 2 {
				msg := th.Messages[0].ID
				d.ok(t, "edit", path, msg, "--guard", d.detail(t, path, th.ID).control(t, msg).Guard, "--body", "Verify this")
			}
			if version >= 3 {
				d.ok(t, "request", path, th.ID, "--to", "Sam", "--body", "Checked?")
			}
			checkArtifactUpgrade(t, d, version)
		})
	}
}
