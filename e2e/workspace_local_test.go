//go:build linux || darwin

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	localConfig = "doct.workspace.json"
	localPlan   = "plan/notes.md"
	localDesign = "design/notes.md"
	localSource = "# Café\r\nKeep one worker. Use one queue.\r\n"
)

// Decode only the public file and wire contracts, independently of doct.
type localDocument struct {
	Path       string `json:"path"`
	DocumentID string `json:"document_id"`
}

type localManifest struct {
	Version   int             `json:"version"`
	Documents []localDocument `json:"documents"`
	Exclude   []string        `json:"exclude,omitempty"`
	Storage   string          `json:"storage,omitempty"`
}

type localCatalog struct {
	Documents []struct {
		localDocument
		Revision      string
		Threads, Open int
	}
	Matches []struct {
		localDocument
		Revision, Kind, Snippet, Fragment string
		ThreadID                          string `json:"thread_id"`
		MessageID                         string `json:"message_id"`
		Start, End                        int
		Reasons                           []string
	}
	HasMore bool `json:"has_more"`
}

type localReceipt struct {
	response
	Suggestion     suggestion
	Markdown, Kind string
	ThreadID       string `json:"thread_id"`
	MessageID      string `json:"message_id"`
	Start, End     int
}

type localProject struct {
	draft
	plan, design string
}

func (d draft) initLocal(t *testing.T, name, source string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(d.dir, name)), 0700); err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, name, source)
	r := decode[response](t, d.ok(t, "init", name, "--json"))
	if r.DocumentID == "" {
		t.Fatal("init omitted document identity")
	}
	return r.DocumentID
}

func (d draft) configureLocal(t *testing.T, cfg localManifest) {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, localConfig, string(data))
}

func (d draft) absentLocal(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(d.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be absent, got %v", name, err)
		}
	}
}

func localProjectDir(t *testing.T) string {
	t.Helper()
	// The platform temp directory itself can be reached through /var on
	// macOS. Select a real root unless the test deliberately supplies a link.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func newLocalProject(t *testing.T) localProject {
	t.Helper()
	p := localProject{draft: draft{dir: localProjectDir(t)}}
	p.plan = p.initLocal(t, localPlan, localSource)
	p.design = p.initLocal(t, localDesign, localSource)
	p.ok(t, "workspace", ".", "init", localPlan, localDesign)
	return p
}

func (p localProject) receipt(t *testing.T, id, out string) localReceipt {
	t.Helper()
	exclude(t, out, p.dir, ".doct/reviews/")
	r := decode[localReceipt](t, out)
	label := localDesign
	if id == p.plan {
		label = localPlan
	}
	if r.DocumentID != id || r.Path != label || r.Revision == "" {
		t.Fatalf("wrong workspace receipt for %s: %s", label, out)
	}
	return r
}

func (p localProject) doc(t *testing.T, id string, args ...string) localReceipt {
	t.Helper()
	cmd := append([]string{"workspace", ".", "doc", id}, args...)
	return p.receipt(t, id, p.ok(t, append(cmd, "--json")...))
}

func (p localProject) tools(t *testing.T, allow, role string, private ...string) *mcpClient {
	t.Helper()
	args := []string{"workspace", ".", "mcp", "--as", "sam", "--allow", allow}
	if role != "" {
		args = append(args, "--role", role)
	}
	private = append(private, p.dir, ".doct/reviews/")
	in, next := p.streamChecked(t, func(s string) { exclude(t, s, private...) }, args...)
	c := &mcpClient{in: in, next: next}
	c.initialize(t)
	return c
}

