//go:build linux || darwin

package e2e

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Decode the public catalog independently of the files doct uses to store it.
type savedPresentation struct {
	ReviewID            string `json:"review_id"`
	DocumentID          string `json:"document_id"`
	Title, Author, Path string
	Temporary, Archived bool
}

func saved(p *livePresentation) savedPresentation {
	return savedPresentation{p.ReviewID, p.DocumentID, p.Title, p.Author, p.Path, p.Temporary, false}
}

func sessionProject(t *testing.T) draft {
	t.Helper()
	isolatePresentation(t)
	return draft{dir: localProjectDir(t)}
}

func checkSessions(t *testing.T, d draft, want ...savedPresentation) {
	t.Helper()
	list := decode[struct{ Sessions []savedPresentation }](t, d.ok(t, "sessions", "--json"))
	if len(list.Sessions) != len(want) {
		t.Fatalf("sessions: got %+v, want %+v", list.Sessions, want)
	}
	for _, session := range want {
		if !slices.Contains(list.Sessions, session) {
			t.Fatalf("missing %+v in %+v", session, list.Sessions)
		}
	}
}

func (s savedPresentation) archive(t *testing.T, d draft) savedPresentation {
	t.Helper()
	s.Archived = true
	if got := decode[savedPresentation](t, d.ok(t, "archive", s.ReviewID, "--json")); got != s {
		t.Fatalf("archived %+v, want %+v", got, s)
	}
	return s
}

func (s savedPresentation) promote(t *testing.T, d draft, name string) savedPresentation {
	t.Helper()
	s.Path, s.Temporary = filepath.Join(d.dir, name, "review.md"), false
	if got := decode[savedPresentation](t, d.ok(t, "promote", s.ReviewID, name, "--json")); got != s {
		t.Fatalf("promoted %+v, want %+v", got, s)
	}
	return s
}

func (s savedPresentation) checkPair(t *testing.T, source, review string) {
	t.Helper()
	d, name := draft{dir: filepath.Dir(s.Path)}, filepath.Base(s.Path)
	if d.contents(t, name) != source || d.contents(t, name+".doct.json") != review {
		t.Fatalf("source or review bytes changed at %s", s.Path)
	}
}

func TestPresentationSessionIdentity(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "Discuss storage.")
	initial := d.json(t, "comment", path, "--quote", "storage", "--body", "Shared", "--json")
	before := d.contents(t, path+".doct.json")
	first := startPresentation(t, d, "", "present", path, "--title", "Plan", "--author", "Ada")
	if first.DocumentID != initial.DocumentID || first.Temporary || d.contents(t, path+".doct.json") != before {
		t.Fatal("presentation did not keep the existing discussion in place")
	}
	first.submit(t, "first-plan-finished", "Jo", "", true)
	first.stop(t)
	second := startPresentation(t, d, "", "present", path, "--persistent", "--title", "Plan", "--author", "Ada")
	one, two := saved(first), saved(second)
	if one.ReviewID == two.ReviewID || one.DocumentID != two.DocumentID || one.Path != two.Path || first.Revision != second.Revision {
		t.Fatalf("expected two presentations of one document: %+v, %+v", one, two)
	}
	v := second.snapshot(t)
	if v.Presentation.Finished || v.Presentation.Cursor != 0 || len(v.Threads) != 1 || v.Threads[0].ID != initial.Thread.ID {
		t.Fatalf("new presentation inherited finish or lost discussion: %+v", v)
	}
	second.submit(t, "second-plan-feedback", "Jo", "Another round", false)
	second.stop(t)
	contains(t, d.ok(t, "sessions"), one.ReviewID, two.ReviewID, "Plan")
	for _, selector := range []string{one.Title, one.Path, one.ReviewID[:12]} {
		rejectPresentation(t, d, "", "resume", selector, "--json")
	}
	archived := one.archive(t, d)
	d.reject(t, "cleanup", one.ReviewID, "--json")
	d.reject(t, "promote", one.ReviewID, "other", "--json")
	d.absentLocal(t, "other")
	checkSessions(t, d, archived, two)
	resumed := startPresentation(t, d, "", "resume", one.ReviewID)
	if got := resumed.snapshot(t).Presentation; !got.Finished || got.Cursor != 1 || got.ReviewID != one.ReviewID {
		t.Fatalf("finished presentation changed on resume: %+v", got)
	}
	checkSessions(t, d, one, two)
	resumed.stop(t)
	d.check(t, true)
}

