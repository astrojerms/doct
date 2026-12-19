//go:build linux || darwin

package portable

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("read %q: got %q (%v), want %q", path, got, err, want)
	}
}

func wantAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected output %q (%v)", path, err)
	}
}

const validReview = " {\"version\": 1,\"document_id\":\"private\",\"threads\":[]}\r\n"

func TestArchiveRejectsPrivateHistoryPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("old/Doct/Passes", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "notes.md", "ordinary source")
	put(t, "old/Doct/notes.md", "ordinary source")
	put(t, "old/Doct/Passes/map.svg", wire)
	for _, tc := range []struct {
		source string
		assets []string
	}{
		{"old/Doct/Passes/map.svg", nil},
		{"notes.md", []string{"old/Doct/Passes/map.svg"}},
		{"old/Doct/notes.md", []string{"Passes/map.svg"}},
	} {
		if err := Pack(tc.source, "private.doct", tc.assets, false); err == nil {
			t.Fatalf("packed private source or asset: %+v", tc)
		}
		wantAbsent(t, "private.doct")
	}
	if err := Pack("notes.md", "ordinary.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("ordinary.doct", "old/Doct/rounds"); err == nil {
		t.Fatal("unpacked source into private storage")
	}
	wantAbsent(t, "old/Doct/rounds")
}

func TestPortableRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("source/images/sub", 0700); err != nil {
		t.Fatal(err)
	}
	const doc = "<img src='images/sub/a.bin'>\r\nλ"
	const asset = "\x00\xfa\r\n\xff"
	put(t, "source/plan.html", doc)
	put(t, "source/images/sub/a.bin", asset)
	put(t, "source/plan.html.doct.json", validReview)
	put(t, "source/secret", "omitted")
	if err := Pack("source/plan.html", "selected.doct", []string{"images/sub/a.bin"}, true); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("selected.doct", "restored/"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "restored/plan.html", doc)
	wantFile(t, "restored/plan.html.doct.json", validReview)
	wantFile(t, "restored/images/sub/a.bin", asset)
	wantAbsent(t, "restored/secret")
	wantAbsent(t, "restored/manifest.json")
	for _, name := range []string{"selected.doct", "restored", "restored/images", "restored/plan.html.doct.json", "restored/images/sub/a.bin"} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("expected private %q: %v %v", name, info, err)
		}
	}
}

func TestEditableCopyLeavesRecoveryWithSender(t *testing.T) {
	t.Chdir(t.TempDir())
	const source = "Original text\r\n"
	put(t, "p.md", source)
	doc := document.Snapshot{Markdown: []byte(source)}
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "text", nil)
	if err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	thread, err := file.Add(a, "Amy", "private-first")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"private-reply", "private-purged", "still here"} {
		if err := thread.Reply("Bob", body); err != nil {
			t.Fatal(err)
		}
	}
	decision, err := thread.Suggest(a, "Jo", "proposed text")
	if err != nil {
		t.Fatal(err)
	}
	if err := decision.Reject(); err != nil {
		t.Fatal(err)
	}
	local := review.Access{}
	change := func(op string, index int, body string) {
		t.Helper()
		c := file.Controls(thread, local)[index]
		if _, err := file.Manage(op, c.ID, c.Guard, "", body, local); err != nil {
			t.Fatal(err)
		}
	}
	change("edit", 1, "current")
	change("delete", 2, "")
	change("delete", 3, "")
	change("purge", 3, "")
	change("unhighlight", 0, "")
	before := file.Controls(thread, local)
	thread, err = file.Add(a, "private-author", "private-original")
	if err != nil {
		t.Fatal(err)
	}
	thread.OriginalQuote = "private-quote"
	change("edit", 1, "private-correction")
	change("delete-thread", 0, "")

	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"private-first", "private-reply", "private-author", "private-quote", "private-original", "private-correction"} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Fatalf("sender lost %s before sharing", want)
		}
	}
	if bytes.Contains(raw, []byte("private-purged")) {
		t.Fatal("purged text remains in sender's sidecar")
	}
	put(t, "p.md.doct.json", string(raw))
	if err := Pack("p.md", "share.doct", nil, true); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "p.md.doct.json", string(raw))
	z, err := zip.OpenReader("share.doct")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var shared []byte
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("private-")) {
			t.Fatalf("private payload in ZIP entry %s", entry.Name)
		}
		if entry.Name == "files/p.md.doct.json" {
			shared = data
		}
	}
	if err := Unpack("share.doct", "out"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "out/p.md", source)
	wantFile(t, "out/p.md.doct.json", string(shared))
	copy, err := review.Load("out/p.md")
	if err != nil {
		t.Fatal(err)
	}
	if copy.DocumentID != file.DocumentID || !reflect.DeepEqual(copy.Threads, file.Threads) || len(copy.Trash(local)) != 0 {
		t.Fatal("copy lost current discussion, IDs or decisions, or restored trash")
	}
	for i, c := range copy.Controls(&copy.Threads[0], local) {
		if c.Undo != "" || c.Purge {
			t.Fatalf("recipient inherited recovery for %s", c.ID)
		}
		if before[i].Undo != "" {
			if _, err := copy.Manage("undo", c.ID, c.Guard, before[i].Undo, "", local); err == nil {
				t.Fatalf("sender's undo still works on %s", c.ID)
			}
		}
	}
	result, err := session.LocalApply("out/p.md", session.Action{Op: "reply", ID: file.Threads[0].ID, Author: "Lee", Body: "new reply"})
	if err != nil || len(result.Thread.Messages) != 5 || result.Thread.Messages[4].Body != "new reply" {
		t.Fatalf("cannot continue discussion: %+v, %v", result, err)
	}
	// An incoming archive may have bypassed Pack entirely.
	put(t, "raw.doct", string(archive(t,
		member{manifestName, `{"version":1,"document":"p.md","assets":[],"discussions":true}`, 0600},
		member{"files/p.md", source, 0600},
		member{"files/p.md.doct.json", string(raw), 0600},
	)))
	if err := Unpack("raw.doct", "incoming"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("incoming/p.md.doct.json")
	if err != nil || bytes.Contains(data, []byte("private-")) {
		t.Fatalf("unpacking exposed recovery data: %v", err)
	}
}

