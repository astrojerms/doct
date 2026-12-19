//go:build linux || darwin

package agentops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

const workspaceSource = "# Café\r\nworker and worker"

func workspacePair(t *testing.T) (string, *workspace.Document, *workspace.Document) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{"design/notes.md", "plan/notes.md"}
	var ids []string
	for _, label := range labels {
		path := filepath.Join(root, label)
		if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(workspaceSource), 0600); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, execute(t, path, Request{Op: "init"}).(ReviewResult).DocumentID)
	}
	if err := project.Init(root, labels); err != nil {
		t.Fatal(err)
	}
	client, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	bind := func(id string) *workspace.Document {
		d, err := client.Bind(id)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	return root, bind(ids[0]), bind(ids[1])
}

func bound(t *testing.T, doc *workspace.Document, q Request) any {
	t.Helper()
	q.DocumentID = doc.DocumentID()
	result, err := ExecuteBound(t.Context(), doc, q)
	if err != nil {
		t.Fatalf("%s: %v", q.Op, err)
	}
	return result
}

func TestBoundOperationsRequireTheSelectedReview(t *testing.T) {
	root, doc, other := workspacePair(t)
	id := doc.DocumentID()
	for _, q := range []Request{
		{Op: "read"},
		{Op: "read", DocumentID: other.DocumentID()},
		{Op: "questions", DocumentID: other.DocumentID()},
		{Op: "comment", DocumentID: other.DocumentID(), Quote: "and", Body: "wrong review", Author: "jo"},
		{Op: "read", DocumentID: id, Session: &session.View{DocumentID: id, Markdown: "injected"}},
		{Op: "read", DocumentID: id, Access: review.Access{Role: "editor"}},
		{Op: "init", DocumentID: id},
		{Op: "purge", DocumentID: id},
	} {
		if _, err := ExecuteBound(t.Context(), doc, q); !errors.Is(err, session.ErrDenied) {
			t.Fatalf("accepted %s without a valid binding: %v", q.Op, err)
		}
	}
	if got := bound(t, doc, Request{Op: "threads"}).(ReviewResult); len(got.Threads) != 0 {
		t.Fatal("a misaddressed write reached the bound document")
	}
	outline := bound(t, doc, Request{Op: "outline"}).(Outline)
	if len(outline.Sections) != 1 {
		t.Fatalf("unexpected outline: %+v", outline)
	}
	for _, q := range []Request{
		{Op: "read"}, {Op: "section", ID: outline.Sections[0].ID}, {Op: "outline"}, {Op: "artifacts"}, {Op: "questions"},
		{Op: "changes"}, {Op: "summary"}, {Op: "inbox", Author: "sam"}, {Op: "notifications", Author: "sam"},
		{Op: "threads"}, {Op: "trash"}, {Op: "search", Query: "worker"},
	} {
		result := bound(t, doc, q)
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var receipt Source
		if err := json.Unmarshal(data, &receipt); err != nil || receipt.DocumentID != id || receipt.Path != "design/notes.md" || receipt.Revision != outline.Revision || strings.Contains(string(data), root) {
			t.Fatalf("%s returned the wrong review: %s (%v)", q.Op, data, err)
		}
		if (q.Op == "read" || q.Op == "section") && receipt.Markdown != workspaceSource {
			t.Fatalf("%s changed source bytes: %q", q.Op, receipt.Markdown)
		}
	}
	// Even reads that don't need discussions must not use raw file access.
	if err := os.Rename(filepath.Join(root, "plan/notes.md.doct.json"), filepath.Join(root, "design/notes.md.doct.json")); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"read", "outline", "changes", "link", "artifacts", "questions"} {
		if _, err := ExecuteBound(t.Context(), doc, Request{Op: op, DocumentID: id}); err == nil {
			t.Fatalf("%s exposed a replaced review", op)
		}
	}
}