func TestPresentationResumeAfterKill(t *testing.T) {
	d := sessionProject(t)
	p := startPresentation(t, d, "Discuss storage.", "present", "--author", "Ada", "--title", "Storage")
	id := p.ReviewID
	for _, args := range [][]string{{"resume", id}, {"archive", id}, {"promote", id, "saved"}, {"cleanup", id}} {
		rejectPresentation(t, d, "", append(args, "--json")...)
	}
	d.absentLocal(t, "saved")
	posted := p.submit(t, "committed-before-kill", "Jo", "", false, presentationComment{Start: 8, Quote: "storage", Body: "Why?"})
	delayed := p.batch("delayed-after-kill", "Jo", "old instance", false)
	p.kill(t)

	other := draft{dir: localProjectDir(t)}
	archived := saved(p).archive(t, other)
	rejectPresentation(t, other, "", "resume", id, "--addr", "0.0.0.0:0", "--json")
	checkSessions(t, other, archived)
	// Even reusing the same URL, document and revision cannot authorize a queued write.
	q := startPresentation(t, other, "", "resume", id, "--addr", strings.TrimPrefix(p.URL, "http://"))
	if saved(q) != saved(p) || q.URL != p.URL || q.Revision != p.Revision || q.Instance == p.Instance {
		t.Fatalf("incorrect restart of %+v at %s: %+v at %s", saved(p), p.URL, saved(q), q.URL)
	}
	q.request(t, "/api/review", delayed, 409)
	v := q.snapshot(t)
	if v.Presentation.Finished || v.Presentation.Cursor != 1 || len(v.Threads) != 1 || v.Threads[0].ID != posted.ThreadIDs[0] {
		t.Fatalf("restart lost a commit or admitted a delayed write: %+v", v)
	}
	q.submit(t, "fresh-after-restart", "Jo", "Continue", false)
	q.stop(t)
	checkSessions(t, d, saved(p))
}

