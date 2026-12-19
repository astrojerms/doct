package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type remoteCatalog struct {
	Documents []struct {
		DocumentID     string `json:"document_id"`
		Path, Revision string
		Threads, Open  int
		Actor          struct {
			Name, Role  string
			Agent       bool
			SourceWrite bool `json:"source_write"`
		}
	}
	Matches []struct {
		DocumentID     string `json:"document_id"`
		ThreadID       string `json:"thread_id"`
		Path, Revision string
		Reasons        []string
		Start, End     int
		Kind, Fragment string
	}
	HasMore bool `json:"has_more"`
}

func TestWorkspaceRemoteToolAuthority(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	for _, flags := range [][]string{
		nil, {"--allow", ""}, {"--allow", "*"}, {"--allow", "alpha,alpha"}, {"--allow", "no_grant"},
		{"--allow", "alpha", "--role", "editor"},
	} {
		w.refuse(t, w.bot, append([]string{"mcp", "--as", "bot"}, flags...)...)
	}
	w.refuse(t, w.editor, "mcp", "--as", "Sam", "--allow", remoteScope)
	w.refuse(t, w.bot, "mcp", "--as", "Sam", "--allow", remoteScope)
	w.refuse(t, "", "mcp", "--as", "bot", "--allow", remoteScope)
	w.refuse(t, w.bot, "inbox", "--as", "Sam", "--json")
	w.refuse(t, w.bot, "doc", "no_grant", "changes", "--json")
	w.refuse(t, w.writer, "doc", "bravo", "read", "--json")
	w.refuse(t, w.reader, "doc", "alpha", "reply", w.topic, "--body", "Not allowed")
	for _, id := range []string{"alpha", "bravo"} {
		w.refuse(t, w.bot, "doc", id, "suggest", w.topic, "--with", "speaker")
	}
	// A credential alone grants D but not E. Launching with A,B,C must
	// additionally remove D, even from discovery, paging and inbox reasons.
	full := w.cli(t, w.bot, true, "workspace", w.base, "list", "--json")
	contains(t, full, "extra_grant", "unlaunched/notes.md")
	exclude(t, full, "no_grant", "restricted/", "GrantPrivate")
	all := strings.Split(remoteScope, ",")
	before := w.contents(t, remoteReview("charlie"))
	for _, role := range []string{"", "commenter", "proposer"} {
		c := w.tools(t, role)
		ids := workspaceToolIDs(t, c)
		for _, name := range []string{"tree", "workspace_search", "workspace_inbox", "link", "follow", "read", "artifacts", "questions", "changes"} {
			if _, ok := ids[name]; !ok {
				t.Fatalf("missing tool %s", name)
			}
		}
		for name, offered := range ids {
			want := all
			switch name {
			case "tree", "workspace_search", "workspace_inbox":
				continue
			case "comment", "reply", "address", "approve", "complete":
				want = all[1:]
			case "suggest":
				want = all[2:]
			case "read", "artifacts", "questions", "section", "outline", "threads", "thread", "link", "follow", "search", "summary", "notifications", "inbox", "changes":
			default:
				t.Fatalf("unexpected HTTPS agent tool %s", name)
			}
			if !slices.Equal(offered, want) {
				t.Fatalf("%s scope: got %v want %v", name, offered, want)
			}
		}
		if (ids["reply"] != nil) != (role != "") || (ids["suggest"] != nil) != (role == "proposer") ||
			!slices.Equal(ids["address"], ids["reply"]) {
			t.Fatalf("discovery ignored launch ceiling %q", role)
		}
		tree := decode[remoteCatalog](t, c.call(t, "tree", params{}))
		if len(tree.Documents) != 3 {
			t.Fatal("wrong scoped tree")
		}
		for i, doc := range tree.Documents {
			want := []string{"reader", "commenter", "proposer"}[i]
			if role == "" {
				want = "reader"
			} else if role == "commenter" && i == 2 {
				want = role
			}
			if doc.DocumentID != all[i] || doc.Path != remotePaths[all[i]] || doc.Revision != w.revision || doc.Threads != 1 || doc.Open != 1 ||
				doc.Actor.Name != "bot" || !doc.Actor.Agent || doc.Actor.Role != want || doc.Actor.SourceWrite {
				t.Fatalf("wrong effective authority or metadata for %s at ceiling %q", all[i], role)
			}
		}
		questions := c.call(t, "questions", params{"document_id": "alpha"})
		contains(t, questions, `"document_id":"alpha"`, remotePaths["alpha"], w.revision, `"question_scan":"complete"`)
		exclude(t, questions, `"instance":`, `"markdown":`, remotePaths["bravo"])
		if role != "proposer" {
			c.denied(t, "suggest", params{"document_id": "charlie", "id": w.topic, "replacement": "speaker"})
		}
		if role == "" {
			c.denied(t, "reply", params{"document_id": "charlie", "id": w.topic, "body": "Not allowed"})
			c.denied(t, "address", addressArgs(t, c, "charlie", w.topic))
		}
	}
	c := w.tools(t, "proposer")
	for _, args := range []params{
		{}, {"document_id": "char"}, {"document_id": "c/notes.md"}, {"document_id": "no_grant"}, {"document_id": "extra_grant"},
		{"document_id": "alpha", "path": "c/notes.md"}, {"document_id": "alpha", "url": w.base}, {"document_id": "alpha", "role": "editor"},
	} {
		c.denied(t, "read", args)
		c.denied(t, "artifacts", args)
		c.denied(t, "questions", args)
	}
	c.denied(t, "tree", params{"allow": []string{"extra_grant"}})
	c.denied(t, "workspace_inbox", params{"as": "Sam"})
	c.denied(t, "reply", params{"document_id": "alpha", "id": w.topic, "body": "Not a commenter"})
	// Address follows reply: refused on a reader grant even with a fresh guard.
	c.denied(t, "address", addressArgs(t, c, "alpha", w.topic))
	forged := addressArgs(t, c, "charlie", w.topic)
	forged["author"] = "Jo"
	c.denied(t, "address", forged)
	c.denied(t, "reply", params{"document_id": "charlie", "id": w.topic, "body": "Not Jo", "author": "Jo"})
	c.denied(t, "suggest", params{"document_id": "bravo", "id": w.topic, "replacement": "speaker"})
	c.denied(t, "resolve", params{"document_id": "charlie", "id": w.topic})
	c.denied(t, "assign", params{"document_id": "charlie", "id": w.topic, "assignee": "bot"})
	c.denied(t, "purge", params{"document_id": "charlie", "id": w.topic})
	if before != w.contents(t, remoteReview("charlie")) {
		t.Fatal("denied tool changed the review")
	}
}

