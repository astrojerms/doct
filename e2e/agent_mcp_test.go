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

func (d draft) mcp(t *testing.T, identity, role string) *mcpClient {
	t.Helper()
	args := []string{"mcp", path, "--as", identity}
	if role != "" {
		args = append(args, "--role", role)
	}
	in, next := d.stream(t, args...)
	c := &mcpClient{in: in, next: next}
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
	if err := in.Encode(params{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		t.Fatal(err)
	}
	list := c.request(t, "tools/list", params{})
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	want := "changes inbox link outline read search section thread threads"
	if role == "commenter" || role == "editor" {
		want += " comment reply suggest"
	}
	if role == "editor" {
		want += " accept assign delete delete_thread edit reject reopen resolve trash unassign undo unhighlight"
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
