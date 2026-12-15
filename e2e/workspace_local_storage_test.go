//go:build linux || darwin

package e2e

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func localReview(id string) string {
	return fmt.Sprintf(".doct/reviews/%x.doct.json", sha256.Sum256([]byte(id)))
}

func (p localProject) setStorage(t *testing.T, storage string) {
	t.Helper()
	cfg := decode[localManifest](t, p.contents(t, localConfig))
	cfg.Storage = storage
	p.configureLocal(t, cfg)
}

func (p localProject) move(t *testing.T, id, name, to string) {
	t.Helper()
	from, dest := name+".doct.json", localReview(id)
	if to == "adjacent" {
		from, dest = dest, from
	}
	source, review, config := p.contents(t, name), p.contents(t, from), p.contents(t, localConfig)
	p.ok(t, "workspace", ".", "migrate", id, "--to", to)
	p.absentLocal(t, from)
	if p.contents(t, dest) != review || p.contents(t, name) != source || p.contents(t, localConfig) != config {
		t.Fatalf("moving %s to %s changed review, source or project bytes", name, to)
	}
	if info, err := os.Lstat(filepath.Join(p.dir, dest)); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected a private regular file at %s: %v (%v)", dest, info, err)
	}
}

func TestWorkspaceLocalGitAndSharing(t *testing.T) {
	p := newLocalProject(t)
	first := p.doc(t, p.design, "comment", "--quote", "worker", "--body", "PrivateOriginal")
	id, mid := first.Thread.ID, first.Thread.Messages[0].ID
	link := p.doc(t, p.design, "link", mid).Link
	p.doc(t, p.design, "edit", mid, "--body", "Review the worker count", "--guard", first.Thread.control(t, mid).Guard)
	ask := p.doc(t, p.design, "request", id, "--to", "sam", "--body", "How many?").Thread.Messages[1]
	pending := p.doc(t, p.design, "suggest", id, "--with", "process").Suggestion
	if ask.Request == nil || ask.Request.To != "sam" || pending.Status != "pending" {
		t.Fatal("missing typed request or pending proposal")
	}
	p.doc(t, p.plan, "comment", "--quote", "worker", "--body", "OtherDiscussion")
	other := p.contents(t, localPlan+".doct.json")
	contains(t, p.contents(t, localDesign+".doct.json"), "PrivateOriginal")
	p.setStorage(t, "project")
	p.reject(t, "workspace", ".", "doc", p.design, "read")
	p.reject(t, "workspace", ".", "doc", p.design, "reply", id, "--body", "wrong location")
	p.absentLocal(t, localReview(p.design))
	p.move(t, p.design, localDesign, "project")
	if p.contents(t, localPlan+".doct.json") != other {
		t.Fatal("moving the design changed the plan")
	}
	if docs := decode[localCatalog](t, p.ok(t, "workspace", ".", "list", "--json")).Documents; len(docs) != 1 || docs[0].DocumentID != p.design {
		t.Fatalf("partly moved tree used the wrong store: %+v", docs)
	}
	p.move(t, p.plan, localPlan, "project")

	// Exercise the installed low-level driver through real Git, not a direct
	// merge of conveniently named fixture files. Both edits touch one array.
	git, runGit := newReviewRepository(t, p.draft)
	review := localReview(p.design)
	git("add", "--", ".gitattributes", localConfig, localPlan, localDesign, review, localReview(p.plan))
	git("commit", "-m", "Start project review")
	git("checkout", "-b", "peer")
	peer := p.doc(t, p.design, "reply", id, "--body", "Peer reply", "--author", "Lee").Thread.Messages[2]
	git("commit", "-am", "Reply as Lee")
	git("checkout", "main")
	ours := p.doc(t, p.design, "reply", id, "--body", "Local reply").Thread.Messages[2]
	git("commit", "-am", "Reply locally")
	git("merge", "--no-edit", "peer")
	merged := p.doc(t, p.design, "thread", id).Thread.Messages
	if len(merged) != 4 || merged[0].ID != mid || !reflect.DeepEqual(merged[1], ask) || !slices.Contains(merged[2:], peer) || !slices.Contains(merged[2:], ours) {
		t.Fatalf("project merge lost history: %+v", merged)
	}
	ancestor := p.contents(t, review)
	git("checkout", "-b", "handoff")
	p.doc(t, p.design, "assign", id, "--to", "Jo")
	theirs := p.contents(t, review)
	git("commit", "-am", "Assign Jo")
	git("checkout", "main")
	p.doc(t, p.design, "assign", id, "--to", "Lee")
	local := p.contents(t, review)
	git("commit", "-am", "Assign Lee")
	out, err := runGit("merge", "--no-edit", "handoff")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("expected conflicting assignments, got %v: %s", err, out)
	}
	contains(t, out, "merge conflict", "assignee")
	if git("show", ":1:"+review) != ancestor || git("show", ":2:"+review) != local || git("show", ":3:"+review) != theirs || p.contents(t, review) != local {
		t.Fatal("Git lost a project review input or replaced the local copy on conflict")
	}
	git("add", "--", review)
	git("commit", "-m", "Keep Lee")
	contains(t, local, "PrivateOriginal")

	const moved = "design/revised.md"
	if err := os.Rename(filepath.Join(p.dir, localDesign), filepath.Join(p.dir, moved)); err != nil {
		t.Fatal(err)
	}
	cfg := decode[localManifest](t, p.contents(t, localConfig))
	for i := range cfg.Documents {
		if cfg.Documents[i].DocumentID == p.design {
			cfg.Documents[i].Path = moved
		}
	}
	p.configureLocal(t, cfg)
	target := decode[localReceipt](t, p.ok(t, "workspace", ".", "doc", p.design, "follow", link, "--json"))
	if target.Path != moved || target.DocumentID != p.design || target.MessageID != mid || target.ThreadID != id || p.contents(t, review) != local {
		t.Fatalf("rename changed the review or broke its message link: %+v", target)
	}
	p.setStorage(t, "adjacent")
	p.move(t, p.design, moved, "adjacent")
	p.move(t, p.plan, localPlan, "adjacent")
	if p.contents(t, moved+".doct.json") != local || p.contents(t, localPlan+".doct.json") != other || p.contents(t, localPlan) != localSource || p.contents(t, moved) != localSource {
		t.Fatal("round trip touched unrelated bytes")
	}
	p.absentLocal(t, localDesign+".doct.json")
	legacy := p.detail(t, moved, id)
	if legacy.Assignee != "Lee" || !reflect.DeepEqual(legacy.Messages, merged) || !slices.Equal(legacy.Suggestions, []suggestion{pending}) {
		t.Fatalf("single-file review lost merged history: %+v", legacy)
	}
	p.ok(t, "pack", moved, "--with-discussions", "-o", "share.doct")
	p.ok(t, "unpack", "share.doct", "-o", "recipient")
	copy := draft{dir: filepath.Join(p.dir, "recipient")}
	name := filepath.Base(moved)
	exclude(t, copy.contents(t, name+".doct.json"), "PrivateOriginal", "OtherDiscussion")
	copy.absentLocal(t, localConfig, ".doct", "notes.md")
	got := decode[struct {
		DocumentID string `json:"document_id"`
		Thread     agentThread
	}](t, copy.ok(t, "thread", name, id, "--json"))
	if got.DocumentID != p.design || !reflect.DeepEqual(got.Thread.Messages, merged) || !slices.Equal(got.Thread.Suggestions, []suggestion{pending}) || copy.contents(t, name) != localSource {
		t.Fatalf("sharing lost identity or visible history: %+v", got)
	}
	answer := decode[response](t, copy.ok(t, "complete", name, ask.ID, "--author", "sam", "--revision", first.Revision, "--body", "Two", "--json"))
	if msgs := answer.Thread.Messages; len(msgs) != 5 || msgs[4].Response == nil || msgs[4].Response.RequestID != ask.ID || p.contents(t, moved+".doct.json") != local {
		t.Fatal("recipient could not answer independently")
	}
}

