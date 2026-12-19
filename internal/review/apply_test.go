//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func propose(t *testing.T, doc document.Snapshot, start int, quote, replacement string) Suggestion {
	t.Helper()
	a, err := anchor.Select(doc.Markdown, doc.Revision(), quote, &start)
	if err != nil {
		t.Fatal(err)
	}
	var s *Suggestion
	if err := Update(doc, func(f *File) error {
		thread, err := f.Add(a, "reader", "What about this?")
		if err != nil {
			return err
		}
		s, err = thread.Suggest(a, "author", replacement)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return *s
}

func TestAcceptPreservesSelectionAndHistory(t *testing.T) {
	doc := storeDocument(t)
	const prefix = "café\r\n**"
	doc.Markdown = []byte(prefix + "café**  \r\nEnd")
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(doc.Path, 0751); err != nil {
		t.Fatal(err)
	}
	s := propose(t, doc, len(prefix), "café", "tea\nwith milk")
	if err := Update(doc, func(f *File) error {
		thread := &f.Threads[0]
		if err := thread.Reply("another", "agreed"); err != nil {
			return err
		}
		thread.SetResolved(true)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := Accept(doc.Path, s.ID, doc.Revision())
	s.Status = "accepted"
	s.AppliedRevision = digest([]byte(prefix + s.Replacement + "**  \r\nEnd"))
	if err != nil || got != s {
		t.Fatalf("accepted %+v, %v", got, err)
	}
	if old, err := io.ReadAll(reader); err != nil || !bytes.Equal(old, doc.Markdown) {
		t.Fatalf("changed open file in place: %q, %v", old, err)
	}
	info, err := os.Stat(doc.Path)
	if err != nil || info.Mode().Perm() != 0751 {
		t.Fatalf("changed permissions: %v, %v", info, err)
	}
	if got := string(storeBytes(t, doc.Path)); got != prefix+s.Replacement+"**  \r\nEnd" {
		t.Fatalf("wrong replacement: %q", got)
	}
	want.Threads[0].Suggestions[0] = s
	want.Version = 7
	if file, err := Load(doc.Path); err != nil || !reflect.DeepEqual(file, want) {
		t.Fatalf("changed discussion: %+v, %v", file, err)
	}
	if _, err := Accept(doc.Path, s.ID, ""); err == nil {
		t.Fatal("accepted a completed suggestion twice")
	}
	storeFiles(t, filepath.Dir(doc.Path), "notes", "notes.doct.json")
}

func TestAcceptChecksOriginalArtifactBeforePublishing(t *testing.T) {
	for _, reviewed := range []string{"before", "after"} {
		t.Run(reviewed, func(t *testing.T) {
			doc := storeDocument(t)
			title, replacement := "Plan", "Draft"
			if reviewed == "after" {
				title, replacement = replacement, title
			}
			doc.Markdown = []byte(strings.Replace(regionSource, "Plan", title, 1))
			if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
				t.Fatal(err)
			}
			s := propose(t, doc, 2, title, replacement)
			f, err := Load(doc.Path)
			if err != nil {
				t.Fatal(err)
			}
			a, target := regionEvidence()
			a.Start++
			if _, err := f.AddTarget(a, target, "Lee", "private"); err != nil {
				t.Fatal(err)
			}
			before := storedDiscussion(t, f)
			if err := os.WriteFile(doc.Path+sidecarSuffix, before, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Accept(doc.Path, s.ID, doc.Revision()); err == nil {
				t.Fatal("accepted despite inconsistent evidence on the reviewed revision")
			}
			if !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) || !bytes.Equal(storeBytes(t, doc.Path+sidecarSuffix), before) {
				t.Fatal("failed acceptance changed source or review")
			}
			storeFiles(t, filepath.Dir(doc.Path), "notes", "notes.doct.json")
		})
	}
}

func TestAcceptRefusesMovedThreadButFinishesPublishedEdit(t *testing.T) {
	doc := storeDocument(t)
	doc.Markdown = []byte("café\r\ncafé")
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	s := propose(t, doc, len("café\r\n"), "café", "")
	if err := Update(doc, func(f *File) error {
		first := 0
		a, err := anchor.Select(doc.Markdown, doc.Revision(), "café", &first)
		if err != nil {
			return err
		}
		return f.Reattach(&f.Threads[0], a)
	}); err != nil {
		t.Fatal(err)
	}
	history := storeBytes(t, doc.Path+sidecarSuffix)
	if _, err := Accept(doc.Path, s.ID, ""); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted a moved proposal: %v", err)
	}
	if !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) || !bytes.Equal(storeBytes(t, doc.Path+sidecarSuffix), history) {
		t.Fatal("refusing a moved proposal changed the source or decision")
	}

	// An older writer could have published this edit before interruption.
	// Once proven, finish recording it without rewriting either occurrence.
	tx, markdown, _ := stagedAcceptance(t, doc, s, "café\r\n")
	if err := tx.publish(markdown, &tx.source); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(doc.Path, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	file, err := Load(doc.Path)
	if err != nil || file.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatalf("interrupted decision not recorded: %v", err)
	}
	if err := tx.source.check(); err != nil {
		t.Fatalf("rewrote published Markdown: %v", err)
	}
}

