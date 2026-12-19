package e2e

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type params map[string]any

type rpcReply struct {
	JSONRPC string
	ID      int
	Error   *struct {
		Code    int
		Message string
	}
	Result struct {
		ProtocolVersion string
		ServerInfo      struct{ Name, Version string }
		Capabilities    struct{ Tools map[string]any }
		Tools           []struct{ Name string }
		IsError         bool
		Content         []struct{ Type, Text string }
	}
}

type mcpClient struct {
	in   *json.Encoder
	next func() string
	id   int
}

func (c *mcpClient) request(t *testing.T, method string, args params) rpcReply {
	t.Helper()
	c.id++
	if err := c.in.Encode(params{"jsonrpc": "2.0", "id": c.id, "method": method, "params": args}); err != nil {
		t.Fatal(err)
	}
	r := decode[rpcReply](t, c.next())
	if r.JSONRPC != "2.0" || r.ID != c.id {
		t.Fatalf("%s: unexpected JSON-RPC response, want ID %d, got %+v", method, c.id, r)
	}
	return r
}

func (c *mcpClient) initialize(t *testing.T) {
	t.Helper()
	const version = "2025-06-18"
	init := c.request(t, "initialize", params{
		"protocolVersion": version, "capabilities": params{},
		"clientInfo": params{"name": "test-client", "version": "1"},
	})
	if init.Error != nil || init.Result.ProtocolVersion != version || init.Result.Capabilities.Tools == nil {
		t.Fatalf("failed MCP handshake: %+v", init)
	}
	if server := init.Result.ServerInfo; server.Name != "doct" || server.Version != binaryVersion {
		t.Fatalf("MCP serverInfo: got %+v, want doct %q", server, binaryVersion)
	}
	if err := c.in.Encode(params{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		t.Fatal(err)
	}
}

func (d draft) mcp(t *testing.T, identity, role string) *mcpClient {
	t.Helper()
	args := []string{"mcp", path, "--as", identity}
	if role != "" {
		args = append(args, "--role", role)
	}
	in, next := d.stream(t, args...)
	c := &mcpClient{in: in, next: next}
	c.initialize(t)
	list := c.request(t, "tools/list", params{})
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	want := "artifacts changes inbox link notifications outline questions read search section summary thread threads"
	if role == "commenter" || role == "editor" {
		want += " address approve comment complete reply suggest"
	}
	if role == "editor" {
		want += " accept assign delete delete_thread edit reject reopen request resolve trash unassign undo unhighlight"
	}
	slices.Sort(names)
	expected := strings.Fields(want)
	slices.Sort(expected)
	if list.Error != nil || !slices.Equal(names, expected) {
		t.Fatalf("--role %q: advertised %v, want %v", role, names, expected)
	}
	return c
}

func (c *mcpClient) call(t *testing.T, name string, args params) string {
	t.Helper()
	r := c.request(t, "tools/call", params{"name": name, "arguments": args})
	content := r.Result.Content
	if r.Error != nil || r.Result.IsError || len(content) != 1 || content[0].Type != "text" {
		t.Fatalf("MCP %s: %+v", name, r)
	}
	return content[0].Text
}

func (c *mcpClient) denied(t *testing.T, name string, args params) {
	t.Helper()
	r := c.request(t, "tools/call", params{"name": name, "arguments": args})
	// Unknown tools are protocol errors; rejected tool inputs are tool errors.
	if r.Error != nil && r.Error.Code == -32602 && r.Error.Message != "" {
		return
	}
	if !r.Result.IsError || len(r.Result.Content) != 1 || r.Result.Content[0].Text == "" {
		t.Fatalf("MCP %s %v: expected rejection, got %+v", name, args, r)
	}
}

func TestAgentMCPQuestions(t *testing.T) {
	d := newDraft(t, "~~~doct-question\nversion: 1\nid: cutover\nkind: approve\nprompt: Ship?\nrecommend: no\n~~~\n")
	reader := d.mcp(t, "lead", "reader")
	local := d.ok(t, "questions", filepath.Join(d.dir, path), "--json")
	got := reader.call(t, "questions", params{})
	if strings.TrimSpace(local) != got {
		t.Fatalf("CLI and MCP disagree: %s vs %s", local, got)
	}
	contains(t, got, `"question_scan":"complete"`, `"document_id":""`, `"recommend":false`, `"answered":false`, `"answers":[]`)
	exclude(t, got, `"instance":`, `"markdown":`)
	reader.denied(t, "questions", params{"path": path})
	reader.denied(t, "questions", params{"document_id": "other"})
	reader.denied(t, "questions", params{"answer": false})
	d.check(t, false)
}

func TestAgentMCP(t *testing.T) {
	d := newDraft(t, "# Design\nUse **one** queue.\n")
	other := newDraft(t, "Private **one**")
	otherPath := filepath.Join(other.dir, path)
	d.reject(t, "mcp", path)
	d.reject(t, "mcp", path, "--as", "bot", "--role", "admin")
	base := d.serve(t)
	d.reject(t, "mcp", base, "--as", "bot", "--role", "editor")

	reader := d.mcp(t, "lead", "") // No explicit role grants read access only.
	read := decode[struct{ Revision, Markdown string }](t, reader.call(t, "read", params{}))
	if read.Revision == "" || read.Markdown != d.source {
		t.Fatalf("unexpected MCP read: %+v", read)
	}
	reader.denied(t, "read", params{"path": otherPath})
	reader.denied(t, "comment", params{"quote": "**one**", "body": "Not allowed"})
	bot := d.mcp(t, "bot", "commenter")
	bot.denied(t, "comment", params{"quote": "**one**", "body": "Forged", "author": "lead"})
	bot.denied(t, "comment", params{"quote": "**one**", "body": "Off target", "path": otherPath})
	d.check(t, false)
	other.check(t, false)

	comment := decode[response](t, bot.call(t, "comment", params{
		"quote": "**one**", "body": "Check this, @lead?", "revision": read.Revision,
	})).Thread
	id := comment.ID
	if id == "" || comment.Author != "bot" || len(comment.Messages) != 1 || comment.Messages[0].Author != "bot" {
		t.Fatalf("launcher identity not applied: %+v", comment)
	}
	inbox := decode[response](t, reader.call(t, "inbox", params{}))
	if len(inbox.Threads) != 1 || inbox.Threads[0].ID != id {
		t.Fatalf("reader did not see mention: %+v", inbox)
	}
	bot.denied(t, "inbox", params{"author": "lead"})
	if own := decode[response](t, bot.call(t, "inbox", params{})); own.Threads == nil || len(own.Threads) != 0 {
		t.Fatalf("wrong inbox scope: %+v", own)
	}
	p := decode[proposal](t, bot.call(t, "suggest", params{"id": id, "replacement": "**two**"}))
	if p.Suggestion.Author != "bot" || p.Suggestion.ID == "" || p.Suggestion.Status != "pending" {
		t.Fatalf("unexpected agent suggestion: %+v", p)
	}
	contains(t, p.Diff, "- **one**", "+ **two**")
	d.rejectUpdate(t, "accept", base, p.Suggestion.ID, "--json")
	before := d.contents(t, path+".doct.json")
	bot.denied(t, "suggest", params{"id": id})
	bot.denied(t, "assign", params{"id": id, "assignee": "bot"})
	bot.denied(t, "accept", params{"id": p.Suggestion.ID})
	reader.denied(t, "reply", params{"id": id, "body": "Not allowed"})
	editor := d.mcp(t, "editor", "editor")
	editor.denied(t, "accept", params{"id": p.Suggestion.ID, "path": otherPath})
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("a denied MCP request changed the discussion")
	}
	d.check(t, true)

	cursor := decode[delta](t, d.ok(t, "changes", path, "--json")).Cursor
	accepted := decode[proposal](t, editor.call(t, "accept", params{"id": p.Suggestion.ID, "revision": read.Revision}))
	if accepted.Suggestion.ID != p.Suggestion.ID || accepted.Suggestion.Status != "accepted" || d.contents(t, path) != "# Design\nUse **two** queue.\n" {
		t.Fatalf("editor could not apply the proposal: %+v", accepted)
	}
	// A reader that stayed connected can resume a CLI cursor across the rename.
	update := decode[delta](t, reader.call(t, "changes", params{"since": cursor}))
	if update.Revision == read.Revision || len(update.Sections) != 1 || update.Sections[0].Markdown != "# Design\nUse **two** queue.\n" ||
		len(update.Threads) != 1 || update.Threads[0].ID != id || !slices.Equal(update.Threads[0].Suggestions, []suggestion{accepted.Suggestion}) {
		t.Fatalf("missing accepted edit in MCP changes: %+v", update)
	}
	contains(t, d.ok(t, "thread", path, id), "Check this, @lead?", "bot", p.Suggestion.ID, "accepted")
	other.check(t, false)
}