func TestBoundArtifactIntentDoesNotCrossDocumentsOrListeners(t *testing.T) {
	root, doc, other := workspacePair(t)
	for _, label := range []string{"design/notes.md", "plan/notes.md"} {
		if err := os.WriteFile(filepath.Join(root, label), []byte("```go\nreturn nil\n```\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := workspace.Open(serveTarget(t, root, server.ServeWorkspace))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	remote, err := c.Bind(doc.DocumentID())
	if err != nil {
		t.Fatal(err)
	}
	v := bound(t, remote, Request{Op: "artifacts"}).(ArtifactsResult)
	if v.Instance == "" || v.Path != "design/notes.md" || v.DocumentID != doc.DocumentID() || len(v.Artifacts) != 1 {
		t.Fatalf("wrong live workspace inventory: %+v", v)
	}
	q := Request{Op: "comment", Target: v.Artifacts[0].Target, DocumentID: v.DocumentID, Author: "jo", Body: "Why return?", Revision: v.Revision}
	if _, err := ExecuteBound(t.Context(), remote, q); err == nil {
		t.Fatal("fresh read silently supplied a missing CLI instance")
	}
	q.Instance = "stale"
	if _, err := ExecuteBound(t.Context(), remote, q); !errors.Is(err, session.ErrStale) {
		t.Fatalf("accepted stale listener: %v", err)
	}
	q.Instance = v.Instance
	if _, err := ExecuteBound(t.Context(), other, q); !errors.Is(err, session.ErrDenied) {
		t.Fatalf("used another document's selection: %v", err)
	}
	opened := bound(t, remote, q).(ReviewResult)
	if opened.DocumentID != v.DocumentID || opened.Instance != v.Instance || opened.Thread.Target != q.Target {
		t.Fatalf("misdirected receipt: %+v", opened)
	}
	if got := bound(t, doc, Request{Op: "threads"}).(ReviewResult); len(got.Threads) != 1 || got.Threads[0].ID != opened.Thread.ID {
		t.Fatalf("wrong bound sidecar: %+v", got)
	}
	if got := bound(t, other, Request{Op: "threads"}).(ReviewResult); len(got.Threads) != 0 {
		t.Fatalf("wrote to identical source: %+v", got)
	}
}

func TestWorkspaceRegionInboxUsesEvidenceNotFileAccess(t *testing.T) {
	root, doc, _ := workspacePair(t)
	path := filepath.Join(root, "design/notes.md")
	if err := os.WriteFile(path, []byte("![diagram](wire.svg)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "design/wire.svg"), []byte(wireframe), 0600); err != nil {
		t.Fatal(err)
	}
	post := regionComment(t, path)
	opened := execute(t, path, post).(ReviewResult).Thread
	c, err := workspace.OpenMCP(root, "sam", "commenter", []string{doc.DocumentID()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	selected, err := c.Bind(doc.DocumentID())
	if err != nil {
		t.Fatal(err)
	}
	inventory := bound(t, selected, Request{Op: "artifacts"}).(ArtifactsResult)
	if len(inventory.Artifacts) != 1 || inventory.Artifacts[0].Image != (artifact.Image{}) || inventory.Artifacts[0].Target.IsZero() {
		t.Fatalf("unexpected workspace image grant or missing whole target: %+v", inventory)
	}
	post.DocumentID = doc.DocumentID()
	if _, err := ExecuteBound(t.Context(), selected, post); !errors.Is(err, session.ErrDenied) {
		t.Fatalf("accepted single-file grant override: %v", err)
	}
	post.Images = nil
	if _, err := ExecuteBound(t.Context(), selected, post); !errors.Is(err, session.ErrDenied) {
		t.Fatalf("accepted a region in workspace mode: %v", err)
	}
	for _, q := range []catalog.Query{{Op: "inbox"}, {Op: "search", Query: "icon"}} {
		page, err := c.Query(t.Context(), q)
		if err != nil || len(page.Matches) != 1 || page.Matches[0].Target != opened.Target || page.Matches[0].ThreadID != opened.ID {
			t.Fatalf("lost workspace region in %s: %+v, %v", q.Op, page, err)
		}
	}
	detail := bound(t, selected, Request{Op: "thread", ID: opened.ID}).(ReviewResult).Thread
	if detail.Target != opened.Target || detail.Location.State != "detached" || detail.Location.Reason == "" || detail.Location.Start != nil {
		t.Fatalf("claimed placement without a grant: %+v", detail)
	}
	answer := bound(t, selected, Request{Op: "reply", ID: opened.ID, Body: "I need the image."}).(ReviewResult).Thread
	if answer.Target != opened.Target || answer.Location.State != "detached" || len(answer.Messages) != 2 || answer.Messages[1].Author != "sam" {
		t.Fatalf("lost unverified reply or attribution: %+v", answer)
	}
	whole := bound(t, selected, Request{Op: "comment", Body: "Discuss the reference.", Target: inventory.Artifacts[0].Target, Revision: inventory.Revision}).(ReviewResult).Thread
	if whole.Target != inventory.Artifacts[0].Target || whole.Location.State != "attached" {
		t.Fatalf("whole image requires no grant: %+v", whole)
	}
	bound(t, doc, Request{Op: "delete-thread", ID: opened.ID, Guard: answer.Controls[0].Guard})
	if page, err := c.Query(t.Context(), catalog.Query{Op: "inbox"}); err != nil || len(page.Matches) != 0 {
		t.Fatalf("hidden region leaked via workspace inbox: %+v, %v", page, err)
	}
}

func TestBoundSearchNeverReturnsPartialRows(t *testing.T) {
	root, doc, _ := workspacePair(t)
	path := filepath.Join(root, "design/notes.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", catalog.PageSize)), 0600); err != nil {
		t.Fatal(err)
	}
	search := Request{Op: "search", DocumentID: doc.DocumentID(), Query: "A"}
	if r := bound(t, doc, search).(finder.Result); len(r.Source) != catalog.PageSize {
		t.Fatalf("lost a match at the boundary: %d", len(r.Source))
	}
	start := 0
	bound(t, doc, Request{Op: "comment", Quote: "a", Start: &start, Author: "jo", Body: "a"})
	if result, err := ExecuteBound(t.Context(), doc, search); !errors.Is(err, ErrSearchLimit) || result != nil {
		t.Fatalf("partial search instead of paging advice: %+v, %v", result, err)
	}
	search.Author = "jo"
	if r := bound(t, doc, search).(finder.Result); len(r.Source) != 0 || len(r.Threads) != 1 {
		t.Fatal("source hits consumed the limit for a discussion-only query")
	}
	search.Query = strings.Repeat("a", catalog.MaxFieldBytes+1)
	if _, err := ExecuteBound(t.Context(), doc, search); err == nil {
		t.Fatal("accepted an overlong workspace query")
	}
}

func TestBoundEditorPreservesGuardsAndProposalReceipt(t *testing.T) {
	root, doc, other := workspacePair(t)
	tool := func(role string) *workspace.Document {
		t.Helper()
		c, err := workspace.OpenMCP(root, "sam", role, []string{doc.DocumentID()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		d, err := c.Bind(doc.DocumentID())
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	commenter, editor := tool("commenter"), tool("editor")
	start := strings.LastIndex(workspaceSource, "worker")
	opened := bound(t, commenter, Request{Op: "comment", Quote: "worker", Start: &start, Body: "rename?"}).(ReviewResult)
	if opened.Thread.Author != "sam" || opened.DocumentID != doc.DocumentID() || opened.Path != "design/notes.md" {
		t.Fatalf("wrong attribution or binding: %+v", opened)
	}
	proposal := bound(t, commenter, Request{Op: "suggest", ID: opened.Thread.ID, Replacement: "owner"}).(SuggestionResult)
	if proposal.DocumentID != opened.DocumentID || proposal.Path != opened.Path || proposal.Revision != opened.Revision || proposal.Suggestion.Author != "sam" {
		t.Fatalf("proposal lost its context: %+v", proposal)
	}
	accept := Request{Op: "accept", DocumentID: doc.DocumentID(), ID: proposal.Suggestion.ID, Revision: opened.Revision, Guard: opened.Thread.Controls[0].Guard}
	if _, err := ExecuteBound(t.Context(), editor, accept); !errors.Is(err, session.ErrStale) {
		t.Fatalf("refreshed a stale guard: %v", err)
	}
	current := bound(t, editor, Request{Op: "thread", ID: opened.Thread.ID}).(ReviewResult)
	accept.Guard = current.Thread.Controls[0].Guard
	if _, err := ExecuteBound(t.Context(), commenter, accept); err == nil {
		t.Fatal("commenter accepted a proposal")
	}
	for _, op := range []string{"inbox", "notifications"} {
		if _, err := ExecuteBound(t.Context(), editor, Request{Op: op, DocumentID: doc.DocumentID(), Author: "jo"}); !errors.Is(err, session.ErrDenied) {
			t.Fatalf("%s switched the launch identity: %v", op, err)
		}
	}
	accepted := bound(t, editor, accept).(SuggestionResult)
	read := bound(t, doc, Request{Op: "read"}).(Source)
	if accepted.DocumentID != doc.DocumentID() || accepted.Path != read.Path || accepted.Revision != read.Revision || accepted.Suggestion.Status != "accepted" || read.Markdown != workspaceSource[:start]+"owner" {
		t.Fatalf("wrong acceptance or source: %+v, %+v", accepted, read)
	}
	if got := bound(t, other, Request{Op: "read"}).(Source); got.Markdown != workspaceSource || got.Revision != opened.Revision {
		t.Fatal("acceptance reached an identically named document")
	}
}

func TestBoundReferencesUseCurrentVisibleEvidence(t *testing.T) {
	root, doc, other := workspacePair(t)
	opened := bound(t, doc, Request{Op: "comment", Author: "sam", Quote: "and", Body: "private"}).(ReviewResult)
	thread, message := opened.Thread.ID, opened.Thread.Messages[0].ID
	start, end := 0, len("# Café")
	for kind, q := range map[string]Request{
		"document": {Op: "link"},
		"thread":   {Op: "link", ThreadID: thread},
		"message":  {Op: "link", ID: message},
		"passage":  {Op: "link", Revision: opened.Revision, Start: &start, End: &end},
	} {
		link := bound(t, doc, q).(LinkResult)
		follow := Request{Op: "follow", Fragment: link.Link}
		got := bound(t, doc, follow).(LinkResult)
		if got.Kind != kind || got.DocumentID != opened.DocumentID || got.Path != opened.Path || got.Revision != opened.Revision || got.Link != link.Link || strings.Contains(got.Link, "notes.md") {
			t.Fatalf("wrong %s destination: %+v", kind, got)
		}
		if kind == "passage" && (got.Start == nil || *got.Start != start || got.End == nil || *got.End != end) || kind == "message" && (got.ThreadID != thread || got.MessageID != message) {
			t.Fatalf("lost exact target: %+v", got)
		}
		follow.DocumentID = other.DocumentID()
		if _, err := ExecuteBound(t.Context(), other, follow); err == nil {
			t.Fatal("follow accepted another review's destination")
		}
	}
	for _, q := range []Request{
		{Op: "link", ID: message, ThreadID: thread},
		{Op: "link", ThreadID: thread, Revision: opened.Revision, Start: &start, End: &end},
		{Op: "link", Revision: opened.Revision, End: &end},
		{Op: "link", Start: &start, End: &end},
	} {
		q.DocumentID = doc.DocumentID()
		if _, err := ExecuteBound(t.Context(), doc, q); err == nil {
			t.Fatalf("accepted mixed or incomplete selectors: %+v", q)
		}
	}
	msg := bound(t, doc, Request{Op: "link", ID: message}).(LinkResult)
	bound(t, doc, Request{Op: "delete", ID: message, Guard: opened.Thread.Controls[1].Guard})
	if _, err := ExecuteBound(t.Context(), doc, Request{Op: "follow", DocumentID: doc.DocumentID(), Fragment: msg.Link}); err == nil {
		t.Fatal("followed a withdrawn message")
	}
	passage := bound(t, doc, Request{Op: "link", Revision: opened.Revision, Start: &start, End: &end}).(LinkResult)
	if err := os.WriteFile(filepath.Join(root, opened.Path), []byte(workspaceSource+"."), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExecuteBound(t.Context(), doc, Request{Op: "follow", DocumentID: doc.DocumentID(), Fragment: passage.Link}); !errors.Is(err, session.ErrStale) {
		t.Fatalf("follow ignored a changed revision: %v", err)
	}
}
