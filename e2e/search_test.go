package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

// Read the public wire format, independent of the CLI and MCP implementation.
type searchResult struct {
	Path, Revision string
	DocumentID     string `json:"document_id"`
	Source         []struct {
		Start, End int
		Snippet    string
	}
	Threads []struct {
		thread
		Quote, Assignee, Snippet string
	}
}

func searchOutput(t *testing.T, out string) searchResult {
	t.Helper()
	exclude(t, out, `"unread":`, `"drafts":`, `"settings":`, `"controls":`, `"trash":`, `"actor":`, `"comment_html":`)
	r := decode[searchResult](t, out)
	if r.Path == "" || r.Revision == "" || r.Source == nil || r.Threads == nil {
		t.Fatalf("incomplete search result: %s", out)
	}
	return r
}

func TestSearchSourceBeforeReview(t *testing.T) {
	const first = "# Café\r\n**Key**\r\n"
	d := newDraft(t, first+"# Café\r\n**Key**\x1b[2J")
	base := d.serve(t)
	reader := d.mcp(t, "reader", "")
	rev := d.json(t, "read", "--json", path).Revision
	outline := decode[struct{ Sections []section }](t, reader.call(t, "outline", params{}))
	if s := outline.Sections; len(s) != 2 || s[0].ID == s[1].ID || s[1].Start != len(first) {
		t.Fatalf("indistinct MCP headings: %+v", s)
	}
	for _, out := range []string{
		d.ok(t, "search", path, "--query", "**KEY**", "--json"),
		d.ok(t, "search", base, "--query=**KEY**", "--json"),
		reader.call(t, "search", params{"query": "**KEY**"}),
	} {
		r := searchOutput(t, out)
		if r.Revision != rev || r.DocumentID != "" || len(r.Source) != 2 || len(r.Threads) != 0 {
			t.Fatalf("unexpected source matches: %s", out)
		}
		for i, match := range []string{"**Key**", "**Key**"} {
			hit := r.Source[i]
			start := strings.Index(d.source, match)
			if hit.Start != start || hit.End != start+len(match) || !strings.Contains(hit.Snippet, match) {
				t.Fatalf("wrong source bytes for %q: %+v", match, hit)
			}
		}
	}
	human := d.ok(t, "search", path, "--query", "key")
	contains(t, human, "**Key**", "**Key**", `\x1b`)
	exclude(t, human, "\x1b", "\r")
	for _, query := range []string{"", " Key", "Cafe\u0301"} {
		r := searchOutput(t, d.ok(t, "search", path, "--query", query, "--json"))
		if len(r.Source)+len(r.Threads) != 0 {
			t.Fatalf("query %q matched: %+v", query, r)
		}
	}
	other := newDraft(t, "private")
	for _, args := range []params{
		{"path": filepath.Join(other.dir, path)}, {"path": base}, {"unread": true}, {"role": "editor"},
		{"status": "all"}, {"assignee": "@Jo"}, {"author": " "}, {"author": ""}, {"query": nil},
	} {
		reader.denied(t, "search", args)
	}
	d.check(t, false)
}

