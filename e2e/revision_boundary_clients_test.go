//go:build linux || darwin

package e2e

import (
	"bufio"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRevisionBoundaryWorkspace(t *testing.T) {
	isolatePresentation(t)
	p := newLocalProject(t)
	const earlier = "Earlier plan\n" + localSource
	p.writeFixture(t, localPlan, earlier)
	p.ok(t, "checkpoint", localPlan)
	p.writeFixture(t, localPlan, localSource)
	before := decode[revisionList](t, p.ok(t, "history", localPlan, "--json"))
	old := before.Entries[0]
	private := []string{before.Directory, old.ID, "Earlier plan"}
	preview := decode[restoreResult](t, p.ok(t, "restore", localPlan, old.ID, "--json"))
	confirm := []string{"restore", localPlan, old.ID, "--confirm", preview.Guard}
	p.setStorage(t, "project")
	p.move(t, p.plan, localPlan, "project")
	p.move(t, p.design, localDesign, "project")
	contains(t, p.reject(t, "checkpoint", localPlan), "project")
	exclude(t, p.reject(t, "history", localPlan), private...)
	exclude(t, p.reject(t, confirm...), private...)
	p.absentLocal(t, localPlan+".doct.json")
	if p.contents(t, localPlan) != localSource {
		t.Fatal("source edited through a project review")
	}
	discussion := p.doc(t, p.plan, "comment", "--quote", "worker", "--body", "Keep this discussion").Thread
	search := p.ok(t, "workspace", ".", "search", "--query", "Earlier", "--json")
	exclude(t, search, private...)
	if len(decode[localCatalog](t, search).Matches) != 0 {
		t.Fatal("workspace search included a private checkpoint")
	}
	p.setStorage(t, "adjacent")
	p.move(t, p.plan, localPlan, "adjacent")
	p.move(t, p.design, localDesign, "adjacent")
	if !reflect.DeepEqual(decode[revisionList](t, p.ok(t, "history", localPlan, "--json")), before) {
		t.Fatal("moving a review changed its history")
	}
	for _, op := range []string{"history", "checkpoint", "edit"} {
		p.reject(t, "workspace", ".", "doc", p.plan, op)
	}
	p.reject(t, "workspace", ".", "doc", p.plan, "restore", old.ID, "--confirm", preview.Guard)
	plan := p.tools(t, p.plan, "editor", before.Directory, old.ID)
	design := p.tools(t, p.design, "", private...)
	plan.denied(t, "history", params{"document_id": p.plan})
	plan.denied(t, "restore", params{"document_id": p.plan, "id": old.ID, "confirm": preview.Guard})
	read := func(c *mcpClient, id string) localReceipt {
		t.Helper()
		return p.receipt(t, id, c.call(t, "read", params{"document_id": id}))
	}
	if read(plan, p.plan).Markdown != localSource || read(design, p.design).Markdown != localSource {
		t.Fatal("workspace operation changed source")
	}
	fresh := decode[restoreResult](t, p.ok(t, "restore", localPlan, old.ID, "--json"))
	p.ok(t, "restore", localPlan, old.ID, "--confirm", fresh.Guard)
	current := read(plan, p.plan)
	if current.Markdown != earlier || current.Revision != old.Revision || read(design, p.design).Markdown != localSource {
		t.Fatal("workspace clients did not refresh their own document")
	}
	if th := p.doc(t, p.plan, "thread", discussion.ID).Thread; !reflect.DeepEqual(th.Messages, discussion.Messages) {
		t.Fatal("local restore rewound project discussion")
	}
}

func TestRevisionBoundaryURLs(t *testing.T) {
	isolatePresentation(t)
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("revision command contacted the listener")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	d := draft{dir: localProjectDir(t)}
	// The path a naive filepath.Clean would produce is a real, initialized
	// document. A URL must not become either an HTTP request or local access.
	url := trap.URL + "/review.md"
	alias := draft{dir: filepath.Join(d.dir, filepath.Dir(url))}
	alias.initLocal(t, "review.md", "LocalAliasOnly")
	for _, target := range []string{trap.URL, url} {
		for _, args := range [][]string{
			{"edit", target}, {"history", target}, {"checkpoint", target}, {"show", target, "current"},
			{"compare", target, "current", "current"}, {"restore", target, "unknown"},
		} {
			exclude(t, d.reject(t, args...), "LocalAliasOnly")
		}
	}
	if h := decode[revisionList](t, alias.ok(t, "history", "review.md", "--json")); len(h.Entries) != 0 {
		t.Fatal("URL selected a local file")
	}
}

func TestRevisionBoundaryLive(t *testing.T) {
	isolatePresentation(t)
	s := newAccess(t)
	current := s.source + "\n![Plan](plan.png)\n"
	earlier := "CheckpointOnly\n" + current
	s.edit(t, earlier)
	png := planPNG(t, 5)
	s.writeFixture(t, "plan.png", png)
	s.ok(t, "init", path)
	old := s.checkpoint(t, "--asset", "plan.png")
	if len(old.Images) != 1 || old.Images[0].SHA256 == "" {
		t.Fatal("missing granted checkpoint image")
	}
	s.edit(t, current)
	first := s.json(t, "comment", path, "--quote", "Ship", "--body", "Question", "--json")
	id, mid := first.Thread.ID, first.Thread.Messages[0].ID
	before := s.revisions(t)
	preview := s.previewRestore(t, old.ID)
	private := []string{old.ID, old.Images[0].SHA256, base64.StdEncoding.EncodeToString([]byte(png)), before.Directory, preview.Guard}
	hidden := append(private, "CheckpointOnly", old.Revision)
	open := discussionAPI{base: s.serve(t), client: presentationClient}
	// The existing guarded message command still works against a URL.
	s.ok(t, "edit", open.base, mid, "--body", "Correction", "--guard", first.Thread.control(t, mid).Guard)
	s.enableAgents(t, first.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	review := s.contents(t, path+".doct.json")
	checkSession := func(api discussionAPI, token string, denial int) {
		t.Helper()
		raw := api.request(t, token, nil, 200)
		exclude(t, raw, hidden...)
		v := decode[localReceipt](t, raw)
		if v.Markdown != current || v.Revision != first.Revision || v.Threads[0].Messages[0].Body != "Correction" {
			t.Fatal("session did not show the current review")
		}
		edit := action(v.response, "edit", v.Threads[0].control(t, mid))
		edit["markdown"] = "Unrestricted replacement"
		for _, post := range []params{
			{"op": "history"}, {"op": "checkpoint"}, {"op": "show", "id": old.ID},
			{"op": "restore", "id": old.ID, "guard": preview.Guard}, edit,
		} {
			post["revision"], post["instance"] = v.Revision, v.Instance
			exclude(t, api.request(t, token, post, denial), hidden...)
		}
	}
	checkSession(open, "", 400)
	checkSession(a.discussionAPI, s.reader, 403)
	for _, token := range []string{s.commenter, s.editor, s.writer, s.bot} {
		checkSession(a.discussionAPI, token, 400)
	}
	exclude(t, a.read(a.send(a.bearer("/api/history", s.writer), 404)), hidden...)

	checkTools := func(t *testing.T, c *mcpClient) {
		t.Helper()
		next := c.next
		c.next = func() string {
			text := next()
			exclude(t, text, hidden...)
			return text
		}
		c.denied(t, "history", params{})
		c.denied(t, "checkpoint", params{})
		c.denied(t, "read", params{"selector": old.ID})
		c.denied(t, "show", params{"id": old.ID})
		c.denied(t, "restore", params{"id": old.ID, "confirm": preview.Guard})
		message := s.detail(t, path, id).control(t, mid)
		c.denied(t, "edit", params{"id": mid, "guard": message.Guard, "body": "New message", "markdown": "New source"})
		changes := decode[delta](t, c.call(t, "changes", params{}))
		if changes.Revision != first.Revision || len(changes.Sections) != 1 || changes.Sections[0].Markdown != current {
			t.Fatal("agent changes did not describe just the current document")
		}
	}
	checkTools(t, s.mcp(t, "sam", "editor"))
	t.Run("authenticated CLI and MCP", func(t *testing.T) {
		requireTestTrust(t)
		s.cli(t, s.writer, false, "restore", s.base, old.ID, "--confirm", preview.Guard)
		bot := s.remoteMCP(t, s.bot, "bot", "proposer")
		remoteTools(t, bot, "proposer")
		checkTools(t, bot)
	})
	if s.contents(t, path) != current || s.contents(t, path+".doct.json") != review || !reflect.DeepEqual(s.revisions(t), before) {
		t.Fatal("a client gained source authority or changed the review or history")
	}

	// Independent authenticated replies while the preview is open survive
	// publication, and the listener still has no grant for the illustration.
	for _, token := range []string{s.commenter, s.bot} {
		v := a.snapshot(t, token)
		out := a.request(t, token, params{"op": "reply", "id": id, "body": "Reviewed", "instance": v.Instance, "revision": v.Revision}, 200)
		exclude(t, out, hidden...)
	}
	stream := a.send(a.bearer("/api/events", s.reader), 200)
	defer stream.Body.Close()
	scanner := bufio.NewScanner(stream.Body)
	nextEvent := func() {
		t.Helper()
		for scanner.Scan() {
			exclude(t, scanner.Text(), hidden...)
			if strings.HasPrefix(scanner.Text(), "data:") {
				return
			}
		}
		t.Fatalf("missing live invalidation: %v", scanner.Err())
	}
	nextEvent()
	restored := s.confirmRestore(t, preview)
	if len(restored.Images) != 0 {
		t.Fatal("restore reused the historical image grant")
	}
	nextEvent()
	for _, token := range []string{s.reader, s.bot} {
		raw := a.request(t, token, nil, 200)
		exclude(t, raw, private...)
		exclude(t, raw, restored.ID)
		v := decode[localReceipt](t, raw)
		messages := v.Threads[0].Messages
		if v.Markdown != earlier || len(messages) != 3 || messages[1].Author != "Mina" || messages[1].Agent || messages[2].Author != "bot" || !messages[2].Agent {
			t.Fatal("published source or authenticated replies missing after restore")
		}
	}
	if err := os.Remove(s.access); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{s.reader, s.bot} {
		exclude(t, a.read(a.send(a.bearer("/api/document", token), 401)), hidden...)
	}
}