func TestPresentationPortableDelivery(t *testing.T) {
	t.Chdir(t.TempDir())
	const source = "one worker"
	doc := document.Snapshot{Markdown: []byte(source)}
	f := review.NewFile()
	req := review.Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID, Instance: "live",
		Revision: doc.Revision(), SubmissionID: "operation-number-1", Author: "Sam", Note: "shared note",
		Comments: []review.DraftComment{{Quote: "one", Body: "private original"}},
	}
	if _, _, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil {
		t.Fatal(err)
	}
	c := f.Controls(&f.Threads[0], review.Access{})[1]
	if _, err := f.Manage("edit", c.ID, c.Guard, "", "current", review.Access{}); err != nil {
		t.Fatal(err)
	}
	put(t, "p.md", source)
	// An incoming ZIP may bypass Pack. Both directions must enforce the
	// same redaction and validate the reference to the opening message.
	writeInputs := func() {
		t.Helper()
		raw, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		put(t, "p.md.doct.json", string(raw))
		put(t, "raw.doct", string(archive(t,
			member{manifestName, `{"version":1,"document":"p.md","assets":[],"discussions":true}`, 0600},
			member{"files/p.md", source, 0600},
			member{"files/p.md.doct.json", string(raw), 0600},
		)))
	}
	writeInputs()
	if err := Pack("p.md", "share.doct", nil, true); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader("share.doct")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	data, err := fs.ReadFile(z, "files/p.md.doct.json")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := review.DecodeShared(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(shared.Deliveries, f.Deliveries) || shared.Threads[0].Messages[0].Body != "current" ||
		bytes.Contains(data, []byte("private original")) {
		t.Fatal("archive changed delivery evidence or leaked a superseded opener")
	}
	if err := Unpack("raw.doct", "incoming"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "incoming/p.md.doct.json", string(data))

	f.Deliveries[0].Items[0].MessageID = "unrelated"
	writeInputs()
	if err := Pack("p.md", "broken.doct", nil, true); err == nil {
		t.Fatal("packed a dangling delivery")
	}
	if err := Unpack("raw.doct", "broken"); err == nil {
		t.Fatal("imported a dangling delivery")
	}
	wantAbsent(t, "broken.doct")
	wantAbsent(t, "broken")
}