func TestPresentationPromoteHistory(t *testing.T) {
	d := sessionProject(t)
	const source = "# A\r\n\r\nCafé: worker and worker."
	p := startPresentation(t, d, source, "present", "--title", "Workers")
	r := p.submit(t, "workers-submission", "Jo", "Public note", false,
		presentationComment{Start: 25, Quote: "worker", Body: "How many?"},
		presentationComment{Start: 14, Quote: "worker", Body: "WithdrawnBody"},
		presentationComment{Start: 7, Quote: "Café", Body: "PurgedBody"})
	id := r.ThreadIDs[0]
	d.ok(t, "reply", p.Path, id, "--body", "One per job")
	proposalID := decode[proposal](t, d.ok(t, "suggest", p.Path, id, "--with", "job", "--json")).Suggestion.ID
	d.ok(t, "reject", p.Path, proposalID)
	for _, threadID := range r.ThreadIDs[1:] {
		th := d.detail(t, p.Path, threadID)
		mid := th.Messages[0].ID
		d.ok(t, "delete", p.Path, mid, "--guard", th.control(t, mid).Guard)
		if threadID == r.ThreadIDs[2] {
			preview := decode[control](t, d.ok(t, "purge", p.Path, mid, "--json"))
			d.ok(t, "purge", p.Path, mid, "--confirm", preview.Guard)
		}
	}
	p.submit(t, "workers-finished", "Jo", "", true)
	p.stop(t)
	d.reject(t, "cleanup", p.ReviewID, "--json") // Finish isn't archival.
	before := d.detail(t, p.Path, id)
	before.attached(t, 25, "worker")
	if len(before.Messages) != 2 || before.Messages[1].Body != "One per job" || len(before.Suggestions) != 1 || before.Suggestions[0].Status != "rejected" {
		t.Fatalf("missing reply or decision: %+v", before)
	}
	feedback := d.ok(t, "feedback", p.ReviewID, "--json")
	contains(t, feedback, r.SubmissionID, before.Messages[0].ID, "Public note", "workers-finished")
	exclude(t, feedback, "WithdrawnBody", "PurgedBody")
	// Distinguish a byte-preserving move from a decode and re-encode.
	original := draft{dir: filepath.Dir(p.Path)}
	sidecar := filepath.Base(p.Path) + ".doct.json"
	review := original.contents(t, sidecar) + " \t\n"
	contains(t, review, "WithdrawnBody")
	exclude(t, review, "PurgedBody")
	original.writeFixture(t, sidecar, review)
	s := saved(p).promote(t, d, "saved answer")
	checkSessions(t, d, s)
	s.checkPair(t, source, review)
	if entries, err := os.ReadDir(filepath.Dir(s.Path)); err != nil || len(entries) != 2 {
		t.Fatalf("expected only Markdown and its sidecar: %v (%v)", entries, err)
	}
	if got := d.detail(t, s.Path, id); !reflect.DeepEqual(got, before) {
		t.Fatalf("saved thread changed: %+v, want %+v", got, before)
	}
	s.archive(t, d)
	d.reject(t, "cleanup", s.ReviewID, "--json")
	q := startPresentation(t, d, "", "resume", s.ReviewID)
	if v := q.snapshot(t); saved(q) != s || !v.Presentation.Finished || v.Presentation.Cursor != 2 || v.Markdown != source {
		t.Fatalf("wrong promoted presentation: %+v, %+v", saved(q), v)
	}
	if got := d.ok(t, "feedback", s.ReviewID, "--json"); got != feedback {
		t.Fatalf("feedback changed after promotion: %s, want %s", got, feedback)
	}
	q.request(t, "/api/review", q.batch("after-completion", "Jo", "late", false), 409)
	q.stop(t)
	s.checkPair(t, source, review)
}

