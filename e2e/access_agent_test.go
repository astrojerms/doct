package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (s *accessSession) agentStream(t *testing.T, token string, args ...string) (*json.Encoder, func() string) {
	t.Helper()
	t.Setenv("DOCT_TOKEN", token)
	// The client has no copy of the document or review in its working directory.
	return (draft{dir: s.clientDir}).streamChecked(t, func(text string) {
		s.noSecrets(t, text)
		exclude(t, text, s.dir)
	}, args...)
}

func (s *accessSession) remoteMCP(t *testing.T, token, name, role string) *mcpClient {
	t.Helper()
	args := []string{"mcp", s.base, "--as", name}
	if role != "" {
		args = append(args, "--role", role)
	}
	in, next := s.agentStream(t, token, args...)
	c := &mcpClient{in: in, next: next}
	c.initialize(t)
	return c
}

func remoteTools(t *testing.T, c *mcpClient, role string) {
	t.Helper()
	if discoverAgent(t, c).Error != nil {
		t.Fatal("agent discovery failed")
	}
	list := c.request(t, "tools/list", params{})
	want := strings.Fields("artifacts changes inbox link notifications outline questions read search section summary thread threads")
	if role == "commenter" || role == "proposer" {
		want = append(want, "address", "approve", "comment", "complete", "reply")
	}
	if role == "proposer" {
		want = append(want, "suggest")
	}
	var got []string
	for _, tool := range list.Result.Tools {
		got = append(got, tool.Name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if list.Error != nil || !slices.Equal(got, want) {
		t.Fatalf("effective %s tools: got %v, want %v", role, got, want)
	}
}

func discoverAgent(t *testing.T, c *mcpClient) rpcReply {
	t.Helper()
	return c.request(t, "server/discover", params{"_meta": params{
		"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": params{},
	}})
}

func (a accessAPI) bearer(endpoint, token string) *http.Request {
	req := a.newRequest(endpoint, "")
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

// All of these requests target the first discussion, including decisions and
// responses whose operation ID is not the ID of the guarded discussion.
func collaborationAction(t *testing.T, v response, op, id string) params {
	t.Helper()
	th := v.Threads[0]
	p := action(v, op, th.control(t, th.ID))
	p["id"], p["expected_document_id"] = id, v.DocumentID
	return p
}

func TestAccessAgentRoles(t *testing.T) {
	s := newAccess(t)
	initial := s.json(t, "comment", path, "--quote", "Ship", "--body", "@bot: please review", "--json")
	id := initial.Thread.ID
	p := decode[proposal](t, s.ok(t, "suggest", path, id, "--with", "Hold", "--json"))
	s.enableAgents(t, initial.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	before := s.contents(t, path+".doct.json")
	for _, x := range []struct{ name, token, role string }{
		{"observer", s.observer, "reader"}, {"checker", s.checker, "commenter"}, {"bot", s.bot, "proposer"},
	} {
		login := a.send(a.newRequest("/api/login", fmt.Sprintf(`{"token":%q}`, x.token)), 401)
		a.read(login)
		if len(login.Cookies()) != 0 {
			t.Fatal("agent obtained a browser session")
		}
		snapshot := decode[struct {
			response
			Markdown string
			Actor    struct {
				Name, Role  string
				Agent       bool
				SourceWrite bool `json:"source_write"`
			}
		}](t, a.request(t, x.token, nil, 200))
		v, actor := snapshot.response, snapshot.Actor
		if actor.Name != x.name || actor.Role != x.role || !actor.Agent || actor.SourceWrite ||
			snapshot.Markdown != s.source || v.DocumentID != initial.DocumentID {
			t.Fatalf("wrong scoped snapshot for %s", x.name)
		}
		a.subscribe(a.bearer("/api/events", x.token))
		for _, c := range v.Threads[0].Controls {
			if c.Manage || c.Purge || c.Undo != "" {
				t.Fatalf("agent %s received management controls", x.name)
			}
		}
		for _, op := range []string{"accept", "reject"} {
			a.request(t, x.token, collaborationAction(t, v, op, p.Suggestion.ID), 403)
		}
		for _, op := range []string{"assign", "request"} {
			post := collaborationAction(t, v, op, id)
			post["assignee"] = x.name
			if op == "request" {
				post["body"] = "Can I approve this?"
			}
			a.request(t, x.token, post, 403)
		}
		for _, post := range []params{
			{"op": "init"}, {"op": "highlight", "quote": "Ship"}, {"op": "resolve", "id": id},
			{"op": "reattach", "id": id, "quote": "now"},
		} {
			post["revision"], post["instance"] = v.Revision, v.Instance
			a.request(t, x.token, post, 403)
		}
		mid := initial.Thread.Messages[0].ID
		for _, op := range []string{"delete", "edit", "purge"} {
			a.request(t, x.token, action(v, op, v.Threads[0].control(t, mid)), 403)
		}
		if x.role != "proposer" {
			post := collaborationAction(t, v, "suggest", id)
			post["replacement"] = "Delay"
			a.request(t, x.token, post, 403)
		}
		if x.role == "reader" {
			a.request(t, x.token, params{"op": "comment", "quote": "Ship", "body": "No", "revision": v.Revision, "instance": v.Instance}, 403)
		}
	}
	for _, token := range []string{s.reader, s.commenter} {
		v := a.snapshot(t, token)
		for _, op := range []string{"reject", "accept"} {
			a.request(t, token, collaborationAction(t, v, op, p.Suggestion.ID), 403)
		}
	}
	for _, endpoint := range []string{"/api/events", "/api/document"} {
		a.read(a.send(a.bearer(endpoint, s.outsider), 401))
		a.read(a.send(a.bearer(endpoint+"?document_id="+initial.DocumentID, s.bot), 400))
		req := a.bearer(endpoint, s.bot)
		req.Header.Set("Origin", "https://127.0.0.1:1")
		a.read(a.send(req, 403))
	}
	writer := a.snapshot(t, s.writer)
	accept := collaborationAction(t, writer, "accept", p.Suggestion.ID)
	for _, key := range []string{"expected_document_id", "guard", "revision"} {
		missing := collaborationAction(t, writer, "accept", p.Suggestion.ID)
		delete(missing, key)
		a.request(t, s.writer, missing, 400)
	}
	// Source permission is never a field in a request, even from an editor.
	accept["source_write"] = true
	a.request(t, s.writer, accept, 400)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("denied direct request changed review")
	}
	// Deliberately bypass the CLI. A supplied display name isn't a principal.
	bot := a.snapshot(t, s.bot)
	post := params{"op": "reply", "id": id, "revision": bot.Revision, "instance": bot.Instance, "author": "Jo", "body": "I checked"}
	reply := decode[response](t, a.request(t, s.bot, post, 200)).Thread
	m := reply.Messages[1]
	if !m.Agent || m.Author != "bot" || reply.control(t, m.ID).Manage {
		t.Fatal("forged author or management rights on agent contribution")
	}
	a.request(t, s.bot, action(bot, "edit", reply.control(t, m.ID)), 403)
	// The approved editor can't force a now-stale thread guard, even when
	// the proposal and revision are unchanged.
	a.request(t, s.writer, collaborationAction(t, writer, "accept", p.Suggestion.ID), 409)
	s.noSecrets(t, s.contents(t, path+".doct.json"))
	s.check(t, true)
}

func TestAccessAgentMCPRoles(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	initial := s.json(t, "comment", path, "--quote", "Ship", "--body", "@bot: check", "--json")
	id := initial.Thread.ID
	s.enableAgents(t, initial.DocumentID)
	s.start(t, "127.0.0.1")
	for _, x := range []struct{ token, name, role string }{
		{"", "bot", "reader"}, {s.writer, "Jo", "reader"}, {s.bot, "checker", "reader"},
		{s.bot, "bot", "editor"}, {s.outsider, "away", "reader"},
	} {
		s.cli(t, x.token, false, "mcp", s.base, "--as", x.name, "--role", x.role)
	}
	t.Setenv("SSL_CERT_FILE", "")
	s.cli(t, s.bot, false, "mcp", s.base, "--as", "bot")
	t.Setenv("SSL_CERT_FILE", s.cert)
	asked := decode[response](t, s.cli(t, s.editor, true, "request", s.base, id, "--to", "checker", "--body", "Who owns it?", "--json"))
	rid := asked.Thread.Messages[1].ID
	pid := decode[proposal](t, s.cli(t, s.commenter, true, "suggest", s.base, id, "--with", "Keep", "--json")).Suggestion.ID
	before := s.contents(t, path+".doct.json")
	for _, x := range []struct{ token, name, ceiling string }{{s.observer, "observer", "proposer"}, {s.bot, "bot", ""}} {
		reader := s.remoteMCP(t, x.token, x.name, x.ceiling)
		remoteTools(t, reader, "reader")
		inventory := reader.call(t, "questions", params{})
		contains(t, inventory, `"question_scan":"complete"`, initial.DocumentID, initial.Revision)
		exclude(t, inventory, `"instance":`, `"markdown":`)
		reader.denied(t, "questions", params{"path": path})
		if decode[response](t, reader.call(t, "thread", params{"id": id})).Thread.ID != id {
			t.Fatal("remote reader couldn't inspect its thread")
		}
		reader.denied(t, "reply", params{"id": id, "body": "No"})
		reader.denied(t, "suggest", params{"id": id, "replacement": "Delay"})
		reader.denied(t, "request", params{"id": id, "assignee": "bot", "body": "Check?"})
		reader.denied(t, "accept", params{"id": pid})
	}
	checker := s.remoteMCP(t, s.checker, "checker", "proposer")
	remoteTools(t, checker, "commenter")
	checker.denied(t, "suggest", params{"id": id, "replacement": "Delay"})
	checker.denied(t, "reply", params{"id": id, "body": "Fake", "author": "Sam"})
	checker.denied(t, "notifications", params{"as": "bot"})
	checker.denied(t, "read", params{"path": path})
	checker.denied(t, "read", params{"url": "https://127.0.0.1:1"})
	bot := s.remoteMCP(t, s.bot, "bot", "proposer")
	remoteTools(t, bot, "proposer")
	th := decode[response](t, bot.call(t, "thread", params{"id": id})).Thread
	for _, op := range []string{"accept", "reject"} {
		bot.denied(t, op, params{"id": pid, "revision": initial.Revision, "guard": th.control(t, id).Guard})
	}
	bot.denied(t, "assign", params{"id": id, "assignee": "bot"})
	bot.denied(t, "request", params{"id": id, "assignee": "bot", "body": "Check?"})
	bot.denied(t, "resolve", params{"id": id})
	bot.denied(t, "delete", params{"id": th.Messages[0].ID, "guard": th.control(t, th.Messages[0].ID).Guard})
	bot.denied(t, "purge", params{"id": id, "guard": th.control(t, id).Guard})
	bot.denied(t, "approve", params{"id": rid, "revision": initial.Revision, "body": "Wrong agent"})
	s.cli(t, s.bot, false, "complete", s.base, rid, "--revision", initial.Revision, "--body", "Wrong agent", "--author", "checker")
	s.cli(t, s.bot, false, "notifications", s.base, "--as", "checker")
	s.cli(t, s.bot, false, "inbox", s.base, "--as", "checker")
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("denied tool changed review")
	}
	completed := decode[response](t, checker.call(t, "complete", params{"id": rid, "body": "Runbook assigns Jo", "revision": initial.Revision})).Thread
	m := completed.Messages[2]
	if !m.Agent || m.Author != "checker" || m.Response == nil || m.Response.RequestID != rid || m.Response.Outcome != "complete" || completed.Status != "open" {
		t.Fatal("wrong commenter evidence")
	}
	note := decode[response](t, checker.call(t, "comment", params{"quote": "now", "body": "Timing?"})).Thread
	if note.Messages[0].Author != "checker" || !note.Messages[0].Agent {
		t.Fatal("agent attribution missing on opener")
	}
	retry := decode[response](t, s.cli(t, s.checker, true, "complete", s.base, rid, "--revision", initial.Revision, "--body", m.Body, "--json"))
	if len(retry.Thread.Messages) != 3 || retry.Thread.Messages[2].ID != m.ID {
		t.Fatal("cross-client retry duplicated completion")
	}
	s.noSecrets(t, s.contents(t, path+".doct.json"))
	s.check(t, true)
}

func deniedMCP(t *testing.T, c *mcpClient, id, cursor string) {
	t.Helper()
	next := c.next
	c.next = func() string {
		line := next()
		exclude(t, line, "Ship", "Private discussion", "Original", cursor)
		return line
	}
	defer func() { c.next = next }()
	list := c.request(t, "tools/list", params{})
	if list.Error == nil || len(list.Result.Tools) != 0 || discoverAgent(t, c).Error == nil {
		t.Fatal("remote tool discovery survived loss of access")
	}
	c.denied(t, "read", params{})
	c.denied(t, "questions", params{})
	c.denied(t, "changes", params{"since": cursor})
	c.denied(t, "reply", params{"id": id, "body": "After revocation"})
}

func TestAccessAgentOnly(t *testing.T) {
	s := newAccess(t)
	initial := s.json(t, "init", path, "--json")
	s.enableAgents(t, initial.DocumentID)
	config, err := os.ReadFile(s.access)
	if err != nil {
		t.Fatal(err)
	}
	policy := decode[map[string]json.RawMessage](t, string(config))
	delete(policy, "users")
	config, err = json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.access, config, 0600); err != nil {
		t.Fatal(err)
	}
	sidecar := filepath.Join(s.dir, path+".doct.json")
	original := s.contents(t, path+".doct.json")
	if err := os.Remove(sidecar); err != nil {
		t.Fatal(err)
	}
	s.start(t, "127.0.0.1")
	a := s.api(t)
	for _, endpoint := range []string{"/api/document", "/api/events"} {
		a.read(a.send(a.bearer(endpoint, s.bot), 401))
	}
	s.check(t, false)
	// Installing an initialized review does not activate a grant selected
	// while the server was serving an uninitialized file.
	if err := os.WriteFile(sidecar, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	a.read(a.send(a.bearer("/api/document", s.bot), 401))
	s.start(t, "127.0.0.1")
	fresh := s.api(t)
	if fresh.snapshot(t, s.bot).DocumentID != initial.DocumentID {
		t.Fatal("agent-only grant failed on restart")
	}
	fresh.read(fresh.send(fresh.bearer("/api/document", s.editor), 401))
	s.check(t, true)
}

func TestAccessAgentScopeLoss(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	first := s.json(t, "comment", path, "--quote", "Ship", "--body", "Original", "--json")
	id := first.Thread.ID
	pid := decode[proposal](t, s.ok(t, "suggest", path, id, "--with", "Hold", "--json")).Suggestion.ID
	s.enableAgents(t, first.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	bot, writer := a.snapshot(t, s.bot), a.snapshot(t, s.writer)
	mcp := s.remoteMCP(t, s.bot, "bot", "proposer")
	cursor := decode[delta](t, mcp.call(t, "changes", params{})).Cursor
	stream := a.subscribe(a.bearer("/api/events", s.bot))
	// Substitute only the review ID. Source revision, thread, message and
	// proposal IDs are identical. "away" has a grant for this other ID.
	file := filepath.Join(s.dir, path+".doct.json")
	replacement := strings.Replace(s.contents(t, path+".doct.json"), first.DocumentID, s.otherID, 1)
	if err := os.WriteFile(file, []byte(replacement), 0600); err != nil {
		t.Fatal(err)
	}
	stream.closed()
	current := a.snapshot(t, s.writer)
	if current.DocumentID != s.otherID || current.Threads[0].ID != id || current.Revision != first.Revision {
		t.Fatal("expected readable replacement with reused IDs")
	}
	for _, token := range []string{s.bot, s.outsider} {
		a.read(a.send(a.bearer("/api/document", token), 401))
		a.read(a.send(a.bearer("/api/events", token), 401))
		s.cli(t, token, false, "changes", s.base, "--since", cursor, "--json")
	}
	a.request(t, s.bot, params{"op": "reply", "revision": bot.Revision, "instance": bot.Instance, "id": id, "body": "Wrong review"}, 401)
	a.request(t, s.writer, collaborationAction(t, writer, "accept", pid), 409)
	s.cli(t, s.writer, false, "accept", s.base, pid, "--revision", first.Revision, "--guard", writer.Threads[0].control(t, id).Guard)
	deniedMCP(t, mcp, id, cursor)
	if s.contents(t, path+".doct.json") != replacement {
		t.Fatal("stale agent or human modified the replacement")
	}
	s.check(t, true)
}

func TestAccessAgentRevocation(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	first := s.json(t, "comment", path, "--quote", "Ship", "--body", "Private discussion", "--json")
	s.enableAgents(t, first.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	login := fmt.Sprintf(`{"token":%q}`, s.editor)
	res := a.send(a.newRequest("/api/login", login), 200)
	a.read(res)
	cookie := res.Cookies()[0]
	browser := func(endpoint string) *http.Request {
		req := a.newRequest(endpoint, "")
		req.AddCookie(cookie)
		return req
	}
	bot := a.snapshot(t, s.bot)
	mcp := s.remoteMCP(t, s.bot, "bot", "proposer")
	remoteTools(t, mcp, "proposer")
	cursor := decode[delta](t, mcp.call(t, "changes", params{})).Cursor
	before := s.contents(t, path+".doct.json")
	config, err := os.ReadFile(s.access)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.access)
	if err != nil {
		t.Fatal(err)
	}
	agentStream := a.subscribe(a.bearer("/api/events", s.bot))
	browserStream := a.subscribe(browser("/api/events"))
	// Same file, size and timestamp. No request or document change may be
	// required to wake the server and end both idle subscriptions.
	s.rotated = accessToken()
	if err := os.WriteFile(s.access, bytes.Replace(config, []byte(s.bot), []byte(s.rotated), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s.access, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	agentStream.closed()
	browserStream.closed()
	for _, token := range []string{s.bot, s.rotated, s.editor} {
		s.cli(t, token, false, "read", s.base)
		a.read(a.send(a.bearer("/api/events", token), 401))
	}
	if err := os.WriteFile(s.access, config, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s.access, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/api/document", "/api/events"} {
		a.read(a.send(browser(endpoint), 401))
		a.read(a.send(a.bearer(endpoint, s.bot), 401))
	}
	a.read(a.send(a.newRequest("/api/login", login), 401))
	a.request(t, s.bot, params{"op": "reply", "revision": bot.Revision, "instance": bot.Instance, "id": first.Thread.ID, "body": "Too late"}, 401)
	deniedMCP(t, mcp, first.Thread.ID, cursor)
	s.cli(t, s.bot, false, "mcp", s.base, "--as", "bot")
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("revocation allowed a write")
	}
	s.start(t, "127.0.0.1")
	if s.cli(t, s.bot, true, "read", s.base) != s.source {
		t.Fatal("new server did not pick up restored grant")
	}
	s.check(t, true)
}