// addressArgs inspects the thread afresh so a denial is about authority,
// not a missing or stale guard.
func addressArgs(t *testing.T, c *mcpClient, doc, id string) params {
	t.Helper()
	r := decode[response](t, c.call(t, "thread", params{"document_id": doc, "id": id}))
	return params{
		"document_id": doc, "id": id, "message": r.Thread.Messages[0].ID, "body": "Addressed elsewhere.",
		"revision": r.Revision, "guard": r.Thread.control(t, id).Guard,
	}
}

func TestWorkspaceAddressIdentity(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	t.Setenv("DOCT_AUTHOR", "display-only")
	for _, tc := range []struct {
		token, name string
		agent       bool
	}{
		{w.writer, "Jo", false},
		{w.bot, "bot", true},
	} {
		current := decode[struct {
			response
			Actor map[string]any
		}](t, w.doc(t, tc.token, "charlie", "thread", w.topic))
		if len(current.Actor) != 2 || current.Actor["name"] != tc.name || current.Actor["agent"] != tc.agent {
			t.Fatalf("incorrect authenticated thread identity for %s", tc.name)
		}
		report := []string{"address", w.topic, "--message", current.Thread.Messages[0].ID, "--body", "Checked.",
			"--revision", current.Revision, "--guard", current.Thread.control(t, w.topic).Guard}
		before := w.contents(t, remoteReview("charlie"))
		w.refuse(t, tc.token, append(append([]string{"doc", "charlie"}, report...), "--author", "other", "--json")...)
		if before != w.contents(t, remoteReview("charlie")) {
			t.Fatal("mismatched address author changed the review")
		}
		if tc.agent {
			report = append(report, "--author", tc.name)
		}
		got := decode[response](t, w.doc(t, tc.token, "charlie", report...)).Thread.Messages
		if len(got) != len(current.Thread.Messages)+1 || got[len(got)-1].Author != tc.name || got[len(got)-1].Agent != tc.agent {
			t.Fatalf("wrong authenticated address attribution for %s", tc.name)
		}
	}
}

