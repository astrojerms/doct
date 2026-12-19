//go:build darwin || linux

package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

const moveID = "Plan_A"

type moveFixture struct {
	root, source, adjacent, shared string
	data                           []byte
}

func moveOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func writeMoveFile(t *testing.T, name string, data []byte) {
	t.Helper()
	moveOK(t, os.MkdirAll(filepath.Dir(name), 0700))
	moveOK(t, os.WriteFile(name, data, 0600))
}

func checkMoveFile(t *testing.T, name string, want []byte) {
	t.Helper()
	if want == nil {
		if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %q to be absent: %v", name, err)
		}
		return
	}
	got, err := os.ReadFile(name)
	moveOK(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("bytes changed in %q", name)
	}
}

func moveInfo(t *testing.T, name string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(name)
	moveOK(t, err)
	return info
}

func newMoveFixture(t *testing.T) moveFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	moveOK(t, err)
	source := filepath.Join(root, "plan", "notes.md")
	doc := document.Snapshot{Path: source, Markdown: []byte("Café: one worker.\r\n")}
	writeMoveFile(t, source, doc.Markdown)
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "worker", nil)
	moveOK(t, err)
	f := review.NewFile()
	f.DocumentID = moveID
	th, err := f.Add(a, "Ada", "private original")
	moveOK(t, err)
	c := f.Controls(th, review.Access{})[1]
	_, err = f.Manage("edit", c.ID, c.Guard, "", "current message", review.Access{})
	moveOK(t, err)
	_, err = f.Request(th, a, "Ada", "sam", "Please check.")
	moveOK(t, err)
	_, err = th.Suggest(a, "sam", "writer")
	moveOK(t, err)
	data, err := json.Marshal(f)
	moveOK(t, err)
	data = append(data, '\r', '\n', ' ') // Re-encoding would lose these bytes.
	writeMoveFile(t, source+".doct.json", data)
	other := filepath.Join(root, "notes.md")
	writeMoveFile(t, other, doc.Markdown)
	writeMoveFile(t, other+".doct.json", []byte(`{"version":1,"document_id":"other","threads":[]}`))
	name := fmt.Sprintf("%x.doct.json", sha256.Sum256([]byte(moveID)))
	return moveFixture{root, source, source + ".doct.json", filepath.Join(root, ".doct", "reviews", name), data}
}

func (f moveFixture) open(t *testing.T, storage string) *Project {
	t.Helper()
	config := fmt.Sprintf(`{"version":1,"storage":%q,"documents":[
		{"path":"plan/notes.md","document_id":%q},
		{"path":"notes.md","document_id":"other"}]}`, storage, moveID)
	writeMoveFile(t, filepath.Join(f.root, Filename), []byte(config))
	p, err := Open(f.root)
	moveOK(t, err)
	t.Cleanup(func() { moveOK(t, p.Close()) })
	return p
}

func TestMigratePreservesReviewAndSource(t *testing.T) {
	f := newMoveFixture(t)
	moveOK(t, os.Chmod(f.adjacent, 0644))
	for _, direction := range []struct{ storage, from, to string }{
		{Shared, f.adjacent, f.shared}, {Adjacent, f.shared, f.adjacent},
	} {
		func() {
			p := f.open(t, direction.storage)
			for _, name := range []string{f.source, filepath.Join(f.root, "notes.md.doct.json"), filepath.Join(f.root, Filename)} {
				info := moveInfo(t, name)
				data, err := os.ReadFile(name)
				moveOK(t, err)
				defer func() {
					checkMoveFile(t, name, data)
					if !os.SameFile(info, moveInfo(t, name)) {
						t.Errorf("replaced %q", name)
					}
				}()
			}
			moveOK(t, p.Migrate(moveID, direction.storage))
			info := moveInfo(t, direction.to)
			if info.Mode().Perm() != 0600 {
				t.Fatalf("published permissions %o", info.Mode().Perm())
			}
			moveOK(t, p.Migrate(moveID, direction.storage))
			if !os.SameFile(info, moveInfo(t, direction.to)) {
				t.Fatal("repeating migration replaced the completed copy")
			}
			checkMoveFile(t, direction.to, f.data)
			checkMoveFile(t, direction.from, nil)
			store, err := p.Store(moveID)
			moveOK(t, err)
			_, got, err := store.Read(nil)
			moveOK(t, err)
			if got.DocumentID != moveID || len(got.History) == 0 || got.Threads[0].Messages[1].Request.To != "sam" || len(got.Threads[0].Suggestions) != 1 {
				t.Fatal("lost identity, history, request or proposal")
			}
		}()
	}
	legacy, err := review.Load(f.source)
	moveOK(t, err)
	if legacy.DocumentID != moveID {
		t.Fatal("single-file client lost the review after moving back")
	}
}