func TestWorkspaceLocalMigrationBoundaries(t *testing.T) {
	p := newLocalProject(t)
	const source = localPlan + ".doct.json"
	dest := localReview(p.plan)
	p.reject(t, "workspace", ".", "migrate", p.plan, "--to", "project")
	p.setStorage(t, "project")
	// Refuse to create the store through a redirected parent, even when the
	// actual destination does not exist yet.
	redirect := draft{dir: t.TempDir()}
	storage := filepath.Join(p.dir, ".doct")
	if err := os.Symlink(redirect.dir, storage); err != nil {
		t.Fatal(err)
	}
	p.reject(t, "workspace", ".", "migrate", p.plan, "--to", "project")
	redirect.absentLocal(t, "reviews")
	if err := os.Remove(storage); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(p.dir, dest)), 0700); err != nil {
		t.Fatal(err)
	}
	// Preserve even noncanonical but valid whitespace. Semantic equality
	// cannot establish which of two different histories should be removed.
	original := p.contents(t, source) + " \n"
	p.writeFixture(t, source, original)
	refuse := func() {
		t.Helper()
		p.reject(t, "workspace", ".", "migrate", p.plan, "--to", "project")
		if p.contents(t, source) != original || p.contents(t, localPlan) != localSource {
			t.Fatal("failed move changed original review or source")
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := os.Remove(filepath.Join(p.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, marker := range []string{localPlan + ".doct.txn", strings.TrimSuffix(dest, ".json") + ".txn"} {
		p.writeFixture(t, marker, "unresolved acceptance")
		refuse()
		p.absentLocal(t, dest)
		if p.contents(t, marker) != "unresolved acceptance" {
			t.Fatal("move disturbed an existing journal")
		}
		remove(marker)
	}
	for _, collision := range []string{original + " ", "{", p.contents(t, localDesign+".doct.json")} {
		p.writeFixture(t, dest, collision)
		refuse()
		if p.contents(t, dest) != collision {
			t.Fatal("move replaced conflicting project data")
		}
	}
	remove(dest)
	outside := newDraft(t, original)
	if err := os.Symlink(filepath.Join(outside.dir, path), filepath.Join(p.dir, dest)); err != nil {
		t.Fatal(err)
	}
	refuse()
	outside.check(t, false)
	remove(dest)
	remove(source)
	p.reject(t, "workspace", ".", "migrate", p.plan, "--to", "project")
	p.absentLocal(t, source, dest)
	p.writeFixture(t, source, original)
	p.writeFixture(t, dest, original)
	p.reject(t, "workspace", ".", "doc", p.plan, "read")
	p.reject(t, "workspace", ".", "doc", p.plan, "comment", "--quote", "queue", "--body", "split history")
	if p.contents(t, source) != original || p.contents(t, dest) != original {
		t.Fatal("ordinary access modified an interrupted migration")
	}
	file := filepath.Join(p.dir, dest)
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	p.move(t, p.plan, localPlan, "project")
	p.ok(t, "workspace", ".", "migrate", p.plan, "--to", "project")
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(stamp) || p.contents(t, dest) != original {
		t.Fatal("resume rewrote the already published copy")
	}
	p.setStorage(t, "adjacent")
	p.move(t, p.plan, localPlan, "adjacent")
}