func TestPresentationPromotionConflicts(t *testing.T) {
	d := sessionProject(t)
	p := startPresentation(t, d, "Answer", "present")
	p.stop(t)
	s := saved(p)
	store := draft{dir: filepath.Dir(p.Path)}
	review := store.contents(t, filepath.Base(p.Path)+".doct.json")
	d.writeFixture(t, "taken", "Unrelated")
	if err := os.Mkdir(filepath.Join(d.dir, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("empty", filepath.Join(d.dir, "redirect")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"empty", "taken", "redirect", "redirect/new"} {
		d.reject(t, "promote", s.ReviewID, name, "--json")
	}
	if entries, err := os.ReadDir(filepath.Join(d.dir, "empty")); err != nil || len(entries) != 0 || d.contents(t, "taken") != "Unrelated" {
		t.Fatalf("conflicting destination modified: %v (%v)", entries, err)
	}
	if target, err := os.Readlink(filepath.Join(d.dir, "redirect")); err != nil || target != "empty" {
		t.Fatalf("destination link replaced: %q (%v)", target, err)
	}
	rejectPresentation(t, d, "", "present", p.Path, "--json")
	d.reject(t, "promote", s.ReviewID, filepath.Join(store.dir, "saved"), "--json")
	store.absentLocal(t, "saved")
	marker := filepath.Base(p.Path) + ".doct.txn"
	store.writeFixture(t, marker, `{"suggestion_id":`)
	d.reject(t, "promote", s.ReviewID, "saved", "--json")
	d.absentLocal(t, "saved")
	if store.contents(t, marker) != `{"suggestion_id":` {
		t.Fatal("promotion discarded an interrupted acceptance")
	}
	s.checkPair(t, "Answer", review)
	checkSessions(t, d, s)
}

func TestPresentationInterruptedPromotion(t *testing.T) {
	for _, stage := range []string{"review", "registration"} {
		t.Run(stage, func(t *testing.T) {
			d := sessionProject(t)
			// Limit only the promoting child. A short write occurs either while
			// staging the discussion or after publishing both small files, when
			// the new registration must carry a much larger private title.
			title := "Plan"
			if stage == "registration" {
				title = strings.Repeat("x", 3000)
			}
			p := startPresentation(t, d, "Plan", "present", "--title", title)
			if stage == "review" {
				p.submit(t, "before-interruption", "Jo", strings.Repeat("x", 3000), false)
			}
			p.stop(t)
			s := saved(p)
			review := draft{dir: filepath.Dir(s.Path)}.contents(t, filepath.Base(s.Path)+".doct.json")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "sh", "-c", `ulimit -f 2 || exit 125; exec "$@"`, "limit", binary, "promote", s.ReviewID, "out", "--json")
			var stdout, stderr bytes.Buffer
			cmd.Dir, cmd.Stdout, cmd.Stderr = d.dir, &stdout, &stderr
			var exit *exec.ExitError
			if err := cmd.Run(); !errors.As(err, &exit) || ctx.Err() != nil || exit.ExitCode() >= 125 || stdout.Len() != 0 {
				t.Fatalf("expected interrupted promotion, got %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
			}
			s.checkPair(t, "Plan", review)
			checkSessions(t, d, s)
			q := startPresentation(t, d, "", "resume", s.ReviewID)
			if saved(q) != s {
				t.Fatalf("lost original binding: %+v", saved(q))
			}
			q.stop(t)
			if stage == "review" {
				d.absentLocal(t, "out")
				s.promote(t, d, "out").checkPair(t, "Plan", review)
				return
			}
			published := s
			published.Path = filepath.Join(d.dir, "out", "review.md")
			published.checkPair(t, "Plan", review)
			d.ok(t, "comment", s.Path, "--quote", "Plan", "--body", "After recovery")
			d.reject(t, "promote", s.ReviewID, "out", "--json")
			published.checkPair(t, "Plan", review)
			contains(t, d.ok(t, "threads", s.Path, "--json"), "After recovery")
			checkSessions(t, d, s)
		})
	}
}

func TestPresentationCleanup(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "Keep this answer.")
	user := d.json(t, "comment", path, "--quote", "Keep", "--body", "Private original", "--json")
	original := d.contents(t, path+".doct.json")
	copy := startPresentation(t, d, "", "present", path, "--temporary", "--title", "Plan")
	if !copy.Temporary || copy.DocumentID == user.DocumentID || len(copy.snapshot(t).Threads) != 0 {
		t.Fatal("scratch copy inherited the user discussion")
	}
	copy.submit(t, "scratch-discussion", "Jo", "", false, presentationComment{Start: 0, Quote: "Keep", Body: "Scratch only"})
	copy.stop(t)
	other := startPresentation(t, d, d.source, "present", "--title", "Plan")
	other.stop(t)
	kept := startPresentation(t, d, d.source, "present", "--persistent", "--title", "Plan")
	kept.stop(t)
	if !other.Temporary || kept.Temporary || copy.Path == other.Path || copy.ReviewID == other.ReviewID {
		t.Fatal("managed storage or session identities confused")
	}
	keep := saved(kept).archive(t, d)
	d.reject(t, "cleanup", keep.ReviewID, "--json")
	d.reject(t, "cleanup", other.ReviewID, "--json")
	remove := saved(copy).archive(t, d)
	store := draft{dir: filepath.Dir(remove.Path)}
	name := filepath.Base(remove.Path)
	review := store.contents(t, name+".doct.json")
	store.writeFixture(t, "unrelated", "not managed")
	d.reject(t, "cleanup", remove.ReviewID, "--json")
	if store.contents(t, "unrelated") != "not managed" {
		t.Fatal("cleanup removed unrelated data")
	}
	if err := os.Remove(filepath.Join(store.dir, "unrelated")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(remove.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(d.dir, path), remove.Path); err != nil {
		t.Fatal(err)
	}
	d.reject(t, "cleanup", remove.ReviewID, "--json")
	if err := os.Remove(remove.Path); err != nil {
		t.Fatal(err)
	}
	store.writeFixture(t, name, d.source)
	remove.checkPair(t, d.source, review)
	checkSessions(t, d, remove, saved(other), keep)
	out := decode[struct {
		ReviewID string `json:"review_id"`
		Cleaned  bool
	}](t, d.ok(t, "cleanup", remove.ReviewID, "--json"))
	if out.ReviewID != remove.ReviewID || !out.Cleaned {
		t.Fatalf("wrong cleanup receipt: %+v", out)
	}
	store.absentLocal(t, name, name+".doct.json")
	rejectPresentation(t, d, "", "resume", remove.ReviewID, "--json")
	d.reject(t, "cleanup", remove.ReviewID, "--json")
	checkSessions(t, d, saved(other), keep)
	for _, survivor := range []*livePresentation{other, kept} {
		q := startPresentation(t, d, "", "resume", survivor.ReviewID)
		if saved(q) != saved(survivor) || q.snapshot(t).Markdown != d.source {
			t.Fatalf("cleanup disturbed %+v", saved(survivor))
		}
		q.stop(t)
	}
	d.check(t, true)
	if d.contents(t, path+".doct.json") != original {
		t.Fatal("cleanup changed the user's review")
	}
}

func TestPresentationCleanupRejectsPathWrites(t *testing.T) {
	d := sessionProject(t)
	const source = "Café"
	p := startPresentation(t, d, source, "present")
	p.stop(t)
	s := saved(p).archive(t, d)
	initial := decode[response](t, d.ok(t, "comment", s.Path, "--quote", source, "--body", "Before cleanup", "--json"))
	id := initial.Thread.ID
	edit := decode[proposal](t, d.ok(t, "suggest", s.Path, id, "--with", "Tea", "--json")).Suggestion
	guard := d.detail(t, s.Path, id).control(t, id).Guard
	store := draft{dir: filepath.Dir(s.Path)}
	review := store.contents(t, filepath.Base(s.Path)+".doct.json")

	// The private registry parent remains writable for the intent, but
	// unlinking the first file inside the session must fail.
	if err := os.Chmod(store.dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(store.dir, 0700)
	if unix.Access(store.dir, unix.W_OK) == nil {
		t.Skip("process can bypass directory write permissions")
	}
	d.reject(t, "cleanup", s.ReviewID, "--json")
	if err := os.Chmod(store.dir, 0700); err != nil {
		t.Fatal(err)
	}
	s.checkPair(t, source, review)
	rejectPresentation(t, d, "", "resume", s.ReviewID, "--json")

	// A path writer need not use the registry, the original environment,
	// or even an absolute path. Neither discussion nor source can change.
	t.Run("different config", func(t *testing.T) {
		isolatePresentation(t)
		t.Run("comment", func(t *testing.T) {
			store.reject(t, "comment", filepath.Base(s.Path), "--quote", source, "--body", "Late")
		})
		t.Run("accept", func(t *testing.T) {
			d.reject(t, "accept", s.Path, edit.ID, "--revision", initial.Revision, "--guard", guard)
		})
		d.edit(t, source)
		d.ok(t, "comment", path, "--quote", source, "--body", "Unrelated")
	})
	s.checkPair(t, source, review)
	d.ok(t, "cleanup", s.ReviewID)
	checkSessions(t, d)
}

func TestPresentationBindingAtUse(t *testing.T) {
	d := sessionProject(t)
	const name = "docs/plan.md"
	d.initLocal(t, name, "Plan")
	p := startPresentation(t, d, "", "present", name)
	stale := p.batch("before-editor-save", "Jo", "Old version", false)
	d.writeFixture(t, "replacement", "Plan updated")
	if err := os.Rename(filepath.Join(d.dir, "replacement"), p.Path); err != nil {
		t.Fatal(err)
	}
	v := p.snapshot(t)
	if v.Markdown != "Plan updated" || v.Revision == p.Revision || v.DocumentID != p.DocumentID {
		t.Fatalf("editor save not reflected: %+v", v)
	}
	p.request(t, "/api/review", stale, 409)
	p.stop(t)
	other := startPresentation(t, d, v.Markdown, "present")
	other.stop(t)
	foreign := draft{dir: filepath.Dir(other.Path)}.contents(t, filepath.Base(other.Path)+".doct.json")
	review := d.contents(t, name+".doct.json")
	for _, tc := range []struct{ target, kind string }{
		{"source", "missing"}, {"review", "missing"}, {"review", "different-id"},
		{"source", "symlink"}, {"review", "symlink"}, {"parent", "symlink"},
		{"source", "hardlink"}, {"review", "hardlink"}, {"source", "fifo"}, {"review", "fifo"},
	} {
		if !t.Run(tc.target+"-"+tc.kind, func(t *testing.T) {
			live := startPresentation(t, d, "", "resume", p.ReviewID)
			target := p.Path
			switch tc.target {
			case "review":
				target += ".doct.json"
			case "parent":
				target = filepath.Dir(target)
			}
			backup := target + ".original"
			if err := os.Rename(target, backup); err != nil {
				t.Fatal(err)
			}
			var err error
			switch tc.kind {
			case "different-id":
				d.writeFixture(t, name+".doct.json", foreign)
			case "symlink":
				err = os.Symlink(backup, target)
			case "hardlink":
				err = os.Link(backup, target)
			case "fifo":
				err = unix.Mkfifo(target, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, body := range []string{
				live.request(t, "/api/document", nil, 404),
				live.request(t, "/api/review", live.batch("blocked-operation", "Jo", "Do not post", false), 404),
			} {
				exclude(t, body, p.Path, v.Markdown, other.DocumentID)
			}
			live.stop(t)
			rejectPresentation(t, d, "", "resume", p.ReviewID, "--json")
			if tc.kind == "different-id" {
				checkSessions(t, d, saved(p), saved(other))
				startPresentation(t, d, "", "resume", other.ReviewID).stop(t)
				if d.contents(t, name+".doct.json") != foreign {
					t.Fatal("wrote through a replacement review")
				}
			}
			if tc.kind == "missing" {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					t.Fatalf("missing file was initialized: %v", err)
				}
			} else if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(backup, target); err != nil {
				t.Fatal(err)
			}
			saved(p).checkPair(t, v.Markdown, review)
		}) {
			return
		}
	}
}

func TestPresentationLifecycleLimits(t *testing.T) {
	d := sessionProject(t)
	p := startPresentation(t, d, "# Plan", "present")
	p.stop(t)
	// Both files remain syntactically valid. Only the byte limit is exceeded.
	padding := strings.Repeat(" ", 16<<20)
	for _, file := range []string{p.Path, p.Path + ".doct.json"} {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString(padding[info.Size()-1:])
		if err := errors.Join(err, f.Close()); err != nil {
			t.Fatal(err)
		}
		rejectPresentation(t, d, "", "resume", p.ReviewID, "--json")
		d.reject(t, "promote", p.ReviewID, "too large", "--json")
		d.absentLocal(t, "too large")
		if err := os.Truncate(file, info.Size()); err != nil {
			t.Fatal(err)
		}
	}
	checkSessions(t, d, saved(p))
	startPresentation(t, d, "", "resume", p.ReviewID).stop(t)
}