func TestAcceptRequiresExactProposal(t *testing.T) {
	for _, cause := range []string{"guard", "stale", "manual replacement", "wrong quote", "wrong start", "rejected", "corrupt review"} {
		t.Run(cause, func(t *testing.T) {
			doc := storeDocument(t)
			s := propose(t, doc, 0, "café", "tea")
			review := doc.Path + sidecarSuffix
			guard := ""
			var err error
			switch cause {
			case "guard":
				guard = digest([]byte("other"))
			case "stale", "manual replacement":
				text := "café\r\nmore"
				if cause == "manual replacement" {
					text = "tea\r\n"
				}
				err = os.WriteFile(doc.Path, []byte(text), 0600)
			case "corrupt review":
				err = os.WriteFile(review, append(storeBytes(t, review), []byte("{}")...), 0600)
			default:
				err = Update(doc, func(f *File) error {
					p := &f.Threads[0].Suggestions[0]
					switch cause {
					case "wrong quote":
						p.Anchor.Quote = "CAFE"
					case "wrong start":
						p.Anchor.Start = 99999
					case "rejected":
						return p.Reject()
					}
					return nil
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			before, history := storeBytes(t, doc.Path), storeBytes(t, review)
			if _, err := Accept(doc.Path, s.ID, guard); err == nil {
				t.Fatal("accepted unsafe proposal")
			}
			if !bytes.Equal(before, storeBytes(t, doc.Path)) || !bytes.Equal(history, storeBytes(t, review)) {
				t.Fatal("rejected proposal changed the document or review")
			}
			storeFiles(t, filepath.Dir(doc.Path), "notes", "notes.doct.json")
		})
	}
}

func TestAcceptRejectsUnsafeFiles(t *testing.T) {
	for _, suffix := range []string{"", sidecarSuffix, intentSuffix} {
		for _, kind := range []string{"symlink", "fifo"} {
			t.Run(kind+suffix, func(t *testing.T) {
				doc := storeDocument(t)
				s := propose(t, doc, 0, "café", "tea")
				name := doc.Path + suffix
				target := filepath.Join(t.TempDir(), "target")
				if suffix == intentSuffix {
					if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Rename(name, target); err != nil {
					t.Fatal(err)
				}
				data := storeBytes(t, target)
				var err error
				if kind == "symlink" {
					err = os.Symlink(target, name)
				} else {
					err = syscall.Mkfifo(name, 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
				before, err := os.Lstat(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := Accept(doc.Path, s.ID, ""); err == nil {
					t.Fatal("accepted through a nonregular file")
				}
				after, err := os.Lstat(name)
				if err != nil || !os.SameFile(before, after) || !bytes.Equal(data, storeBytes(t, target)) {
					t.Fatalf("replaced %s or modified target: %v", kind, err)
				}
			})
		}
	}
}

func TestAcceptConcurrentEdits(t *testing.T) {
	doc := storeDocument(t)
	a := propose(t, doc, 0, "café", "tea")
	b := propose(t, doc, 0, "café", "milk")
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{a.ID, b.ID} {
		go func() {
			<-start
			_, err := Accept(doc.Path, id, "")
			results <- err
		}()
	}
	close(start)
	reply := Update(doc, func(f *File) error { return f.Threads[0].Reply("reader", "new reply") })
	first, second := <-results, <-results
	if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), ErrRevisionChanged) {
		t.Fatalf("expected one winner and one stale edit: %v, %v", first, second)
	}
	if reply != nil && !errors.Is(reply, ErrRevisionChanged) {
		t.Fatal(reply)
	}
	f, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	messages := f.Threads[0].Messages
	if (len(messages) == 2 && messages[1].Body == "new reply") != (reply == nil) {
		t.Fatalf("lost or unexpected reply: %v, %v", messages, reply)
	}
	text := string(storeBytes(t, doc.Path))
	if text != a.Replacement+"\r\n" && text != b.Replacement+"\r\n" {
		t.Fatalf("unexpected winning edit: %q", text)
	}
	for _, th := range f.Threads {
		p := th.Suggestions[0]
		expected := "pending"
		if text == p.Replacement+"\r\n" {
			expected = "accepted"
		}
		if p.Status != expected {
			t.Fatalf("inconsistent result: %+v", p)
		}
	}
}

// Stop the real publication protocol between filesystem operations. No failed
// I/O timing assumptions, process-wide hooks or file permission tricks.
func stagedAcceptance(t *testing.T, doc document.Snapshot, s Suggestion, edited string) (*acceptance, *stagedFile, *stagedFile) {
	t.Helper()
	return stageAcceptance(t, doc, s, edited, false)
}

// A legacy journal, as written by v0.19.0 and earlier, commits to an
// acceptance without an applied revision or version upgrade.
func stageAcceptance(t *testing.T, doc document.Snapshot, s Suggestion, edited string, legacy bool) (*acceptance, *stagedFile, *stagedFile) {
	t.Helper()
	source, err := readRegular(doc.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	file, review, err := load(doc.Path+sidecarSuffix, false)
	if err != nil {
		t.Fatal(err)
	}
	file.Threads[0].Suggestions[0].Status = "accepted"
	if !legacy {
		file.Threads[0].Suggestions[0].AppliedRevision = digest([]byte(edited))
		file.Version = max(file.Version, 7)
	}
	accepted, err := encodeReview(&file)
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.Split(doc.Path)
	tmp := func(data []byte, mode os.FileMode) *stagedFile {
		f, err := stage(dir, data, mode)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(f.discard)
		return &f
	}
	markdown, sidecar := tmp([]byte(edited), source.info.Mode().Perm()), tmp(accepted, 0600)
	tx := &acceptance{writeSet: writeSet{source: source, review: review}}
	if err := tx.record(acceptIntent{
		ID: s.ID, Before: doc.Revision(), After: digest(markdown.data),
		Pending: digest(review.data), Accepted: digest(sidecar.data),
	}, markdown.info); err != nil {
		t.Fatal(err)
	}
	return tx, markdown, sidecar
}

func TestAcceptKeepsUnpublishedEditPrivate(t *testing.T) {
	doc := storeDocument(t)
	dir := filepath.Dir(doc.Path)
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(doc.Path, 0644); err != nil {
		t.Fatal(err)
	}
	s := propose(t, doc, 0, "café", "private")
	tx, markdown, sidecar := stagedAcceptance(t, doc, s, "private\r\n")
	parent, err := os.Stat(filepath.Dir(markdown.name))
	if err != nil {
		t.Fatal(err)
	}
	if markdown.info.Mode().Perm()&0077 != 0 && parent.Mode().Perm()&0011 != 0 {
		t.Errorf("unpublished proposal accessible via %q: file %s, parent %s", markdown.name, markdown.info.Mode(), parent.Mode())
	}
	if err := os.WriteFile(doc.Path, []byte("editor save"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := tx.publish(markdown, &tx.source); !errors.Is(err, ErrRevisionChanged) {
		t.Fatalf("expected stale source, got %v", err)
	}
	if err := tx.clear(); err != nil {
		t.Fatal(err)
	}
	markdown.discard()
	sidecar.discard()
	if string(storeBytes(t, doc.Path)) != "editor save" || !bytes.Equal(storeBytes(t, tx.review.name), tx.review.data) {
		t.Fatal("failed publication replaced source or review")
	}
	storeFiles(t, dir, "notes", "notes.doct.json")
}

func TestAcceptStagingPreservesSymlinkParent(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	child := filepath.Join(realDir, "child")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	doc := document.Snapshot{Path: root + "/link/../notes", Markdown: []byte("old")}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0644); err != nil {
		t.Fatal(err)
	}
	s := propose(t, doc, 0, "old", "new")
	if _, err := Accept(doc.Path, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := string(storeBytes(t, filepath.Join(realDir, "notes"))); got != "new" {
		t.Fatalf("wrong destination: %q", got)
	}
	storeFiles(t, root, "link", "real")
	storeFiles(t, realDir, "child", "notes", "notes.doct.json")
}

func TestAcceptRecoversExactPublication(t *testing.T) {
	for phase := range 6 {
		legacy := phase >= 3
		phase := phase % 3
		t.Run(fmt.Sprintf("%d renames legacy %t", phase, legacy), func(t *testing.T) {
			doc := storeDocument(t)
			s := propose(t, doc, 0, "café", "")
			tx, markdown, sidecar := stageAcceptance(t, doc, s, "\r\n", legacy)
			if phase > 0 {
				if err := tx.publish(markdown, &tx.source); err != nil {
					t.Fatal(err)
				}
				if _, err := Accept(doc.Path, s.ID, doc.Revision()); !errors.Is(err, ErrRevisionChanged) {
					t.Fatalf("ignored stale guard during recovery: %v", err)
				}
			}
			if phase > 1 {
				if err := tx.publish(sidecar, &tx.review); err != nil {
					t.Fatal(err)
				}
			}
			markdown.discard()
			sidecar.discard()
			if err := Update(doc, func(f *File) error { return f.Threads[0].Reply("a", "interloper") }); err == nil {
				t.Fatal("updated review during interrupted acceptance")
			}
			if _, err := Accept(doc.Path, s.ID, ""); err != nil {
				t.Fatal(err)
			}
			file, err := Load(doc.Path)
			if err != nil || file.Threads[0].Suggestions[0].Status != "accepted" || string(storeBytes(t, doc.Path)) != "\r\n" {
				t.Fatalf("incomplete recovery: %+v, %v", file, err)
			}
			// A pre-upgrade journal finishes only the legacy decision.
			want, version := digest([]byte("\r\n")), 7
			if legacy {
				want, version = "", 1
			}
			if got := file.Threads[0].Suggestions[0].AppliedRevision; got != want || file.Version != version {
				t.Fatalf("recovered applied revision %q in v%d, want %q in v%d", got, file.Version, want, version)
			}
			if info, err := os.Stat(doc.Path); err != nil || phase > 0 && !os.SameFile(info, tx.source.info) {
				t.Fatalf("rewrote published Markdown: %v", err)
			}
			storeFiles(t, filepath.Dir(doc.Path), "notes", "notes.doct.json")
		})
	}
}

func TestAcceptSubmittedReplyReview(t *testing.T) {
	for _, mode := range []string{"accept", "recover", "recover legacy"} {
		t.Run(mode, func(t *testing.T) {
			doc := storeDocument(t)
			s := propose(t, doc, 0, "café", "tea")
			req := Submission{
				ReviewID: storageReview, SubmissionID: storageSend, Author: "Ada",
				Revision: doc.Revision(), Instance: "listener",
			}
			var receipt Receipt
			if err := Update(doc, func(f *File) error {
				req.DocumentID = f.DocumentID
				req.Replies = []DraftReply{inspectedReply(f, 0, 0, "Why tea?")}
				var err error
				receipt, _, err = f.Submit(doc, req, nil)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			const edited = "tea\r\n"
			wantVersion, wantRevision := 7, digest([]byte(edited))
			if mode != "accept" {
				legacy := mode == "recover legacy"
				if legacy {
					wantVersion, wantRevision = 6, ""
				}
				tx, source, _ := stageAcceptance(t, doc, s, edited, legacy)
				if err := tx.publish(source, &tx.source); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Accept(doc.Path, s.ID, ""); err != nil {
				t.Fatal(err)
			}
			f, err := Load(doc.Path)
			if err != nil {
				t.Fatal(err)
			}
			got := f.Threads[0].Suggestions[0]
			if f.Version != wantVersion || got.Status != "accepted" || got.AppliedRevision != wantRevision || string(storeBytes(t, doc.Path)) != edited {
				t.Fatalf("wrong decision after publication: v%d %+v", f.Version, got)
			}
			replay, write, err := f.Submit(document.Snapshot{}, req, nil)
			if err != nil || write || !reflect.DeepEqual(replay, receipt) {
				t.Fatalf("lost reply after publication: %+v, write=%t, err=%v", replay, write, err)
			}
		})
	}
}

func TestAcceptInterruptedWithDesignAnswer(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy journal %t", legacy), func(t *testing.T) {
			doc := document.Snapshot{Path: filepath.Join(t.TempDir(), "plan.md"), Markdown: []byte(historyFence)}
			if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
				t.Fatal(err)
			}
			const edited = "Revised design\n"
			var req Submission
			var receipt Receipt
			var proposal *Suggestion
			if err := Update(doc, func(f *File) error {
				req, receipt = submitHistoryChoice(t, f, doc, mergePresentationA, "Private decision")
				th := &f.Threads[0]
				var err error
				proposal, err = th.Suggest(th.Anchor, "Bo", edited)
				if err != nil {
					return err
				}
				mergeAction(t, f, "delete", th.Messages[0].ID, "")
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			tx, source, _ := stageAcceptance(t, doc, *proposal, edited, legacy)
			if err := tx.publish(source, &tx.source); err != nil {
				t.Fatal(err)
			}
			got, err := Accept(doc.Path, proposal.ID, "")
			if legacy {
				// Only releases predating applied revisions could have
				// written a legacy journal. None could read this review.
				if err == nil || !bytes.Equal(storeBytes(t, tx.review.name), tx.review.data) ||
					!bytes.Equal(storeBytes(t, tx.marker.name), tx.marker.data) {
					t.Fatal("accepted an impossible legacy decision on a v8 review")
				}
				return
			}
			if err != nil || got.Status != "accepted" || got.AppliedRevision != digest([]byte(edited)) {
				t.Fatalf("lost applied revision on recovery: %v", err)
			}
			f, err := Load(doc.Path)
			if err != nil || f.Version != 8 || !f.Threads[0].Messages[0].Deleted || f.Threads[0].Messages[0].Answer != nil {
				t.Fatalf("recovery changed the answer's visibility or version: %v", err)
			}
			checkHistoryReceipt(t, &f, req, receipt)
			mergeAction(t, &f, "undo", f.Threads[0].Messages[0].ID, "")
			if !reflect.DeepEqual(f.Threads[0].Messages[0].Answer, req.Comments[0].Answer) ||
				f.Threads[0].Suggestions[0] != got || string(storeBytes(t, doc.Path)) != edited {
				t.Fatal("undo lost the original answer or rolled back the accepted edit")
			}
		})
	}
}

func TestInterruptedAcceptanceBlocksRecoveryChanges(t *testing.T) {
	doc := storeDocument(t)
	s := propose(t, doc, 0, "café", "tea")
	var action Control
	if err := Update(doc, func(f *File) error {
		th := &f.Threads[0]
		c := f.Controls(th, Access{})[1]
		if _, err := f.Manage("delete", c.ID, c.Guard, "", "", Access{}); err != nil {
			return err
		}
		action = f.Controls(th, Access{})[1]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tx, source, review := stagedAcceptance(t, doc, s, "tea\r\n")
	if err := tx.publish(source, &tx.source); err != nil {
		t.Fatal(err)
	}
	review.discard()
	doc.Markdown = []byte("tea\r\n")
	for _, op := range []string{"purge", "undo"} {
		err := Update(doc, func(f *File) error {
			undo := ""
			if op == "undo" {
				undo = action.Undo
			}
			_, err := f.Manage(op, action.ID, action.Guard, undo, "", Access{})
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "interrupted acceptance") ||
			!bytes.Equal(storeBytes(t, tx.review.name), tx.review.data) || !bytes.Equal(storeBytes(t, tx.marker.name), tx.marker.data) {
			t.Fatalf("%s did not preserve interrupted acceptance: %v", op, err)
		}
	}
	if _, err := Accept(doc.Path, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := Update(doc, func(f *File) error {
		_, err := f.Manage("undo", action.ID, action.Guard, action.Undo, "", Access{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Threads[0].Suggestions[0].Status != "accepted" || f.Threads[0].Messages[0].Body != "What about this?" || string(storeBytes(t, doc.Path)) != "tea\r\n" {
		t.Fatal("discussion undo rolled back or reapplied suggestion acceptance")
	}
}

func TestAcceptRejectsDamagedEvidence(t *testing.T) {
	for phase := range 3 {
		t.Run(fmt.Sprintf("%d renames", phase), func(t *testing.T) {
			doc := storeDocument(t)
			s := propose(t, doc, 0, "café", "tea")
			tx, markdown, sidecar := stagedAcceptance(t, doc, s, "tea\r\n")
			if phase > 0 {
				if err := tx.publish(markdown, &tx.source); err != nil {
					t.Fatal(err)
				}
			}
			if phase > 1 {
				if err := tx.publish(sidecar, &tx.review); err != nil {
					t.Fatal(err)
				}
			}
			markdown.discard()
			sidecar.discard()

			var saved acceptIntent
			if err := json.Unmarshal(tx.marker.data, &saved); err != nil {
				t.Fatal(err)
			}
			current := fileIdentity(tx.source.info)
			dev, rest, _ := strings.Cut(current, ":")
			inode, _, _ := strings.Cut(rest, ":")
			for _, tc := range []struct {
				name, identity, pending string
				damaged                 bool
			}{
				{name: "malformed", identity: "broken"},
				{name: "identical", identity: current},
				{name: "same inode", identity: dev + ":" + inode + ":42"},
				{name: "different device", identity: "1" + dev + ":10:42"},
				{name: "noncanonical inode", identity: dev + ":010:42"},
				{name: "overflow timestamp", identity: dev + ":10:9223372036854775808"},
				{name: "changed identity", identity: dev + ":10:42", damaged: true},
				{name: "pending malformed", pending: "broken"},
				{name: "pending identical", pending: saved.Accepted},
				{name: "pending changed", pending: digest([]byte("other review")), damaged: true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					bad := saved
					switch {
					case tc.pending != "":
						bad.Pending = tc.pending
					case phase == 0:
						bad.EditedFile = tc.identity
					default:
						bad.OriginalFile = tc.identity
					}
					if !tc.damaged {
						// Even a checksummed marker must be internally consistent.
						bad.Checksum = bad.checksum()
					}
					data, err := json.Marshal(bad)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(tx.marker.name, data, 0600); err != nil {
						t.Fatal(err)
					}
					if _, err := Accept(doc.Path, s.ID, ""); err == nil {
						t.Fatal("resumed with corrupt recovery evidence")
					}
					if !bytes.Equal(storeBytes(t, doc.Path), tx.source.data) ||
						!bytes.Equal(storeBytes(t, tx.review.name), tx.review.data) ||
						!bytes.Equal(storeBytes(t, tx.marker.name), data) {
						t.Fatal("replaced source, review or damaged journal")
					}
				})
			}
		})
	}
}

func TestAcceptRejectsJournalPaths(t *testing.T) {
	doc := storeDocument(t)
	s := propose(t, doc, 0, "café", "juice")
	tx, _, _ := stagedAcceptance(t, doc, s, "juice\r\n")
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := []byte(fmt.Sprintf(`{"path":%q,%s`, other, tx.marker.data[1:]))
	if err := os.WriteFile(tx.marker.name, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(doc.Path, s.ID, ""); err == nil {
		t.Fatal("trusted a journal with an unexpected path")
	}
	if !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) || !bytes.Equal(storeBytes(t, tx.review.name), tx.review.data) ||
		!bytes.Equal(storeBytes(t, tx.marker.name), bad) || string(storeBytes(t, other)) != "untouched" {
		t.Fatal("changed files while handling a malformed journal")
	}
}

func TestAcceptPreservesInterveningWrites(t *testing.T) {
	for _, cause := range []string{"independent replacement", "later editor save", "discussion", "forged result"} {
		t.Run(cause, func(t *testing.T) {
			doc := storeDocument(t)
			s := propose(t, doc, 0, "café", "juice")
			edited := "juice\r\n"
			if cause == "forged result" {
				edited += "extra"
			}
			tx, markdown, sidecar := stagedAcceptance(t, doc, s, edited)
			if cause != "independent replacement" {
				if err := tx.publish(markdown, &tx.source); err != nil {
					t.Fatal(err)
				}
			}
			// An editor can save different bytes without a size or mtime change.
			save := func(f diskFile, data []byte) {
				if err := os.WriteFile(f.name, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(f.name, f.info.ModTime(), f.info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			switch cause {
			case "independent replacement":
				save(tx.source, []byte(edited))
				if err := tx.publish(markdown, &tx.source); !errors.Is(err, ErrRevisionChanged) {
					t.Fatalf("missed last-moment source save: %v", err)
				}
			case "later editor save":
				save(tx.source, []byte("other\r\n"))
			case "discussion":
				save(tx.review, bytes.Replace(tx.review.data, []byte("What"), []byte("When"), 1))
			}
			if cause == "later editor save" || cause == "discussion" {
				if err := tx.publish(sidecar, &tx.review); err == nil {
					t.Fatal("published over an intervening edit")
				}
			}
			before, history := storeBytes(t, doc.Path), storeBytes(t, tx.review.name)
			if _, err := Accept(doc.Path, s.ID, ""); err == nil {
				t.Fatal("inferred acceptance from an unrelated save")
			}
			if !bytes.Equal(before, storeBytes(t, doc.Path)) || !bytes.Equal(history, storeBytes(t, tx.review.name)) ||
				!bytes.Equal(tx.marker.data, storeBytes(t, tx.marker.name)) {
				t.Fatal("overwrote intervening edits or discarded recovery evidence")
			}
		})
	}
}