func TestMCPReviewEvidence(t *testing.T) {
	d := newDraft(t, "Use one queue.")
	editor := d.mcp(t, "lead", "editor")
	bot := d.mcp(t, "bot", "commenter")
	initial := d.json(t, "comment", path, "--quote", "one", "--body", "Review this", "--json")
	id, rev := initial.Thread.ID, initial.Revision
	assigned := decode[response](t, editor.call(t, "assign", params{"id": id, "assignee": "bot"})).Thread
	asked := decode[response](t, editor.call(t, "request", params{
		"id": id, "assignee": "bot", "body": "Who owns it?", "guard": assigned.Controls[0].Guard, "revision": rev,
	})).Thread
	if len(asked.Messages) != 2 {
		t.Fatalf("missing request: %+v", asked)
	}
	q := asked.Messages[1]
	if q.ID == "" || q.Author != "lead" || q.Agent || q.Body != "Who owns it?" || q.Request == nil ||
		q.Request.To != "bot" || q.Request.Quote != "one" || q.Request.Start != 4 || q.Request.Revision != rev {
		t.Fatalf("wrong request: %+v", q)
	}
	notes := decode[activityResult](t, bot.call(t, "notifications", params{})).Notifications
	if len(notes) != 1 || notes[0].ThreadID != id || !slices.ContainsFunc(notes[0].Items, func(n notification) bool {
		return n.Reason == "request" && n.RequestID == q.ID && n.MessageID == q.ID
	}) {
		t.Fatalf("missing question in bot feed: %+v", notes)
	}
	bot.call(t, "reply", params{"id": id, "body": "approved"})
	editor.call(t, "resolve", params{"id": id})
	summary := decode[activityResult](t, bot.call(t, "summary", params{})).Summary
	if len(summary) != 1 || summary[0].ThreadID != id || len(summary[0].Outstanding) != 1 ||
		summary[0].Outstanding[0].RequestID != q.ID || len(summary[0].Approvals) != 0 {
		t.Fatalf("prose or resolution changed request state: %+v", summary)
	}
	answer := params{"id": q.ID, "body": "The consumer owns the queue.", "revision": rev}
	bot.denied(t, "approve", answer)
	editor.call(t, "reopen", params{"id": id})
	before := d.contents(t, path+".doct.json")
	editor.denied(t, "approve", answer) // not the recipient
	bot.denied(t, "approve", params{"id": q.ID, "body": "yes"})
	bot.denied(t, "approve", params{"id": q.ID, "body": "yes", "revision": rev, "guard": asked.Controls[0].Guard})
	bot.denied(t, "complete", params{"id": q.ID, "body": "yes", "revision": rev, "author": "lead"})
	bot.denied(t, "notifications", params{"author": "lead"})
	bot.denied(t, "summary", params{"path": path})
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("invalid review calls changed the sidecar")
	}
	approved := decode[response](t, bot.call(t, "approve", answer)).Thread
	if len(approved.Messages) != 4 || approved.Status != "open" {
		t.Fatalf("unexpected approval: %+v", approved)
	}
	a := approved.Messages[3]
	if a.ID == "" || a.Response == nil || a.Response.RequestID != q.ID || a.Response.Outcome != "approve" ||
		a.Body != answer["body"] || a.Author != "bot" || a.Agent {
		t.Fatalf("incorrect evidence: %+v", a)
	}

	// A new client with the same identity can inspect and deliberately repeat the answer.
	before = d.contents(t, path+".doct.json")
	bot = d.mcp(t, "bot", "commenter")
	cursor := decode[delta](t, bot.call(t, "changes", params{})).Cursor
	replayed := decode[response](t, bot.call(t, "approve", answer)).Thread
	if len(replayed.Messages) != 4 || replayed.Messages[3].ID != a.ID {
		t.Fatalf("different outcome after reconnect: %+v", replayed)
	}
	bot.denied(t, "complete", answer)
	bot.denied(t, "approve", params{"id": q.ID, "body": "changed", "revision": rev})
	update := decode[delta](t, bot.call(t, "changes", params{"since": cursor}))
	if len(update.Threads) != 0 || d.contents(t, path+".doct.json") != before {
		t.Fatal("retry or competing outcome changed the review")
	}
	notes = decode[activityResult](t, editor.call(t, "notifications", params{})).Notifications
	if len(notes) != 1 || !slices.ContainsFunc(notes[0].Items, func(n notification) bool {
		return n.Reason == "response" && n.RequestID == q.ID && n.MessageID == a.ID && n.Outcome == "approve"
	}) {
		t.Fatalf("missing evidence notification: %+v", notes)
	}
	current := d.summary(t, path, id)
	if len(current.Approvals) != 1 || current.Approvals[0].ResponseID != a.ID ||
		len(current.Outstanding) != 0 || len(current.Completions) != 0 {
		t.Fatalf("CLI disagrees with MCP approval: %+v", current)
	}
	d.check(t, true)
}