func TestSearchDiscussionRefresh(t *testing.T) {
	d := newDraft(t, "# Policy\nCheck the queue.\n")
	base := d.serve(t)
	reader := d.mcp(t, "sam", "reader")
	add := func(assignee, body string) thread {
		t.Helper()
		id := d.json(t, "comment", path, "--author", "Kim", "--quote", "queue", "--body", body, "--json").Thread.ID
		d.ok(t, "assign", path, id, "--to", assignee)
		return d.json(t, "reply", path, id, "--author", "Jo", "--body", "**Check** `limit` superseded", "--json").Thread
	}
	want := add("sam", "withdrawn")
	other := add("Sam", "hidden")
	closed := add("sam", "resolved")
	d.ok(t, "resolve", path, closed.ID)
	before := d.contents(t, path+".doct.json")
	if decode[struct{ Version int }](t, before).Version != 1 {
		t.Fatal("expected legacy review")
	}
	for _, out := range []string{
		d.ok(t, "search", path, "--query", "CHECK", "--author", "Jo", "--assignee", "sam", "--status", "open", "--json"),
		d.ok(t, "search", base, "--query", "CHECK", "--author", "Kim", "--assignee", "sam", "--status", "open", "--json"),
		reader.call(t, "search", params{"query": "CHECK", "author": "Jo", "assignee": "sam", "status": "open"}),
	} {
		r := searchOutput(t, out)
		if len(r.Source) != 0 || len(r.Threads) != 1 || r.Threads[0].ID != want.ID || r.Threads[0].Assignee != "sam" ||
			r.Threads[0].Location.State != "attached" || len(r.Threads[0].Messages) != 1 || r.Threads[0].Messages[0] != want.Messages[1] {
			t.Fatalf("wrong discussion or matching message: %s", out)
		}
	}
	if r := searchOutput(t, d.ok(t, "search", path, "--assignee", "sam", "--status", "resolved", "--json")); len(r.Threads) != 1 || r.Threads[0].ID != closed.ID {
		t.Fatalf("filter without a query: %+v", r)
	}
	if r := searchOutput(t, reader.call(t, "search", params{"query": "", "author": "jo"})); len(r.Threads) != 0 {
		t.Fatalf("author was case folded: %+v", r)
	}
	if r := decode[response](t, reader.call(t, "inbox", params{})); len(r.Threads) != 1 || r.Threads[0].ID != want.ID {
		t.Fatal("search changed the reader's inbox identity")
	}
	if before != d.contents(t, path+".doct.json") {
		t.Fatal("search changed a legacy review")
	}

	const current = "**Current** `limit` <script>bad()</script>\x1b[2J"
	opener, reply := want.Messages[0].ID, want.Messages[1].ID
	d.ok(t, "edit", path, reply, "--guard", want.control(t, reply).Guard, "--body", current)
	d.ok(t, "delete", base, opener, "--guard", want.control(t, opener).Guard)
	d.ok(t, "delete-thread", path, other.ID, "--guard", other.control(t, other.ID).Guard)
	d.edit(t, "# Policy\nNo more tasks.\n")
	before = d.contents(t, path+".doct.json")
	contains(t, before, "withdrawn", "superseded", "hidden")
	for _, query := range []string{"withdrawn", "superseded", "hidden"} {
		r := searchOutput(t, reader.call(t, "search", params{"query": query, "status": "open"}))
		if len(r.Threads) != 0 {
			t.Fatalf("retained %q surfaced in MCP results", query)
		}
	}
	for _, out := range []string{
		d.ok(t, "search", base, "--query", "current", "--json"),
		reader.call(t, "search", params{"query": "current"}),
	} {
		exclude(t, out, "withdrawn", "superseded", "hidden")
		r := searchOutput(t, out)
		if len(r.Threads) != 1 || r.Threads[0].ID != want.ID || r.Threads[0].Quote != "queue" || len(r.Threads[0].Messages) != 1 {
			t.Fatalf("missing detached discussion: %s", out)
		}
		r.Threads[0].unplaced(t, "detached")
		if m := r.Threads[0].Messages[0]; m.ID != reply || m.Body != current || m.EditedAt.IsZero() || m.Author != "Jo" {
			t.Fatalf("lost edited Markdown or identity: %+v", m)
		}
	}
	human := d.ok(t, "search", path, "--query", "current")
	contains(t, human, "detached", want.ID, reply, "**Current**")
	exclude(t, human, "\x1b", "withdrawn", "superseded", "hidden")
	all := searchOutput(t, d.ok(t, "search", path, "--json"))
	if len(all.Threads) != 2 || all.Threads[0].ID != want.ID || all.Threads[1].ID != closed.ID || before != d.contents(t, path+".doct.json") {
		t.Fatal("search lost visible review order or modified history")
	}
	d.check(t, true)
}

func TestSearchProtectedReader(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	s.edit(t, "# Decision\nShip it now.\n")
	initial := s.json(t, "comment", path, "--quote", "Ship", "--body", "Ready?", "--author", "Jo", "--json")
	s.start(t, "127.0.0.1")
	reader := s.mcp(t, "bot", "reader")
	for version := 1; version <= 2; version++ {
		if version == 2 {
			s.cli(t, s.commenter, true, "reply", s.base, initial.Thread.ID, "--body", "**Ready** now.")
		}
		before := s.contents(t, path+".doct.json")
		if decode[struct{ Version int }](t, before).Version != version {
			t.Fatalf("expected review version %d", version)
		}
		s.cli(t, accessToken(), false, "search", s.base, "--query", "ready", "--json")
		remote := s.cli(t, s.reader, true, "search", s.base, "--query", "ready", "--author", "Jo", "--json")
		local := reader.call(t, "search", params{"query": "ready", "author": "Jo"})
		for _, out := range []string{remote, local} {
			exclude(t, out, `"owner`, `"guard"`)
			r := searchOutput(t, out)
			if r.DocumentID != initial.DocumentID || r.Revision != initial.Revision || len(r.Threads) != 1 || r.Threads[0].ID != initial.Thread.ID || len(r.Threads[0].Messages) != version {
				t.Fatalf("reader failed to inspect version %d", version)
			}
		}
		outline := decode[struct{ Sections []section }](t, reader.call(t, "outline", params{}))
		if len(outline.Sections) != 1 || outline.Sections[0].Heading != "Decision" || before != s.contents(t, path+".doct.json") {
			t.Fatal("reader lost the outline or changed the review")
		}
	}
	s.check(t, true)
}
