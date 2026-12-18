//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestWorkspaceLocalScopedTools(t *testing.T) {
	p := newLocalProject(t)
	p.doc(t, p.plan, "comment", "--quote", "queue", "--body", "SecretPlan @sam")
	p.setStorage(t, "project")
	p.move(t, p.plan, localPlan, "project")
	p.move(t, p.design, localDesign, "project")
	planBefore := p.contents(t, localReview(p.plan))
	for _, args := range [][]string{nil, {"--allow", ""}, {"--allow", "*"}, {"--allow", p.plan + ","}, {"--allow", p.plan + "," + p.plan}} {
		p.reject(t, append([]string{"workspace", ".", "mcp", "--as", "sam"}, args...)...)
	}
	for _, selector := range []string{"notes.md", localPlan, p.plan[:len(p.plan)-1], "1"} {
		p.reject(t, "workspace", ".", "doc", selector, "read")
	}
	for _, op := range []string{"init", "purge", "pack", "export", "migrate"} {
		p.reject(t, "workspace", ".", "doc", p.design, op)
	}
	reader := p.tools(t, p.design, "", localPlan, "SecretPlan")
	tools := workspaceToolIDs(t, reader)
	if !slices.Equal(tools["read"], []string{p.design}) || tools["reply"] != nil || tools["address"] != nil || tools["accept"] != nil {
		t.Fatalf("default reader exposed additional powers: %v", tools)
	}
	for _, out := range []string{reader.call(t, "tree", params{}), reader.call(t, "workspace_search", params{"query": "one"})} {
		contains(t, out, localDesign, p.design)
		exclude(t, out, p.plan)
	}
	if rows := decode[localCatalog](t, reader.call(t, "workspace_inbox", params{})).Matches; len(rows) != 0 {
		t.Fatalf("inbox included an out-of-scope mention: %+v", rows)
	}
	reader.denied(t, "workspace_inbox", params{"as": "Alex"})
	reader.denied(t, "workspace_search", params{"query": "one", "allow": []string{p.plan}})
	reader.denied(t, "read", params{})
	reader.denied(t, "read", params{"document_id": p.plan})
	reader.denied(t, "read", params{"document_id": p.design, "path": localPlan})
	reader.denied(t, "comment", params{"document_id": p.design, "quote": "queue", "body": "reader"})
	bot := p.tools(t, p.design, "commenter", localPlan, "SecretPlan")
	bot.denied(t, "comment", params{"document_id": p.design, "quote": "queue", "body": "forged", "author": "Alex"})
	bot.denied(t, "comment", params{"document_id": p.plan, "quote": "queue", "body": "crossed"})
	bot.denied(t, "purge", params{"document_id": p.design})
	if rows := p.doc(t, p.design, "threads").Threads; len(rows) != 0 {
		t.Fatalf("denied call created a thread: %+v", rows)
	}

	read := p.receipt(t, p.design, bot.call(t, "read", params{"document_id": p.design}))
	start := strings.LastIndex(localSource, "one")
	if read.Markdown != localSource || p.ok(t, "workspace", ".", "doc", p.design, "read") != localSource {
		t.Fatal("workspace read changed source bytes")
	}
	first := p.doc(t, p.design, "comment", "--quote", "one", "--start", strconv.Itoa(start), "--body", "Review just this one", "--revision", read.Revision)
	id := first.Thread.ID
	first.Thread.attached(t, start, "one")
	base := decode[delta](t, p.ok(t, "workspace", ".", "doc", p.design, "changes", "--json"))
	p.reject(t, "workspace", ".", "doc", p.plan, "changes", "--since", base.Cursor, "--json")
	_, next := p.stream(t, "workspace", ".", "doc", p.design, "watch", "--since", base.Cursor, "--json")
	reply := p.receipt(t, p.design, bot.call(t, "reply", params{"document_id": p.design, "id": id, "body": "Use two.", "revision": read.Revision}))
	if len(reply.Thread.Messages) != 2 || reply.Thread.Messages[1].Author != "sam" || reply.Thread.Messages[1].Body != "Use two." {
		t.Fatalf("wrong reply: %+v", reply)
	}
	line := next()
	p.receipt(t, p.design, line)
	diff := decode[delta](t, line)
	if len(diff.Sections) != 0 || len(diff.Threads) != 1 || diff.Threads[0].ID != id || !slices.Equal(diff.Threads[0].Messages, reply.Thread.Messages) {
		t.Fatalf("lost or misdirected reply: %s", line)
	}
	// A cursor fingerprints the projected controls as well as the messages.
	// Crossing from the local CLI to a reader changes just that projection.
	projected := decode[delta](t, reader.call(t, "changes", params{"document_id": p.design, "since": diff.Cursor}))
	privileged := func(c control) bool { return c.Manage || c.Purge || c.Undo != "" }
	if projected.Revision != diff.Revision || projected.Cursor == "" || projected.Cursor == diff.Cursor ||
		len(projected.Sections)+len(projected.RemovedSections)+len(projected.RemovedThreads) != 0 ||
		len(projected.Threads) != 1 || projected.Threads[0].ID != id || !slices.Equal(projected.Threads[0].Messages, reply.Thread.Messages) ||
		!slices.ContainsFunc(diff.Threads[0].Controls, privileged) || slices.ContainsFunc(projected.Threads[0].Controls, privileged) {
		t.Fatalf("wrong change when narrowing to reader: %+v", projected)
	}
	resumed := decode[delta](t, reader.call(t, "changes", params{"document_id": p.design, "since": projected.Cursor}))
	if resumed.Revision != projected.Revision || len(resumed.Threads)+len(resumed.Sections)+len(resumed.RemovedThreads)+len(resumed.RemovedSections) != 0 {
		t.Fatalf("MCP replayed consumed update: %+v", resumed)
	}
	proposal := p.receipt(t, p.design, bot.call(t, "suggest", params{"document_id": p.design, "id": id, "replacement": "two"})).Suggestion
	if proposal.ID == "" || proposal.Status != "pending" || proposal.Anchor.Start != start || proposal.Author != "sam" {
		t.Fatalf("wrong proposed edit: %+v", proposal)
	}
	editor := p.tools(t, p.design, "editor", localPlan, "SecretPlan")
	guard := p.doc(t, p.design, "thread", id).Thread.control(t, id).Guard
	decision := params{"document_id": p.design, "id": proposal.ID, "revision": read.Revision, "guard": guard}
	before := p.contents(t, localReview(p.design))
	reader.denied(t, "accept", decision)
	bot.denied(t, "accept", decision)
	p.tools(t, p.plan, "editor").denied(t, "accept", decision)
	if p.contents(t, localReview(p.design)) != before || p.contents(t, localDesign) != localSource {
		t.Fatal("a denied decision changed the design")
	}
	p.doc(t, p.design, "reply", id, "--body", "One more question")
	before = p.contents(t, localReview(p.design))
	editor.denied(t, "accept", decision)
	if p.contents(t, localReview(p.design)) != before || p.contents(t, localDesign) != localSource {
		t.Fatal("silently refreshed a stale decision")
	}
	inspected := p.receipt(t, p.design, editor.call(t, "thread", params{"document_id": p.design, "id": id}))
	decision["guard"] = inspected.Thread.control(t, id).Guard
	accepted := p.receipt(t, p.design, editor.call(t, "accept", decision))
	want := localSource[:start] + "two" + localSource[start+len("one"):]
	proposal.Status, proposal.AppliedRevision = "accepted", appliedRevision(want)
	if accepted.Suggestion != proposal || p.contents(t, localDesign) != want || p.contents(t, localPlan) != localSource || p.contents(t, localReview(p.plan)) != planBefore {
		t.Fatalf("decision did not change just the selected occurrence: %+v", accepted)
	}
	if current := p.receipt(t, p.design, reader.call(t, "read", params{"document_id": p.design})); current.Markdown != want || current.Revision == read.Revision {
		t.Fatal("reader retained old source after publication")
	}
	p.absentLocal(t, localPlan+".doct.json", localDesign+".doct.json", localDesign+".doct.txn", strings.TrimSuffix(localReview(p.design), ".json")+".txn")
}