func TestWorkspaceLocalExplicitSelection(t *testing.T) {
	d := draft{dir: localProjectDir(t)}
	d.edit(t, "Uninitialized draft")
	name := filepath.Base(path)
	id := d.initLocal(t, localPlan, "[Other](../secret.md)\n")
	other := d.initLocal(t, "secret.md", "PrivateUnlisted")
	original := d.contents(t, localPlan+".doct.json")
	d.reject(t, "workspace", ".", "init", localPlan, name)
	d.reject(t, "workspace", ".", "init", localPlan, localPlan)
	d.absentLocal(t, localConfig, path+".doct.json")
	second := d.initLocal(t, name, "Public draft")
	d.ok(t, "workspace", ".", "init", localPlan, name)
	data := d.contents(t, localConfig)
	cfg := decode[localManifest](t, data)
	if cfg.Version != 1 || len(cfg.Documents) != 2 || !slices.Contains(cfg.Documents, localDocument{localPlan, id}) ||
		!slices.Contains(cfg.Documents, localDocument{name, second}) || len(cfg.Exclude) != 0 || cfg.Storage != "" && cfg.Storage != "adjacent" {
		t.Fatalf("init changed the explicit selection: %s", data)
	}
	d.reject(t, "workspace", ".", "init", "secret.md")
	if d.contents(t, localConfig) != data || d.contents(t, localPlan+".doct.json") != original || d.contents(t, localPlan) != "[Other](../secret.md)\n" {
		t.Fatal("project initialization overwrote an existing file")
	}
	d.initLocal(t, "plan/later.md", "PrivateLater")
	out := d.ok(t, "workspace", ".", "list", "--json")
	exclude(t, out, "secret.md", other, "later.md", d.dir)
	if len(decode[localCatalog](t, out).Documents) != 2 {
		t.Fatal("list did not retain the original selection")
	}
	d.reject(t, "workspace", ".", "doc", other, "read")

	// Explicitly list a live private review and a missing subtree. Neither
	// exclusion may hide the similarly named, eligible draftsmanship file.
	visible := d.initLocal(t, "docs/draftsmanship.md", "Privateer")
	cfg.Documents = append(cfg.Documents, localDocument{"secret.md", other}, localDocument{"docs/Drafts/old.md", "gone"}, localDocument{"docs/draftsmanship.md", visible})
	cfg.Exclude = []string{"SECRET.md", "docs/drafts"}
	d.configureLocal(t, cfg)
	out = d.ok(t, "workspace", ".", "search", "--query", "private", "--json")
	exclude(t, out, other, "secret.md", "PrivateUnlisted", "PrivateLater", "old.md")
	if hits := decode[localCatalog](t, out).Matches; len(hits) != 1 || hits[0].DocumentID != visible || hits[0].Path != "docs/draftsmanship.md" {
		t.Fatalf("wrong exclusions: %s", out)
	}
	d.reject(t, "workspace", ".", "doc", other, "comment", "--quote", "Private", "--body", "not allowed")
	d.reject(t, "workspace", ".", "migrate", other, "--to", "adjacent")
	if len(decode[response](t, d.ok(t, "threads", "secret.md", "--json")).Threads) != 0 {
		t.Fatal("excluded review received an update")
	}

	for _, invalid := range []string{
		`{"version":1,"documents":[{"path":"../secret.md","document_id":"other"}]}`,
		`{"version":1,"version":1,"documents":[{"path":"secret.md","document_id":"other"}]}`,
		`{"version":1,"documents":[{"path":".hidden.md","document_id":"other"}]}`,
		`{"version":1,"documents":[{"path":"plan/notes.md","document_id":"a"},{"path":"PLAN/Notes.md","document_id":"b"}]}`,
		`{"version":1,"documents":[{"path":"secret.md","document_id":"other"}],"role":"editor"}`,
	} {
		d.writeFixture(t, localConfig, invalid)
		d.reject(t, "workspace", ".", "list", "--json")
		if d.contents(t, localConfig) != invalid {
			t.Fatal("rewrote invalid project settings")
		}
	}
	// A broken project must never turn a single-file command into a project
	// command, including when the command keeps the file open for a client.
	if d.ok(t, "read", path) != "Public draft" || d.ok(t, "read", d.serve(t)) != "Public draft" {
		t.Fatal("single-file read changed under invalid project settings")
	}
	if got := decode[localReceipt](t, d.mcp(t, "sam", "").call(t, "read", params{})); got.Markdown != "Public draft" {
		t.Fatalf("single-file MCP adopted the project: %+v", got)
	}
}

