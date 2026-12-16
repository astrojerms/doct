//go:build linux || darwin

package e2e

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func checkCheckoutPrivacy(t *testing.T, work draft, private ...string) {
	t.Helper()
	for name, entry := range boundaryFiles(t, work) {
		exclude(t, name, private...)
		exclude(t, entry.data, private...)
		if entry.mode != fs.ModeDir|0700 && entry.mode != 0600 {
			t.Fatalf("non-private or linked checkout entry: %s", name)
		}
	}
}

func TestSyncBoundaryModeration(t *testing.T) {
	isolatePresentation(t)
	hub := newDraft(t, "Use one worker.\n")
	th := hub.json(t, "comment", path, "--quote", "one", "--body", "OriginalPrivate", "--json").Thread
	id, opener := th.ID, th.Messages[0].ID
	withdraw := hub.json(t, "reply", path, id, "--body", "WithdrawPrivate", "--json").Thread.Messages[1].ID
	removed := hub.json(t, "comment", path, "--quote", "worker", "--body", "RetiredPrivate", "--json").Thread
	hub.ok(t, "reply", path, removed.ID, "--body", "RetiredChildPrivate")
	ask := askForEvidence(t, hub, id, "Which worker?")
	pending := decode[proposal](t, hub.ok(t, "suggest", path, id, "--with", "two", "--json")).Suggestion
	work := boundaryCheckout(t, hub)
	offline := work.json(t, "reply", path, id, "--body", "Independent reply", "--json").Thread.Messages[3]
	work.ok(t, "assign", path, id, "--to", "Lee")
	hub.ok(t, "edit", path, opener, "--guard", hub.detail(t, path, id).control(t, opener).Guard, "--body", "Corrected")
	hub.ok(t, "delete", path, withdraw, "--guard", hub.detail(t, path, id).control(t, withdraw).Guard)
	respondToReview(t, hub, ask, "complete", "Hub evidence")
	hub.ok(t, "reject", path, pending.ID)
	hub.ok(t, "resolve", path, id)
	current := hub.detail(t, path, id)
	correction, deletion := current.control(t, opener), current.control(t, withdraw)
	answer := current.Messages[3]
	hub.ok(t, "delete-thread", path, removed.ID, "--guard", hub.detail(t, path, removed.ID).control(t, removed.ID).Guard)
	trash := hub.json(t, "trash", path, "--json").recovery(t, removed.ID)
	private := []string{"OriginalPrivate", "WithdrawPrivate", "RetiredPrivate", "RetiredChildPrivate"}
	stale := boundarySync(t, work, "ready", private, "preview", path, syncPath(hub))
	hub.ok(t, "purge", path, removed.ID, "--confirm", hub.previewPurge(t, removed.ID, "thread", private...))
	rejectBoundary(t, work, hub, private, "apply", "--plan", stale.Plan, "--json")
	plan := boundarySync(t, work, "ready", private, "preview", path, syncPath(hub))
	boundarySync(t, work, "applied", private, "apply", path, syncPath(hub), "--plan", plan.Plan)
	boundarySync(t, work, "unchanged", private, "preview", path, syncPath(hub))
	checkCheckoutPrivacy(t, work, private...)
	pending.Status = "rejected"
	for _, d := range []draft{hub, work} {
		got := d.detail(t, path, id)
		if got.Status != "resolved" || got.Assignee != "Lee" || !slices.Equal(got.Suggestions, []suggestion{pending}) || len(got.Messages) != 5 || !reflect.DeepEqual(got.Messages[:3], current.Messages[:3]) {
			t.Fatal("return lost the correction, withdrawal, request, decision, assignment or status")
		}
		for _, want := range []message{answer, offline} {
			if !slices.ContainsFunc(got.Messages[3:], func(m message) bool { return reflect.DeepEqual(m, want) }) {
				t.Fatal("lost a reply or changed its evidence")
			}
		}
		exclude(t, d.contents(t, syncSidecar), private[2:]...)
		exclude(t, d.ok(t, "threads", path, "--json"), private...)
		d.reject(t, "undo", path, removed.ID, "--guard", trash.Guard, "--undo", trash.Undo)
		if len(d.json(t, "trash", path, "--json").Trash) != 0 || len(d.revisions(t).Entries) != 0 || d.contents(t, path) != hub.source {
			t.Fatal("discussion-only sync revived retired content or touched source history")
		}
	}
	for _, c := range []control{correction, deletion} {
		if returned := work.detail(t, path, id).control(t, c.ID); returned.Undo != "" || returned.Purge {
			t.Fatal("private recovery traveled with discussion")
		}
		work.reject(t, "undo", path, c.ID, "--guard", c.Guard, "--undo", c.Undo)
	}
	if hub.undo(t, path, deletion).Messages[1].Body != "WithdrawPrivate" || hub.undo(t, path, correction).Messages[0].Body != "OriginalPrivate" {
		t.Fatal("hub recovery was replaced by the portable projection")
	}
}