func TestWorkspaceLocalPortableLinks(t *testing.T) {
	p := newLocalProject(t)
	c := p.tools(t, p.design, "")
	comment := p.doc(t, p.design, "comment", "--quote", "queue", "--body", "Check the second copy")
	id, mid, rev := comment.Thread.ID, comment.Thread.Messages[0].ID, comment.Revision
	start := strings.LastIndex(localSource, "one")
	passage := p.receipt(t, p.design, c.call(t, "link", params{"document_id": p.design, "revision": rev, "start": start, "end": start + 3}))
	if !strings.HasPrefix(passage.Link, "#passage?") {
		t.Fatalf("expected portable passage fragment: %+v", passage)
	}
	exclude(t, passage.Link, "notes.md", "quote=", p.dir)
	post := p.doc(t, p.plan, "comment", "--quote", "queue", "--body", passage.Link)
	link := p.doc(t, p.plan, "thread", post.Thread.ID).Thread.Messages[0].Body
	got := p.doc(t, p.design, "follow", link)
	if got.Kind != "passage" || got.Revision != rev || got.Start != start || got.End != start+3 {
		t.Fatalf("wrong occurrence from shared reference: %+v", got)
	}
	p.reject(t, "workspace", ".", "doc", p.plan, "follow", link)
	p.reject(t, "workspace", ".", "doc", p.design, "link", "--thread", id, "--revision", rev, "--start", "0", "--end", "2")
	c.denied(t, "link", params{"document_id": p.design, "revision": rev, "start": strings.Index(localSource, "é") + 1, "end": start})
	c.denied(t, "follow", params{"document_id": p.design, "fragment": link + "&start=0"})
	c.denied(t, "follow", params{"document_id": p.design, "fragment": "https://example.invalid/" + link})
	c.denied(t, "follow", params{"document_id": p.design, "fragment": "#document?document=" + p.plan})
	msg := strings.TrimSpace(p.ok(t, "workspace", ".", "doc", p.design, "link", mid))
	checkMessageLink(t, msg, "", p.design, id, mid)
	p.doc(t, p.design, "edit", mid, "--body", "Corrected", "--guard", comment.Thread.control(t, mid).Guard)
	follow := func(fragment string) localReceipt {
		t.Helper()
		return p.receipt(t, p.design, c.call(t, "follow", params{"document_id": p.design, "fragment": fragment}))
	}
	if target := follow(msg); target.Kind != "message" || target.MessageID != mid || target.ThreadID != id {
		t.Fatalf("edit changed message identity: %+v", target)
	}
	threadLink := p.doc(t, p.design, "link", "--thread", id).Link
	old := p.doc(t, p.design, "thread", id).Thread
	p.doc(t, p.design, "delete", mid, "--guard", old.control(t, mid).Guard)
	c.denied(t, "follow", params{"document_id": p.design, "fragment": msg})
	p.reject(t, "workspace", ".", "doc", p.design, "link", mid)
	p.doc(t, p.design, "resolve", id)
	// An editor's regular atomic replacement remains readable. Even unchanged
	// passage bytes at identical offsets cannot validate the old revision.
	p.writeFixture(t, "save.tmp", localSource+"New text\n")
	if err := os.Rename(filepath.Join(p.dir, "save.tmp"), filepath.Join(p.dir, localDesign)); err != nil {
		t.Fatal(err)
	}
	c.denied(t, "follow", params{"document_id": p.design, "fragment": link})
	p.reject(t, "workspace", ".", "doc", p.design, "follow", link)
	p.reject(t, "workspace", ".", "doc", p.design, "reply", id, "--body", "stale", "--revision", rev)
	if target := follow(threadLink); target.Kind != "thread" || target.ThreadID != id || target.Revision == rev {
		t.Fatalf("resolved discussion did not survive editor save: %+v", target)
	}
	if target := follow(p.doc(t, p.design, "link").Link); target.Kind != "document" || target.ThreadID != "" {
		t.Fatalf("wrong document destination: %+v", target)
	}
}