func TestWorkspaceLocalCurrentResults(t *testing.T) {
	p := newLocalProject(t)
	first := p.doc(t, p.design, "comment", "--quote", "worker", "--body", "PriorSecret")
	id, mid := first.Thread.ID, first.Thread.Messages[0].ID
	// Two independently named reviews can carry the same discussion IDs.
	// Copy a version 1 discussion before any managed changes bind its history.
	p.writeFixture(t, localPlan+".doct.json", strings.Replace(p.contents(t, localDesign+".doct.json"), p.design, p.plan, 1))
	p.doc(t, p.design, "edit", mid, "--guard", first.Thread.control(t, mid).Guard, "--body", "@sam check routing with @sam")
	p.doc(t, p.design, "assign", id, "--to", "sam")
	plan := p.doc(t, p.plan, "thread", id).Thread
	p.doc(t, p.plan, "delete", mid, "--guard", plan.control(t, mid).Guard)
	ask := p.doc(t, p.plan, "request", id, "--to", "sam", "--body", "Confirm routing?").Thread.Messages[1]
	extra := p.doc(t, p.design, "highlight", "--quote", "queue").Thread
	p.doc(t, p.design, "unhighlight", extra.ID, "--guard", extra.control(t, extra.ID).Guard)
	closed := p.doc(t, p.design, "highlight", "--quote", "Café").Thread
	p.doc(t, p.design, "resolve", closed.ID)
	hidden := p.doc(t, p.design, "comment", "--quote", "Keep", "--body", "HiddenSecret @sam").Thread
	p.doc(t, p.design, "delete-thread", hidden.ID, "--guard", hidden.control(t, hidden.ID).Guard)
	before := p.contents(t, localDesign+".doct.json")
	contains(t, before, "PriorSecret", "HiddenSecret")
	reader := p.tools(t, p.plan+","+p.design, "", "PriorSecret", "HiddenSecret")
	for _, out := range []string{p.ok(t, "workspace", ".", "list", "--json"), reader.call(t, "tree", params{})} {
		docs := decode[localCatalog](t, out).Documents
		if len(docs) != 2 || docs[0].localDocument != (localDocument{localDesign, p.design}) || docs[0].Revision != first.Revision ||
			docs[0].Threads != 3 || docs[0].Open != 2 || docs[1].localDocument != (localDocument{localPlan, p.plan}) || docs[1].Threads != 1 || docs[1].Open != 1 {
			t.Fatalf("wrong tree order or counts: %s", out)
		}
	}
	for _, out := range []string{p.ok(t, "workspace", ".", "inbox", "--as", "sam", "--json"), reader.call(t, "workspace_inbox", params{})} {
		rows := decode[localCatalog](t, out).Matches
		if len(rows) != 2 || rows[0].DocumentID != p.design || rows[1].DocumentID != p.plan || rows[0].ThreadID != id || rows[1].ThreadID != id ||
			len(rows[0].Reasons) != 2 || !slices.Contains(rows[0].Reasons, "assignment") || !slices.Contains(rows[0].Reasons, "mention") || !slices.Equal(rows[1].Reasons, []string{"request"}) {
			t.Fatalf("conflated attention across documents: %s", out)
		}
	}
	if len(p.doc(t, p.plan, "inbox", "--as", "sam").Threads) != 0 {
		t.Fatal("workspace request changed the single-review inbox")
	}
	for _, out := range []string{
		p.ok(t, "workspace", ".", "search", "--query", "ROUTING", "--author", "Alex", "--assignee", "sam", "--status", "open", "--json"),
		reader.call(t, "workspace_search", params{"query": "routing", "author": "Alex", "assignee": "sam", "status": "open"}),
	} {
		rows := decode[localCatalog](t, out).Matches
		if len(rows) != 1 || rows[0].DocumentID != p.design || rows[0].ThreadID != id || rows[0].MessageID != mid || rows[0].Kind != "message" {
			t.Fatalf("incorrect filtered message: %s", out)
		}
	}
	if got := decode[localCatalog](t, reader.call(t, "workspace_search", params{"query": "secret"})); len(got.Matches) != 0 {
		t.Fatal("found a retained or withdrawn body")
	}
	if p.contents(t, localDesign+".doct.json") != before {
		t.Fatal("queries rewrote the review")
	}
	p.doc(t, p.plan, "complete", ask.ID, "--author", "sam", "--body", "Verified", "--revision", first.Revision)
	p.doc(t, p.design, "resolve", id)
	if rows := decode[localCatalog](t, reader.call(t, "workspace_inbox", params{})).Matches; len(rows) != 0 {
		t.Fatalf("reader retained answered or resolved work: %+v", rows)
	}

	// Advance the CLI's page in the same, already-running MCP client.
	p.writeFixture(t, localDesign, strings.Repeat("é hit ", 200))
	p.writeFixture(t, localPlan, "é HIT")
	page := decode[localCatalog](t, p.ok(t, "workspace", ".", "search", "--query", "hit", "--json"))
	if !page.HasMore || len(page.Matches) != 200 {
		t.Fatalf("bad search page: %d rows, more=%t", len(page.Matches), page.HasMore)
	}
	for i, row := range page.Matches {
		start := i*len("é hit ") + len("é ")
		if row.DocumentID != p.design || row.Start != start || row.End != start+3 || row.Kind != "passage" {
			t.Fatalf("wrong UTF-8 hit %d: %+v", i, row)
		}
	}
	last := decode[localCatalog](t, reader.call(t, "workspace_search", params{"query": "hit", "offset": len(page.Matches)}))
	if last.HasMore || len(last.Matches) != 1 || last.Matches[0].DocumentID != p.plan || last.Matches[0].Start != len("é ") {
		t.Fatalf("bad continuation across reviews: %+v", last)
	}
}