func TestSyncBoundaryRemovedTarget(t *testing.T) {
	isolatePresentation(t)
	hub := newDraft(t, "Plan\n")
	th := hub.json(t, "comment", path, "--quote", "Plan", "--body", "RetiredOpener", "--json").Thread
	work := boundaryCheckout(t, hub)
	work.ok(t, "reply", path, th.ID, "--body", "UnpublishedReply")
	work.edit(t, "Plan\nUnrelatedEdit\n")
	r := boundarySync(t, work, "ready", nil, "preview", path, syncPath(hub))
	hub.ok(t, "delete-thread", path, th.ID, "--guard", th.control(t, th.ID).Guard)
	private := []string{"RetiredOpener", "UnpublishedReply", "UnrelatedEdit"}
	for _, purge := range []bool{false, true} {
		if purge {
			hub.ok(t, "purge", path, th.ID, "--confirm", hub.previewPurge(t, th.ID, "thread", private...))
		}
		rejectBoundary(t, work, hub, private, "apply", "--plan", r.Plan)
		rejectBoundary(t, work, hub, private, "preview", "--json")
	}
	exclude(t, hub.contents(t, syncSidecar), private...)
	contains(t, work.contents(t, syncSidecar), private[:2]...)
	fresh := boundaryCheckout(t, hub, private...)
	checkCheckoutPrivacy(t, fresh, private...)
}

func TestSyncBoundaryUnsupported(t *testing.T) {
	isolatePresentation(t)
	for _, op := range []string{"edit", "reject", "request", "unhighlight"} {
		t.Run(op, func(t *testing.T) {
			hub := newDraft(t, "Plan\n")
			th := hub.json(t, "comment", path, "--quote", "Plan", "--body", "ExistingNote", "--json").Thread
			mid := th.Messages[0].ID
			pending := decode[proposal](t, hub.ok(t, "suggest", path, th.ID, "--with", "Replacement", "--json")).Suggestion
			work := boundaryCheckout(t, hub)
			switch op {
			case "edit":
				work.ok(t, op, path, mid, "--guard", work.detail(t, path, th.ID).control(t, mid).Guard, "--body", "PrivateCorrection")
				hub.ok(t, "delete", path, mid, "--guard", hub.detail(t, path, th.ID).control(t, mid).Guard)
			case "reject":
				work.ok(t, op, path, pending.ID)
			case "request":
				askForEvidence(t, work, th.ID, "PrivateRequest")
			case "unhighlight":
				work.ok(t, op, path, th.ID, "--guard", work.detail(t, path, th.ID).control(t, th.ID).Guard)
			}
			work.edit(t, "Plan\nIndependentEdit\n")
			msg := rejectBoundary(t, work, hub, []string{"ExistingNote", "PrivateCorrection", "PrivateRequest", "IndependentEdit"}, "preview")
			contains(t, strings.ToLower(msg), "private", "checkout")
		})
	}
}