func TestMCPExactProposalAfterMove(t *testing.T) {
	d := newDraft(t, "café\r\ncafé")
	initial := d.json(t, "highlight", path, "--quote", "café", "--start", "7", "--json")
	id, rev := initial.Thread.ID, initial.Revision
	editor := d.mcp(t, "lead", "editor")
	bot := d.mcp(t, "bot", "commenter")
	asked := decode[response](t, editor.call(t, "request", params{"id": id, "assignee": "bot", "body": "Duplicate?"})).Thread
	requestID := asked.Messages[0].ID
	old := decode[proposal](t, bot.call(t, "suggest", params{"id": id, "replacement": ""})).Suggestion
	if old.Anchor.Start != 7 || old.Anchor.Quote != "café" || old.Anchor.Revision != rev {
		t.Fatalf("wrong saved target: %+v", old)
	}
	d.ok(t, "reattach", path, id, "--quote", "café", "--start", "0")
	before := d.contents(t, path+".doct.json")
	bot.denied(t, "complete", params{"id": requestID, "body": "confirmed", "revision": rev})
	editor.denied(t, "accept", params{"id": old.ID})
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("moved proposal or request was changed")
	}
	d.check(t, true)
	summary := decode[activityResult](t, bot.call(t, "summary", params{})).Summary
	if len(summary) != 1 || len(summary[0].Stale) != 1 || summary[0].Stale[0].RequestID != requestID ||
		len(summary[0].Pending) != 1 || summary[0].Pending[0].SuggestionID != old.ID || !summary[0].Pending[0].Stale {
		t.Fatalf("moved review not stale: %+v", summary)
	}
	editor.call(t, "reject", params{"id": old.ID})
	asked = decode[response](t, editor.call(t, "request", params{"id": id, "assignee": "bot", "body": "Check first copy"})).Thread
	fresh := decode[proposal](t, bot.call(t, "suggest", params{"id": id, "replacement": ""})).Suggestion
	inspected := decode[response](t, editor.call(t, "thread", params{"id": id})).Thread
	answered := decode[response](t, bot.call(t, "complete", params{
		"id": asked.Messages[1].ID, "revision": rev, "body": "The second copy remains.",
	})).Thread
	if len(answered.Messages) != 3 || answered.Messages[2].Response == nil || answered.Messages[2].Response.Outcome != "complete" {
		t.Fatalf("completion not recorded: %+v", answered)
	}
	editor.denied(t, "accept", params{"id": fresh.ID, "revision": rev, "guard": inspected.Controls[0].Guard})
	d.check(t, true)
	accepted := decode[proposal](t, editor.call(t, "accept", params{
		"id": fresh.ID, "revision": rev, "guard": answered.Controls[0].Guard,
	})).Suggestion
	if accepted.ID != fresh.ID || accepted.Status != "accepted" || accepted.Anchor.Start != 0 || d.contents(t, path) != "\r\ncafé" {
		t.Fatalf("deletion did not apply to the reviewed occurrence: %+v", accepted)
	}
}