func TestWorkspaceRemoteHandoff(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	// Leave a real private predecessor in the current project sidecar.
	old := decode[response](t, w.cli(t, w.commenter, true, "workspace", w.base, "doc", "bravo", "reply", w.topic, "--body", "RetiredPrivate @bot", "--json")).Thread
	mid := old.Messages[1].ID
	w.doc(t, w.commenter, "bravo", "edit", mid, "--guard", old.control(t, mid).Guard, "--body", "Corrected")
	contains(t, w.contents(t, remoteReview("bravo")), "RetiredPrivate")
	w.doc(t, w.editor, "alpha", "assign", w.topic, "--to", "bot")
	asked := decode[response](t, w.doc(t, w.editor, "charlie", "request", w.topic, "--to", "bot", "--body", "Who writes?", "--author", "Jo"))
	q := asked.Thread.Messages[1]
	if q.Author != "Sam" || q.Request == nil || q.Request.To != "bot" || q.Request.Revision != w.revision || asked.Instance == "" {
		t.Fatal("request lost its protected identity or revision")
	}
	c := w.tools(t, "proposer")
	private := decode[remoteCatalog](t, c.call(t, "workspace_search", params{"query": "RetiredPrivate"}))
	if len(private.Matches) != 0 || private.HasMore {
		t.Fatal("retained message history contributed a search result")
	}
	inbox := decode[remoteCatalog](t, c.call(t, "workspace_inbox", params{})).Matches
	if len(inbox) != 2 || inbox[0].DocumentID != "alpha" || inbox[1].DocumentID != "charlie" || inbox[0].ThreadID != w.topic || inbox[1].ThreadID != w.topic ||
		len(inbox[0].Reasons) != 2 || !slices.Contains(inbox[0].Reasons, "assignment") || !slices.Contains(inbox[0].Reasons, "mention") || !slices.Equal(inbox[1].Reasons, []string{"request"}) {
		t.Fatal("wrong inbox identity, grouping or request visibility")
	}
	search := decode[remoteCatalog](t, c.call(t, "workspace_search", params{"query": "OwNeR"}))
	start := strings.LastIndex(w.source, remoteQuote)
	end := start + len(remoteQuote)
	if search.HasMore || len(search.Matches) != 9 {
		t.Fatal("expected two passages and one quote per permitted review only")
	}
	hit := search.Matches[7]
	if hit.DocumentID != "charlie" || hit.Kind != "passage" || hit.Start != start || hit.End != end || hit.Revision != w.revision || hit.Path != remotePaths["charlie"] {
		t.Fatal("wrong occurrence or byte coordinates after multibyte text")
	}
	link := decode[response](t, c.call(t, "link", params{"document_id": "charlie", "revision": hit.Revision, "start": start, "end": end})).Link
	if link != hit.Fragment || !strings.HasPrefix(link, "#passage?") {
		t.Fatal("search and link disagree on the exact passage")
	}
	exclude(t, link, remoteQuote, "notes.md", w.base)
	follow := decode[struct{ Start, End int }](t, w.doc(t, w.editor, "charlie", "follow", link))
	if follow.Start != start || follow.End != end {
		t.Fatal("CLI followed the wrong occurrence")
	}
	w.refuse(t, w.editor, "doc", "bravo", "follow", link, "--json")
	msg := decode[response](t, w.doc(t, w.editor, "charlie", "link", q.ID)).Link
	checkMessageLink(t, msg, "", "charlie", w.topic, q.ID)
	target := decode[struct {
		ThreadID  string `json:"thread_id"`
		MessageID string `json:"message_id"`
	}](t, c.call(t, "follow", params{"document_id": "charlie", "fragment": msg}))
	if target.ThreadID != w.topic || target.MessageID != q.ID {
		t.Fatal("MCP did not resolve the CLI message link")
	}
	c.denied(t, "follow", params{"document_id": "alpha", "fragment": msg})
	alpha := w.contents(t, remoteReview("alpha"))
	bravo := w.contents(t, remoteReview("bravo"))
	answer := decode[response](t, c.call(t, "complete", params{"document_id": "charlie", "id": q.ID, "revision": w.revision, "body": "The queue owner"}))
	m := answer.Thread.Messages[2]
	if answer.DocumentID != "charlie" || answer.Instance == "" || answer.Instance == asked.Instance || !m.Agent || m.Author != "bot" || m.Response == nil || m.Response.RequestID != q.ID {
		t.Fatal("wrong completion or verified agent identity")
	}
	if now := decode[remoteCatalog](t, c.call(t, "workspace_inbox", params{})).Matches; len(now) != 1 || now[0].DocumentID != "alpha" {
		t.Fatal("answered request still counted as pending work")
	}
	p := decode[proposal](t, c.call(t, "suggest", params{"document_id": "charlie", "id": w.topic, "replacement": "queue manager", "revision": w.revision, "guard": answer.Thread.control(t, w.topic).Guard}))
	if !p.Suggestion.Agent || p.Suggestion.Author != "bot" || p.Suggestion.Anchor.Start != start || p.Suggestion.Status != "pending" {
		t.Fatal("proposal was not bound to the inspected occurrence")
	}
	inspect := func() string {
		got := decode[struct{ Thread agentThread }](t, w.doc(t, w.writer, "charlie", "thread", w.topic)).Thread
		if len(got.Suggestions) != 1 || got.Suggestions[0] != p.Suggestion || got.Messages[2].ID != m.ID {
			t.Fatal("human did not receive the agent's exact evidence and proposal")
		}
		return got.control(t, w.topic).Guard
	}
	stale := inspect()
	w.doc(t, w.commenter, "charlie", "reply", w.topic, "--body", "Inspect again")
	guard := inspect()
	before := w.contents(t, remoteReview("charlie"))
	pid := p.Suggestion.ID
	for _, op := range []string{"reject", "accept"} {
		c.denied(t, op, params{"document_id": "charlie", "id": pid, "guard": guard, "revision": w.revision})
		w.refuse(t, w.bot, "doc", "charlie", op, pid, "--revision", w.revision, "--guard", guard)
	}
	w.refuse(t, w.editor, "doc", "charlie", "accept", pid, "--revision", w.revision, "--guard", guard)
	w.refuse(t, w.writer, "doc", "charlie", "accept", pid, "--revision", w.revision, "--guard", stale)
	w.refuse(t, w.writer, "doc", "charlie", "accept", pid, "--revision", w.revision)
	if before != w.contents(t, remoteReview("charlie")) || w.contents(t, remotePaths["charlie"]) != w.source {
		t.Fatal("unauthorized or stale decision committed")
	}
	accepted := decode[proposal](t, w.doc(t, w.writer, "charlie", "accept", pid, "--revision", w.revision, "--guard", guard))
	want := w.source[:start] + "queue manager" + w.source[end:]
	p.Suggestion.Status, p.Suggestion.AppliedRevision = "accepted", appliedRevision(want)
	if accepted.Suggestion != p.Suggestion || w.contents(t, remotePaths["charlie"]) != want {
		t.Fatal("wrong acceptance or changed unrelated source bytes")
	}
	c.denied(t, "follow", params{"document_id": "charlie", "fragment": link})
	w.refuse(t, w.editor, "doc", "charlie", "follow", link, "--json")
	if got := decode[struct{ Markdown string }](t, c.call(t, "read", params{"document_id": "charlie"})); got.Markdown != want {
		t.Fatal("MCP missed human acceptance")
	}
	if alpha != w.contents(t, remoteReview("alpha")) || bravo != w.contents(t, remoteReview("bravo")) || w.contents(t, remotePaths["alpha"]) != w.source || w.contents(t, remotePaths["bravo"]) != w.source {
		t.Fatal("handoff changed another review with matching IDs")
	}
	for _, id := range strings.Split(remoteScope, ",") {
		w.noSecrets(t, w.contents(t, remoteReview(id)))
		if _, err := os.Lstat(filepath.Join(w.dir, remotePaths[id]+".doct.json")); !os.IsNotExist(err) {
			t.Fatal("project write created an adjacent review")
		}
	}
	if entries, err := os.ReadDir(w.clientDir); err != nil || len(entries) != 0 {
		t.Fatal("remote clients wrote files locally")
	}
}