func TestSyncBoundaryProtectedWork(t *testing.T) {
	isolatePresentation(t)
	hub := newDraft(t, "Ship now.\n")
	v := hub.json(t, "comment", path, "--quote", "Ship", "--body", "When?", "--json")
	for _, role := range []string{"commenter", "agent"} {
		t.Run(role, func(t *testing.T) {
			s := newAccess(t)
			s.draft = boundaryCheckout(t, hub)
			s.enableAgents(t, v.DocumentID)
			s.start(t, "127.0.0.1")
			token := s.commenter
			if role == "agent" {
				token = s.bot
			}
			a := s.api(t)
			view := a.snapshot(t, token)
			a.request(t, token, params{"op": "reply", "id": v.Thread.ID, "body": "DifferentAuthority", "revision": view.Revision, "instance": view.Instance}, 200)
			msg := rejectBoundary(t, s.draft, hub, []string{"DifferentAuthority"}, "preview", "--json")
			contains(t, strings.ToLower(msg), "private", "checkout")
		})
	}
}

// Seed an unposted terminal reply in the isolated user profile for this pair.
func boundaryDraft(t *testing.T, d draft, v response, threadID string) {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for _, part := range []string{syncPath(d), syncPath(d), "", v.DocumentID, "Alex"} {
		fmt.Fprintf(h, "%d:%s", len(part), part)
	}
	scope := fmt.Sprintf("%x", h.Sum(nil))
	profile := draft{dir: filepath.Join(dir, "doct", "terminal", scope)}
	if err := os.MkdirAll(profile.dir, 0700); err != nil {
		t.Fatal(err)
	}
	profile.writeFixture(t, "draft-test", fmt.Sprintf(`{"key":"test","scope":%q,"thread":%q,"revision":%q,"body":"UnsentDraft","generation":1}`, scope, threadID, v.Revision))
}