func TestMigratePreservesSubmittedArtifactsAndChecksEvidence(t *testing.T) {
	f := newMoveFixture(t)
	doc := document.Snapshot{Path: f.source, Markdown: []byte("```mermaid\nflowchart LR\nA --> B\n```\n\n![panel](panel.svg)\n")}
	writeMoveFile(t, f.source, doc.Markdown)
	image, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`))
	moveOK(t, err)
	images := asset.Set{"panel.svg": image}
	entries := artifact.Build(doc.Path, doc.Markdown, images).Entries()
	if len(entries) != 2 || entries[0].Kind != "flowchart" || entries[1].Kind != "image" {
		t.Fatalf("missing submission choices: %+v", entries)
	}
	req := review.Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: moveID, Instance: "listener",
		Revision: doc.Revision(), SubmissionID: "artifact-migration", Author: "jo",
	}
	for _, e := range entries {
		target := e.Target
		if e.Kind == "image" {
			target.Kind, target.Image = "region", e.Image
			target.Rect = artifact.Rect{Width: 5000, Height: 5000}
		}
		req.Comments = append(req.Comments, review.DraftComment{
			Target: target, Start: e.Start, Quote: string(doc.Markdown[e.Start:e.End]), Body: "Can we discuss?",
		})
	}
	file := review.NewFile()
	file.DocumentID = moveID
	_, _, err = file.SubmitWithAssets(doc, req, func(int) (string, int) { return "preamble", 0 }, images)
	moveOK(t, err)
	data, err := json.MarshalIndent(file, "", "   ")
	moveOK(t, err)
	writeMoveFile(t, f.adjacent, data)
	moveOK(t, f.open(t, Shared).Migrate(moveID, Shared))
	checkMoveFile(t, f.shared, data)
	checkMoveFile(t, f.adjacent, nil)
	p := f.open(t, Adjacent)
	moveOK(t, p.Migrate(moveID, Adjacent))
	checkMoveFile(t, f.adjacent, data)
	checkMoveFile(t, f.shared, nil)

	// A structurally valid change on the same quoted image still violates
	// the original submission. Neither copy may be published on failure.
	file.Threads[1].Target.Rect.X++
	tampered, err := json.Marshal(file)
	moveOK(t, err)
	writeMoveFile(t, f.adjacent, tampered)
	if err := f.open(t, Shared).Migrate(moveID, Shared); err == nil {
		t.Fatal("migrated a region that did not match delivery evidence")
	}
	checkMoveFile(t, f.adjacent, tampered)
	checkMoveFile(t, f.shared, nil)
	checkMoveFile(t, f.source, doc.Markdown)
}

func TestMigrateModeratedAnswers(t *testing.T) {
	f := newMoveFixture(t)
	doc := document.Snapshot{Path: f.source, Markdown: []byte("~~~doct-question\nversion: 1\nid: safety\nkind: approve\nprompt: Switch now?\n~~~")}
	q, err := question.Parse(string(doc.Markdown))
	moveOK(t, err)
	file := review.NewFile()
	file.DocumentID = moveID
	for i, op := range []string{"edit", "delete", "delete-thread"} {
		answer := &question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: i != 0}}
		req := review.Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: moveID, Instance: "listener",
			Revision: doc.Revision(), SubmissionID: "migration-answer-" + op, Author: "jo",
			Comments: []review.DraftComment{{Quote: q.Quote, Body: "explanation", Answer: answer}},
		}
		_, _, err = file.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		moveOK(t, err)
		index, body := 1, ""
		if op == "delete-thread" {
			index = 0
		} else if op == "edit" {
			body = "updated"
		}
		control := file.Controls(&file.Threads[i], review.Access{})[index]
		_, err = file.Manage(op, control.ID, control.Guard, "", body, review.Access{})
		moveOK(t, err)
	}
	// The source no longer verifies the choices. A migration still carries
	// the original review, including the sender's authorized undo payloads.
	writeMoveFile(t, f.source, []byte("Revised plan\n"))
	data, err := json.MarshalIndent(file, "", "   ")
	moveOK(t, err)
	writeMoveFile(t, f.adjacent, data)
	moveOK(t, f.open(t, Shared).Migrate(moveID, Shared))
	checkMoveFile(t, f.shared, data)
	checkMoveFile(t, f.adjacent, nil)
	moveOK(t, f.open(t, Adjacent).Migrate(moveID, Adjacent))
	checkMoveFile(t, f.adjacent, data)
	checkMoveFile(t, f.shared, nil)

	file.Threads[0].Messages[0].Answer.Value.Data = true
	tampered, err := json.Marshal(file)
	moveOK(t, err)
	writeMoveFile(t, f.adjacent, tampered)
	if err := f.open(t, Shared).Migrate(moveID, Shared); err == nil {
		t.Fatal("migrated a substituted answer after the source changed")
	}
	checkMoveFile(t, f.adjacent, tampered)
	checkMoveFile(t, f.shared, nil)
}

func TestMigrationRejectsWrongOriginalImage(t *testing.T) {
	f := newMoveFixture(t)
	doc := document.Snapshot{Path: f.source, Markdown: []byte("<!-- id: panel -->\n![View](one.svg)\n")}
	writeMoveFile(t, f.source, doc.Markdown)
	idx := artifact.Build(doc.Path, doc.Markdown, nil)
	target := idx.Entries()[0].Target
	a, err := idx.Select(target, doc.Revision())
	moveOK(t, err)
	file := review.NewFile()
	file.DocumentID = moveID
	th, err := file.AddTarget(a, target, "Lee", "Which field?")
	moveOK(t, err)
	th.Target.Artifact.Key = "id:other"
	data, err := json.Marshal(file)
	moveOK(t, err)
	writeMoveFile(t, f.adjacent, data)
	if err := f.open(t, Shared).Migrate(moveID, Shared); err == nil {
		t.Fatal("migrated a reference absent from its reviewed revision")
	}
	checkMoveFile(t, f.adjacent, data)
	checkMoveFile(t, f.shared, nil)
}

func TestMigrationRefusesConflicts(t *testing.T) {
	foreign := []byte(`{"version":1,"document_id":"other","threads":[]}`)
	invalid := []byte(`{"version":1,"document_id":"Plan_A","threads":[null]}`)
	for _, tc := range []struct {
		name        string
		old, chosen []byte
		useOriginal bool
	}{
		{"both missing", nil, nil, false},
		{"wrong original ID", foreign, nil, false},
		{"wrong selected ID", nil, foreign, false},
		{"identical wrong ID", foreign, foreign, false},
		{"invalid original", invalid, nil, false},
		{"invalid selected", nil, invalid, false},
		{"identical malformed", invalid, invalid, false},
		{"competing history", nil, []byte(`{"version":1,"document_id":"Plan_A","threads":[]}`), true},
		{"same JSON different bytes", nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMoveFixture(t)
			p := f.open(t, Shared)
			if tc.useOriginal {
				tc.old = f.data
				if tc.chosen == nil {
					tc.chosen = bytes.TrimSpace(f.data)
				}
			} else if tc.old == nil {
				moveOK(t, os.Remove(f.adjacent))
			} else {
				writeMoveFile(t, f.adjacent, tc.old)
			}
			if tc.chosen != nil {
				writeMoveFile(t, f.shared, tc.chosen)
			}
			if err := p.Migrate(moveID, Shared); err == nil {
				t.Fatal("migration chose an unverified copy")
			}
			checkMoveFile(t, f.adjacent, tc.old)
			checkMoveFile(t, f.shared, tc.chosen)
		})
	}
}

func TestMigrationScopeAndRename(t *testing.T) {
	f := newMoveFixture(t)
	t.Run("already adjacent", func(t *testing.T) {
		p := f.open(t, Adjacent)
		moveOK(t, p.Migrate(moveID, Adjacent))
		checkMoveFile(t, filepath.Join(f.root, ".doct"), nil)
	})
	t.Run("excluded", func(t *testing.T) {
		config := []byte(`{"version":1,"storage":"project","exclude":["PLAN"],"documents":[
			{"path":"plan/notes.md","document_id":"Plan_A"},
			{"path":"notes.md","document_id":"other"}]}`)
		writeMoveFile(t, filepath.Join(f.root, Filename), config)
		p, err := Open(f.root)
		moveOK(t, err)
		defer p.Close()
		if err := p.Migrate(moveID, Shared); err == nil {
			t.Fatal("moved an excluded review")
		}
		checkMoveFile(t, f.adjacent, f.data)
		checkMoveFile(t, filepath.Join(f.root, ".doct"), nil)
	})
	moveOK(t, f.open(t, Shared).Migrate(moveID, Shared))
	renamed := filepath.Join(f.root, "new.md")
	moveOK(t, os.Rename(f.source, renamed))
	config := []byte(`{"version":1,"storage":"adjacent","documents":[{"path":"new.md","document_id":"Plan_A"}]}`)
	writeMoveFile(t, filepath.Join(f.root, Filename), config)
	p, err := Open(f.root)
	moveOK(t, err)
	defer p.Close()
	moveOK(t, p.Migrate(moveID, Adjacent))
	checkMoveFile(t, renamed+".doct.json", f.data)
	checkMoveFile(t, f.adjacent, nil)
	checkMoveFile(t, f.shared, nil)
}

func TestMigrationRefusesPendingSync(t *testing.T) {
	f := newMoveFixture(t)
	p := f.open(t, Shared)
	marker := review.SyncMarker("exchange", "directory", f.source)
	name := review.JournalPath(f.source, "", false)
	writeMoveFile(t, name, marker)
	if err := p.Migrate(moveID, Shared); !errors.Is(err, review.ErrSyncPending) {
		t.Fatalf("expected sync recovery instead of migration: %v", err)
	}
	checkMoveFile(t, name, marker)
	checkMoveFile(t, f.adjacent, f.data)
	checkMoveFile(t, f.shared, nil)
}

func TestMigrationRefusesEitherJournal(t *testing.T) {
	for _, shared := range []bool{false, true} {
		for _, storage := range []string{Shared, Adjacent} {
			t.Run(fmt.Sprintf("%s/shared-marker=%t", storage, shared), func(t *testing.T) {
				f := newMoveFixture(t)
				p := f.open(t, storage)
				writeMoveFile(t, f.shared, f.data)
				name := filepath.Join(f.root, review.JournalPath("plan/notes.md", moveID, shared))
				marker := []byte("pending acceptance")
				writeMoveFile(t, name, marker)
				if err := p.Migrate(moveID, storage); err == nil {
					t.Fatal("completed migration during recovery")
				}
				checkMoveFile(t, name, marker)
				checkMoveFile(t, f.adjacent, f.data)
				checkMoveFile(t, f.shared, f.data)
			})
		}
	}
}

// Git normally passes temporary names. When explicitly given a project file
// as OURS, the driver must also recognize its same-stem acceptance journal.
func TestMigrationPreservesGitJournalProtection(t *testing.T) {
	f := newMoveFixture(t)
	p := f.open(t, Shared)
	moveOK(t, p.Migrate(moveID, Shared))
	base, theirs := filepath.Join(f.root, "base"), filepath.Join(f.root, "theirs")
	writeMoveFile(t, base, f.data)
	other, err := review.DecodeShared(f.data)
	moveOK(t, err)
	moveOK(t, other.Threads[0].Reply("Sam", "checked"))
	data, err := json.Marshal(other)
	moveOK(t, err)
	writeMoveFile(t, theirs, data)
	marker := filepath.Join(f.root, review.JournalPath("plan/notes.md", moveID, true))
	writeMoveFile(t, marker, []byte("pending"))
	if err := review.Merge(base, f.shared, theirs); err == nil {
		t.Fatal("merge ignored a pending project acceptance")
	}
	checkMoveFile(t, f.shared, f.data)
	checkMoveFile(t, marker, []byte("pending"))
	moveOK(t, os.Remove(marker))
	moveOK(t, review.Merge(base, f.shared, theirs))
	checkMoveFile(t, base, f.data)
	checkMoveFile(t, theirs, data)
	store, err := p.Store(moveID)
	moveOK(t, err)
	_, got, err := store.Read(nil)
	moveOK(t, err)
	messages := got.Threads[0].Messages
	if got.DocumentID != moveID || messages[len(messages)-1].Body != "checked" {
		t.Fatal("merge failed to preserve the contribution and its review ID")
	}
}