func TestWorkspaceRemoteCursors(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	c := w.tools(t, "proposer")
	base := decode[delta](t, w.doc(t, w.editor, "bravo", "changes"))
	if base.Cursor == "" || len(base.Threads) != 1 || base.Threads[0].ID != w.topic {
		t.Fatal("missing initial discussion")
	}
	for _, op := range []string{"changes", "watch"} {
		w.refuse(t, w.bot, "doc", "charlie", op, "--since", base.Cursor, "--json")
	}
	c.denied(t, "changes", params{"document_id": "charlie", "since": base.Cursor})
	w.doc(t, w.editor, "bravo", "reply", w.topic, "--body", "Before subscription", "--author", strings.Repeat("b", 4097))
	_, next := w.agentStream(t, w.bot, "workspace", w.base, "doc", "bravo", "watch", "--since", base.Cursor, "--json")
	change := func(body string) delta {
		t.Helper()
		line := next()
		w.limited(t, line)
		exclude(t, line, "CharlieNote", "Other review")
		got := decode[struct {
			delta
			DocumentID string `json:"document_id"`
			Path       string
		}](t, line)
		if got.DocumentID != "bravo" || got.Path != remotePaths["bravo"] || got.Revision != w.revision || got.Cursor == "" || len(got.Sections) != 0 || len(got.Threads) != 1 || got.Threads[0].ID != w.topic {
			t.Fatal("watch emitted the wrong document or an unrelated change")
		}
		messages := got.Threads[0].Messages
		if messages[len(messages)-1].Body != body {
			t.Fatal("missing or replayed discussion change")
		}
		return got.delta
	}
	if first := change("Before subscription"); first.Threads[0].Messages[1].Author != "Sam" {
		t.Fatal("protected reply used display author instead of verified user")
	}
	w.doc(t, w.editor, "charlie", "reply", w.topic, "--body", "Other review")
	reply := decode[response](t, c.call(t, "reply", params{"document_id": "bravo", "id": w.topic, "body": "After subscription"}))
	got := change("After subscription")
	if got.Threads[0].Messages[2].ID != reply.Thread.Messages[2].ID || !got.Threads[0].Messages[2].Agent {
		t.Fatal("CLI watch saw a different reply from MCP")
	}
	unchanged := decode[delta](t, c.call(t, "changes", params{"document_id": "bravo", "since": got.Cursor}))
	if len(unchanged.Threads)+len(unchanged.RemovedThreads)+len(unchanged.Sections)+len(unchanged.RemovedSections) != 0 {
		t.Fatal("MCP replayed a consumed change")
	}
	// An atomic editor save keeps the binding, not the old coordinates.
	file := filepath.Join(w.dir, remotePaths["bravo"])
	remoteWrite(t, file+".new", w.source+"Same words, new revision.\n")
	if err := os.Rename(file+".new", file); err != nil {
		t.Fatal(err)
	}
	saved := decode[response](t, c.call(t, "read", params{"document_id": "bravo"}))
	if saved.DocumentID != "bravo" || saved.Revision == "" || saved.Revision == w.revision {
		t.Fatal("MCP did not see the replacement source")
	}
	before := w.contents(t, remoteReview("bravo"))
	w.refuse(t, w.editor, "doc", "bravo", "resolve", w.topic, "--revision", w.revision)
	c.denied(t, "reply", params{"document_id": "bravo", "id": w.topic, "body": "Stale", "revision": w.revision})
	if w.contents(t, remoteReview("bravo")) != before {
		t.Fatal("workspace clients refreshed stale preconditions")
	}
}