func TestShareOnlyVisibleAnswers(t *testing.T) {
	t.Chdir(t.TempDir())
	const quote = "```doct-question\nversion: 1\nid: note\nkind: clarify\nprompt: What changed?\n```"
	doc := document.Snapshot{Path: "notes.md", Markdown: []byte(quote)}
	q, err := question.Parse(quote)
	if err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	for i, choice := range []string{"still visible", "private-withdrawn", "private-hidden"} {
		a := question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: choice}}
		req := review.Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: file.DocumentID, Instance: "private-session",
			SubmissionID: fmt.Sprintf("editable-answer-%d", i), Author: "Sam", Revision: doc.Revision(),
			Comments: []review.DraftComment{{Quote: quote, Body: "private-initial", Answer: &a}},
		}
		if _, _, err := file.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil {
			t.Fatal(err)
		}
	}
	for i, op := range []string{"edit", "delete", "delete-thread"} {
		th := &file.Threads[i]
		index, body := 1, ""
		switch op {
		case "edit":
			body = "Corrected"
		case "delete":
			if err := th.Reply("Lee", "independent reply"); err != nil {
				t.Fatal(err)
			}
		case "delete-thread":
			index = 0
		}
		c := file.Controls(th, review.Access{})[index]
		if _, err := file.Manage(op, c.ID, c.Guard, "", body, review.Access{}); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	const current = "No questions now."
	put(t, doc.Path, current)
	put(t, doc.Path+sidecar, string(raw))
	if err := Pack(doc.Path, "shared.doct", nil, true); err != nil {
		t.Fatal(err)
	}
	wantFile(t, doc.Path+sidecar, string(raw))
	z, err := zip.OpenReader("shared.doct")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	shared, err := fs.ReadFile(z, "files/notes.md.doct.json")
	if err != nil || bytes.Contains(shared, []byte("private-")) {
		t.Fatalf("archive contains recovery content or is unreadable: %v", err)
	}
	// A third-party archive can bypass pack; unpack must also strip history.
	put(t, "raw.doct", string(archive(t,
		member{manifestName, `{"version":1,"document":"notes.md","assets":[],"discussions":true}`, 0600},
		member{"files/notes.md", current, 0600},
		member{"files/notes.md.doct.json", string(raw), 0600},
	)))
	if err := Unpack("raw.doct", "copy"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "copy/notes.md.doct.json", string(shared))
	copy, err := review.Load("copy/notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if copy.Version != 8 || !reflect.DeepEqual(copy.Deliveries, file.Deliveries) || !reflect.DeepEqual(copy.Threads, file.Threads) || len(copy.Trash(review.Access{})) != 0 {
		t.Fatal("copy changed visible choices, replies, delivery identities or inherited undo")
	}
	view, err := session.LocalView("copy/notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Threads) != 2 || view.Threads[0].AnswerSelection == nil || !view.Threads[0].AnswerSelection.Stale ||
		view.Threads[0].Messages[0].Answer.Value.Data != "still visible" || view.Threads[1].AnswerSelection != nil {
		t.Fatal("stale choice lost or moved to the surviving reply")
	}
	if err := Pack(doc.Path, "plain.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("plain.doct", "plain"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "plain/notes.md", current)
	wantAbsent(t, "plain/notes.md.doct.json")
}

func TestSharingEvidenceCountsTowardPayloadLimit(t *testing.T) {
	doc := document.Snapshot{Markdown: []byte("x")}
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	thread, err := file.Add(a, "Sam", "")
	if err != nil {
		t.Fatal(err)
	}
	local := review.Access{}
	c := file.Controls(thread, local)[0]
	if _, err := file.Manage("unhighlight", c.ID, c.Guard, "", "", local); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	// The input fits, but stripping the mark undo adds another transition.
	files := []entry{
		{name: "p.md", data: doc.Markdown, size: 1},
		{name: "p.md.doct.json", data: data, size: int64(len(data))},
		{name: "asset", size: maxPayload - int64(len(data)) - 1},
	}
	if err := validate(files, true); err == nil || !strings.Contains(err.Error(), "payload limit") {
		t.Fatalf("accepted oversized sharing copy: %v", err)
	}
}

func TestDiscussionsRequireExplicitSelectionAndValidStorage(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "p.md", "")
	if err := Pack("p.md", "missing.doct", nil, true); err == nil {
		t.Fatal("missing review accepted")
	}
	put(t, "p.md.doct.json", `{"version":1,"document_id":"private","threads":[],"threads":[]}`)
	if err := Pack("p.md", "clean.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("clean.doct", "clean"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "clean/p.md", "")
	wantAbsent(t, "clean/p.md.doct.json")
	if err := Pack("p.md", "broken.doct", nil, true); err == nil {
		t.Fatal("accepted duplicate sidecar field")
	}
	put(t, "p.md.doct.json", validReview)
	put(t, "p.md.doct.txn", "in progress")
	if err := Pack("p.md", "partial.doct", nil, true); err == nil {
		t.Fatal("accepted interrupted review")
	}
	for _, name := range []string{"missing.doct", "broken.doct", "partial.doct"} {
		wantAbsent(t, name)
	}
}

func TestPortableCheckoutStorage(t *testing.T) {
	t.Chdir(t.TempDir())
	const stage = ".doct-ABCDEFGHIJKLMNOPQRSTUVWXYZ/data"
	for _, dir := range []string{"work/.doct-sync", "work/.doct-ABCDEFGHIJKLMNOPQRSTUVWXYZ", "work/.doct-notes"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	put(t, "work/p.md", "current")
	put(t, "work/p.md.doct.json", validReview)
	put(t, "work/.doct-notes/data", "public asset")
	for _, name := range []string{".doct-checkout", ".doct-sync/state", ".doct-sync/journal", stage} {
		put(t, "work/"+name, "private evidence")
		if err := Pack("work/p.md", "private.doct", []string{name}, false); err == nil {
			t.Fatalf("included private asset %q", name)
		}
		if err := Pack("work/"+name, "private.doct", nil, false); err == nil {
			t.Fatalf("packed private evidence as a document: %q", name)
		}
		wantAbsent(t, "private.doct")
	}
	if err := os.Symlink(".doct-sync", "work/alias"); err != nil {
		t.Fatal(err)
	}
	if err := Pack("work/alias/state", "alias.doct", nil, false); err == nil {
		t.Fatal("packed checkout state through a parent alias")
	}
	if err := Pack("work/p.md", "shared.doct", []string{".doct-notes/data"}, true); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("shared.doct", "copy"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "copy/p.md", "current")
	wantFile(t, "copy/p.md.doct.json", validReview)
	wantFile(t, "copy/.doct-notes/data", "public asset")
	wantAbsent(t, "copy/.doct-sync")
	wantAbsent(t, "copy/.doct-checkout")
	wantAbsent(t, "copy/"+stage)
	marker := string(review.SyncMarker("operation", "directory", "work/p.md"))
	put(t, "work/p.md.doct.txn", marker)
	if err := Pack("work/p.md", "pending.doct", nil, true); err == nil {
		t.Fatal("packed a partially published pair")
	}
	wantAbsent(t, "pending.doct")
	wantFile(t, "work/p.md.doct.txn", marker)
}

func TestPackRejectsAliasesAndSpecialFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("src", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "src/p.md", "source")
	put(t, "src/p.md.doct.json", validReview)
	put(t, "src/cover.doct.jſon", "asset")
	put(t, "secret", "private")
	if err := os.Link("src/p.md.doct.json", "src/alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../secret", "src/link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", "src/parent"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo("src/pipe", 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "parent/secret", "alias", "p.md.doct.json", "cover.doct.jſon", "pipe", "../secret", "p.md", "/etc/passwd", "https://example.invalid/a"} {
		if err := Pack("src/p.md", "bad.doct", []string{name}, false); err == nil {
			t.Errorf("included %q", name)
		}
		wantAbsent(t, "bad.doct")
	}
	for _, name := range []string{"src/link", "src/pipe", "src/p.md.doct.json", "src/cover.doct.jſon", "https://example.invalid/p.md"} {
		if err := Pack(name, "bad.doct", nil, false); err == nil {
			t.Errorf("packed %q", name)
		}
	}
	if err := Pack("src/p.md", "copy.DOCT.JſON", nil, false); err == nil {
		t.Fatal("packed to a reserved name")
	}
	wantAbsent(t, "copy.DOCT.JſON")
	if err := Pack("src/p.md", "src/p.md", nil, false); err == nil {
		t.Fatal("overwrote input")
	}
	wantFile(t, "src/p.md", "source")
}

type member struct {
	name, data string
	mode       os.FileMode
}

func archive(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, m := range members {
		h := &zip.FileHeader{Name: m.name, Method: zip.Store}
		h.SetMode(m.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestUnpackRequiresSafeDeclaredPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	for i, assets := range [][]string{
		{"p.md.doct.jſon"}, {"p.md.DOCT.JſON/img"}, {"p.md.DOCT.TXN/img"},
		{".doct-checkout"}, {".doct-sync/state"}, {"nested/.DOCT-SYNC/journal"}, {".doct-ABCDEFGHIJKLMNOPQRSTUVWXYZ/data"},
		{"../escaped"}, {"folder/../../escaped"}, {"/abs"}, {`C:\tmp\x`}, {`a\..\x`}, {"a:stream"}, {"a//b"}, {"a/./b"}, {"CON.txt"}, {"COM¹.foo"}, {"a. "}, {"foo\x00"}, {"p.md.doct.json"}, {"p.md.doct.txn"}, {"x", "X"}, {"K", "K"}, {"a", "a/b"}, {"a/b", "A"}, {"p.MD/x"}, {"logo", "logo"}, {strings.Repeat("a/", 32) + "b"},
	} {
		data, err := json.Marshal(manifest{1, "p.md", assets, false})
		if err != nil {
			t.Fatal(err)
		}
		members := []member{{manifestName, string(data), 0600}, {"files/p.md", "doc", 0600}}
		for _, name := range assets {
			members = append(members, member{"files/" + name, "asset", 0600})
		}
		put(t, "bad.doct", string(archive(t, members...)))
		if err := Unpack("bad.doct", "new"); err == nil {
			t.Fatalf("case %d: accepted %q", i, assets)
		}
		wantAbsent(t, "new")
		wantAbsent(t, "escaped")
	}
}

func TestExtractChecksStorageNamesOnDisk(t *testing.T) {
	// Simulate a volume where another name resolves at a reserved path.
	for _, suffix := range []string{sidecar, journal} {
		dir := t.TempDir()
		files := []entry{{name: "p.md"}}
		if suffix == journal {
			files = append(files, entry{name: "p.md" + sidecar, data: []byte(validReview)})
		}
		name := "p.md" + suffix
		if err := os.Mkdir(dir+"/"+name, 0700); err != nil {
			t.Fatal(err)
		}
		if err := extract(dir, files); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("staged directory at %q: %v", name, err)
		}
	}
}

func TestPortableReviewRecordLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "p.md", "text")
	meta := member{manifestName, `{"version":1,"document":"p.md","assets":[],"discussions":true}`, 0600}
	records := func(n int) string { return strings.Repeat("{},", n-1) + "{}" }
	const maxRecords = review.MaxSharedRecords
	half := records(maxRecords / 2)
	for name, threads := range map[string]string{
		"threads":     records(maxRecords + 1),
		"messages":    `{"messages":[` + records(maxRecords) + `]}`,
		"suggestions": `{"\u0073uggestions":[` + records(maxRecords) + `]}`,
		"mixed":       `{"messages":[` + half + `]},{"suggestions":[` + half + `]}`,
		"nulls":       strings.Repeat("null,", maxRecords) + "null",
	} {
		data := `{"version":1,"document_id":"id","threads":[` + threads + `]}`
		put(t, "p.md.doct.json", data)
		if err := Pack("p.md", "bad.doct", nil, true); err == nil || !strings.Contains(err.Error(), "record limit") {
			t.Errorf("pack %s: %v", name, err)
		}
		wantAbsent(t, "bad.doct")
		put(t, "incoming.doct", string(archive(t, meta, member{"files/p.md", "text", 0600}, member{"files/p.md.doct.json", data, 0600})))
		if err := Unpack("incoming.doct", "out"); err == nil || !strings.Contains(err.Error(), "record limit") {
			t.Errorf("unpack %s: %v", name, err)
		}
		wantAbsent(t, "out")
	}
}

func TestPortableReviewNestedSuggestion(t *testing.T) {
	t.Chdir(t.TempDir())
	anchor := `{"revision":"sha256:` + strings.Repeat("a", 64) + `","start":0,"quote":"a"}`
	const author = `"author":"A","created_at":"2025-06-01T12:00:00Z"`
	data := `{"version":1,"document_id":"d","threads":[{"id":"t",` + author + `,
		"status":"open","original_quote":"a","anchor":` + anchor + `,"messages":[],
		"suggestions":[{"id":"s",` + author + `,"anchor":` + anchor + `,
		"status":"pending","replacement":"` + strings.Repeat(`{},`, review.MaxSharedRecords) + `"}]}]}`
	put(t, "p.md", "a")
	put(t, "p.md.doct.json", data)
	if err := Pack("p.md", "review.doct", nil, true); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("review.doct", "out"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "out/p.md.doct.json", data)
}

func TestUnpackRejectsMalformedPackagesAndCleansUp(t *testing.T) {
	t.Chdir(t.TempDir())
	const plain = `{"version":1,"document":"p.md","assets":[],"discussions":false}`
	meta := func(s string) member { return member{manifestName, s, 0600} }
	doc := member{"files/p.md", "doc", 0600}
	for i, members := range [][]member{
		{doc}, {meta(plain)}, {meta(plain), meta(plain), doc}, {meta(plain), doc, doc},
		{meta(plain), doc, {"files/p.md.doct.json", validReview, 0600}},
		{meta(strings.Replace(plain, "false", "true", 1)), doc, {"files/p.md.doct.json", `{"version":1,"document_id":"id","threads":[],"unknown":true}`, 0600}},
		{meta(strings.Replace(plain, "false", "true", 1)), doc},
		{meta(strings.Replace(plain, "1", "2", 1)), doc},
		{meta(strings.Replace(plain, "1", `1,"version":1`, 1)), doc},
		{meta(strings.Replace(plain, `,"discussions":false`, "", 1)), doc},
		{meta(plain), {"files/p.md", "target", os.ModeSymlink}},
		{meta(plain), {"files/p.md", "", os.ModeNamedPipe}},
		{meta(plain), {"files/p.md", "\xff", 0600}},
	} {
		put(t, "bad.doct", string(archive(t, members...)))
		if err := Unpack("bad.doct", "new"); err == nil {
			t.Fatalf("accepted invalid package %d", i)
		}
		wantAbsent(t, "new")
	}
	data := archive(t, meta(strings.Replace(plain, "[]", `["a/b"]`, 1)), doc, member{"files/a/b", "binary", 0600})
	data[bytes.Index(data, []byte("binary"))] ^= 1
	put(t, "bad.doct", string(data))
	if err := Unpack("bad.doct", "new"); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("corrupt final asset: %v", err)
	}
	files, err := os.ReadDir(".")
	if err != nil || len(files) != 1 || files[0].Name() != "bad.doct" {
		t.Fatalf("unexpected artifacts after failure: %v (%v)", files, err)
	}
}

func TestUnpackRefusesForgedExpansionSizes(t *testing.T) {
	t.Chdir(t.TempDir())
	var compressed bytes.Buffer
	stream, err := flate.NewWriter(&compressed, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.Write(bytes.Repeat([]byte("data"), 4096)); err != nil {
		t.Fatal(err)
	}
	if err = stream.Close(); err != nil {
		t.Fatal(err)
	}
	for _, size := range []uint64{1, maxPayload, maxPayload + 1} {
		var raw bytes.Buffer
		zw := zip.NewWriter(&raw)
		for name, data := range map[string]string{
			manifestName: `{"version":1,"document":"p.md","assets":["img"],"discussions":false}`,
			"files/p.md": "document",
		} {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		w, err := zw.CreateRaw(&zip.FileHeader{
			Name: "files/img", Method: zip.Deflate, UncompressedSize64: size, CompressedSize64: uint64(compressed.Len()),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(compressed.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = zw.Close(); err != nil {
			t.Fatal(err)
		}
		put(t, "bad.doct", raw.String())
		err = Unpack("bad.doct", "new")
		if err == nil || size == maxPayload && !strings.Contains(err.Error(), "payload limit") || size > maxPayload && !strings.Contains(err.Error(), "oversized") {
			t.Fatalf("forged expanded size %d: %v", size, err)
		}
		wantAbsent(t, "new")
	}
}

func TestUnpackSizeLimitsAndExclusiveDestination(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "plan.md", "source")
	if err := Pack("plan.md", "file.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{"dest", "staging"} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			put(t, path+"/data", "temporary")
		}
	}
	if err := Unpack("file.doct", "dest"); err == nil {
		t.Fatal("replaced existing directory")
	}
	if err := publish("staging", "dest"); err == nil {
		t.Fatal("replaced racing empty destination")
	}
	wantFile(t, "staging/data", "temporary")
	wantAbsent(t, "dest/data")
	if err := os.Truncate("file.doct", maxArchive+1); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("file.doct", "too-big"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("archive limit: %v", err)
	}
	if err := os.Truncate("plan.md", maxText+1); err != nil {
		t.Fatal(err)
	}
	if err := Pack("plan.md", "too-big", nil, false); err == nil || !strings.Contains(err.Error(), fmt.Sprint(maxText)) {
		t.Fatalf("document limit: %v", err)
	}
	wantAbsent(t, "too-big")
}