func TestSyncBoundarySharing(t *testing.T) {
	isolatePresentation(t)
	s := newAccess(t)
	s.ok(t, "author", "--set", "PreferenceOnly")
	png := planPNG(t, 4)
	s.writeFixture(t, "plan.png", png)
	s.edit(t, "HistoryOnly\n![Drawing](plan.png)\n")
	s.ok(t, "init", path)
	old := s.checkpoint(t, "--asset", "plan.png")
	s.edit(t, "Ship now.\n![Drawing](plan.png)\nCommonWording\n")
	v := s.json(t, "comment", path, "--quote", "Ship", "--body", "PriorBody", "--json")
	id, mid := v.Thread.ID, v.Thread.Messages[0].ID
	boundaryDraft(t, s.draft, v, id)
	s.ok(t, "edit", path, mid, "--guard", v.Thread.control(t, mid).Guard, "--body", "PublishedCorrection")
	drop := s.json(t, "reply", path, id, "--body", "OriginalWithdrawal", "--json").Thread
	dropped := drop.Messages[1].ID
	s.ok(t, "delete", path, dropped, "--guard", drop.control(t, dropped).Guard)
	hidden := s.json(t, "comment", path, "--quote", "now", "--body", "HiddenBody", "--json").Thread
	s.ok(t, "delete-thread", path, hidden.ID, "--guard", hidden.control(t, hidden.ID).Guard)
	trash := s.json(t, "trash", path, "--json").recovery(t, hidden.ID)
	s.enableAgents(t, v.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	for _, token := range []string{s.commenter, s.bot} {
		view := a.snapshot(t, token)
		a.request(t, token, params{"op": "reply", "id": id, "body": "VerifiedReply", "revision": view.Revision, "instance": view.Instance}, 200)
	}
	verified := a.snapshot(t, s.commenter).Threads[0]
	owner := verified.Messages[2].ID
	t.Setenv("DOCT_TOKEN", s.writer)
	private := []string{"PriorBody", "OriginalWithdrawal", "HiddenBody", "UnsentDraft", "PreferenceOnly", "HistoryOnly", old.ID, png, base64.StdEncoding.EncodeToString([]byte(png)), s.writer, s.base}
	work := boundaryCheckout(t, s.draft, private...)
	checkCheckoutPrivacy(t, work, private...)
	work.absentLocal(t, "plan.png")
	got := work.detail(t, path, id)
	if !slices.Equal(got.Messages, verified.Messages) || !got.Messages[3].Agent || got.control(t, mid).Undo != "" || got.control(t, dropped).Undo != "" || len(work.json(t, "trash", path, "--json").Trash) != 0 {
		t.Fatal("checkout lost protected attribution or granted recovery")
	}
	for _, author := range []string{"Mina", "bot"} {
		work.ok(t, "reply", path, id, "--author", author, "--body", "LocalOnlyLabel")
	}
	work.edit(t, strings.Replace(work.source, "CommonWording", "OfflineWording", 1))
	s.edit(t, strings.Replace(s.source, "CommonWording", "TeamWording", 1))
	r := boundarySync(t, work, "conflicts", private, "preview", path, syncPath(s.draft))
	boundarySync(t, work, "deferred", private, "defer", path, syncPath(s.draft), "--plan", r.Plan)
	checkout := strings.TrimSpace(work.contents(t, ".doct-checkout"))
	binding := []string{s.dir, work.dir, checkout, r.Plan, r.Conflicts[0].ID, ".doct-sync", ".doct-checkout"}
	for _, text := range []string{work.contents(t, syncSidecar), s.contents(t, syncSidecar)} {
		exclude(t, text, binding...)
		s.noSecrets(t, text)
	}
	// Shared files contain current work, not the common version or reminder.
	out := draft{dir: localProjectDir(t)}
	out.ok(t, "export", syncPath(work), "--html", "--with-discussions", "-o", "read.html")
	out.ok(t, "pack", syncPath(work), "--with-discussions", "-o", "copy.doct")
	open := discussionAPI{base: work.serve(t), client: presentationClient}
	for _, text := range []string{out.contents(t, "read.html"), open.request(t, "", nil, 200)} {
		contains(t, text, "PublishedCorrection", "LocalOnlyLabel", "OfflineWording")
		exclude(t, text, private...)
		exclude(t, text, binding...)
		exclude(t, text, "TeamWording", "CommonWording")
	}
	z, err := zip.OpenReader(filepath.Join(out.dir, "copy.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, file := range z.File {
		data, err := fs.ReadFile(z, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		exclude(t, file.Name, binding...)
		exclude(t, string(data), binding...)
		exclude(t, string(data), private...)
		exclude(t, string(data), "TeamWording", "CommonWording")
	}
	out.ok(t, "unpack", "copy.doct", "-o", "received")
	copy := draft{dir: filepath.Join(out.dir, "received")}
	if copy.json(t, "threads", path, "--json").DocumentID != v.DocumentID {
		t.Fatal("archive changed document identity")
	}
	rejectBoundary(t, copy, s.draft, private, "preview")
	boundarySync(t, work, "applied", private, "apply", path, syncPath(s.draft), "--plan", r.Plan, "--resolve", r.Conflicts[0].ID+"=hub")
	checkCheckoutPrivacy(t, work, private...)
	exclude(t, s.contents(t, syncSidecar), binding...)
	live := a.request(t, s.commenter, nil, 200)
	exclude(t, live, binding...)
	exclude(t, live, private...)
	view := decode[response](t, live)
	thread := view.Threads[0]
	if len(thread.Messages) != 6 || !slices.Equal(thread.Messages[:4], verified.Messages) || !thread.control(t, owner).Manage {
		t.Fatal("sync changed a protected contribution or its ownership")
	}
	for _, token := range []string{s.writer, s.bot} {
		a.request(t, token, params{"op": "sync", "revision": view.Revision, "instance": view.Instance}, 400)
	}
	for _, m := range thread.Messages[4:] {
		c := thread.control(t, m.ID)
		if m.Agent || c.Manage || m.Body != "LocalOnlyLabel" {
			t.Fatal("offline display label gained authority")
		}
		a.request(t, s.commenter, action(view, "delete", c), 403)
	}
	if thread.Messages[4].Author != "Mina" || thread.Messages[5].Author != "bot" {
		t.Fatal("lost local attribution or reply order")
	}
	if s.undo(t, path, trash).Messages[0].Body != "HiddenBody" {
		t.Fatal("sync discarded private hub history")
	}
}