func TestWorkspaceLocalRecheckAfterDiscovery(t *testing.T) {
	p := newLocalProject(t)
	p.doc(t, p.plan, "comment", "--quote", "queue", "--body", "SubstituteOnly")
	c := p.tools(t, p.design, "editor", "SubstituteOnly", "OutsideOnly", localPlan)
	if ids := workspaceToolIDs(t, c)["comment"]; !slices.Equal(ids, []string{p.design}) {
		t.Fatalf("bad editor scope: %v", ids)
	}
	name := filepath.Join(p.dir, localDesign)
	review := localDesign + ".doct.json"
	before := p.contents(t, review)
	wrong := p.contents(t, localPlan+".doct.json")
	p.writeFixture(t, review, wrong)
	c.denied(t, "threads", params{"document_id": p.design})
	c.denied(t, "comment", params{"document_id": p.design, "quote": "queue", "body": "misdirected"})
	if p.contents(t, review) != wrong {
		t.Fatal("wrote to a substituted review")
	}
	p.writeFixture(t, review, before)
	outside := newDraft(t, "OutsideOnly")
	target := filepath.Join(outside.dir, path)
	// Use the bounded stdio process so a blocking open on the FIFO also fails
	// the test without waiting on the test suite's timeout.
	for _, replace := range []func() error{
		func() error { return os.Symlink(target, name) },
		func() error { return os.Link(target, name) },
		func() error { return syscall.Mkfifo(name, 0600) },
	} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		if err := replace(); err != nil {
			t.Fatal(err)
		}
		c.denied(t, "read", params{"document_id": p.design})
		c.denied(t, "comment", params{"document_id": p.design, "quote": "OutsideOnly", "body": "forbidden"})
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	p.writeFixture(t, localDesign, localSource)
	outside.check(t, false)
	if p.contents(t, review) != before {
		t.Fatal("unsafe source authorized an update")
	}
	// A changed manifest cannot broaden or silently restore the running scope.
	config := p.contents(t, localConfig)
	p.writeFixture(t, localConfig, config+"\n")
	c.denied(t, "tree", params{})
	p.writeFixture(t, localConfig, config)
	c.denied(t, "read", params{"document_id": p.design})
	c.denied(t, "comment", params{"document_id": p.design, "quote": "queue", "body": "after invalidation"})
	if got := p.doc(t, p.design, "threads"); len(got.Threads) != 0 {
		t.Fatal("new process observed a write after configuration invalidation")
	}
}

func TestWorkspaceLocalDirectorySubstitution(t *testing.T) {
	p := newLocalProject(t)
	c := p.tools(t, p.design, "editor", "ReplacementOnly")
	c.call(t, "read", params{"document_id": p.design})
	dir := filepath.Join(p.dir, "design")
	original := filepath.Join(p.dir, "original")
	if err := os.Rename(dir, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(original, dir); err != nil {
		t.Fatal(err)
	}
	p.reject(t, "workspace", ".", "doc", p.design, "read")
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	// The replacement directory even has a valid copy with the same ID.
	// A new process can read it; the client's old binding must not follow.
	const backup = "original/notes.md.doct.json"
	review := p.contents(t, backup)
	p.writeFixture(t, localDesign+".doct.json", review)
	p.writeFixture(t, localDesign, "ReplacementOnly")
	c.denied(t, "read", params{"document_id": p.design})
	c.denied(t, "comment", params{"document_id": p.design, "quote": "ReplacementOnly", "body": "misdirected"})
	if p.doc(t, p.design, "read").Markdown != "ReplacementOnly" || p.contents(t, backup) != review || p.contents(t, localDesign+".doct.json") != review {
		t.Fatal("directory substitution redirected a write or prevented explicit reopening")
	}
}
