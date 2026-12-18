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
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func storeDocument(t *testing.T) document.Snapshot {
	t.Helper()
	doc := document.Snapshot{Path: filepath.Join(t.TempDir(), "notes"), Markdown: []byte("café\r\n")}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	return doc
}

func storeFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, want) {
		t.Fatalf("directory contains %q, want %q", names, want)
	}
}

func storeBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPrivateHistoryCannotHoldLocalReview(t *testing.T) {
	for _, tree := range []string{"rounds", "PaSSeS", "revisions"} {
		t.Run(tree, func(t *testing.T) {
			doc := storeDocument(t)
			root := filepath.Dir(doc.Path)
			dir := filepath.Join(root, "old", "Doct", tree, "key")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, "plan.md")
			if err := os.WriteFile(target, doc.Markdown, 0600); err != nil {
				t.Fatal(err)
			}
			private := document.Snapshot{Path: target, Markdown: doc.Markdown}
			if err := Update(private, func(*File) error { return nil }); err == nil {
				t.Error("initialized a review in private storage")
			}
			storeFiles(t, dir, "plan.md")
			proposal := propose(t, doc, 0, "café", "tea")
			original := storeBytes(t, doc.Path+sidecarSuffix)
			if err := os.WriteFile(target+sidecarSuffix, original, 0600); err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(root, "alias")
			if err := os.Symlink(dir, alias); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			for _, name := range []string{target, "plan.md", filepath.Join(alias, "plan.md")} {
				if _, err := document.Read(name); err == nil {
					t.Errorf("read private source %s", name)
				}
				if _, err := Load(name); err == nil {
					t.Errorf("loaded private review %s", name)
				}
				private.Path = name
				if err := Update(private, func(*File) error { return nil }); err == nil {
					t.Errorf("updated private review %s", name)
				}
				if _, err := Accept(name, proposal.ID, ""); err == nil {
					t.Errorf("edited private source %s", name)
				}
			}
			if !bytes.Equal(storeBytes(t, target), doc.Markdown) || !bytes.Equal(storeBytes(t, target+sidecarSuffix), original) {
				t.Fatal("refusal changed the private pair")
			}
		})
	}
}

func TestStoreAddressRanges(t *testing.T) {
	doc := document.Snapshot{Path: filepath.Join(t.TempDir(), "notes"), Markdown: []byte("café")}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		start, end int
	}{
		{"split start", 4, 5},
		{"split end", 0, 4},
		{"past EOF", 0, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := managementFixture(t)
			th := &f.Threads[0]
			report, err := f.Address(th, "Bo", false, "Revised", th.Messages[1].ID, doc.Revision(), offsets(3, 5), doc.Markdown)
			if err != nil {
				t.Fatal(err)
			}
			name := doc.Path + sidecarSuffix
			original := storedDiscussion(t, f)
			if err := os.WriteFile(name, original, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(doc.Path); err != nil {
				t.Fatal(err)
			}
			*report.Address.Start, *report.Address.End = tc.start, tc.end
			if err := Update(doc, func(candidate *File) error {
				*candidate = f
				return nil
			}); err == nil || !bytes.Equal(storeBytes(t, name), original) {
				t.Error("published invalid evidence")
			}
			for _, hidden := range []bool{false, true} {
				if hidden {
					mergeAction(t, &f, "delete-thread", th.ID, "")
				}
				data := storedDiscussion(t, f)
				if err := os.WriteFile(name, data, 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := Load(doc.Path); err == nil {
					t.Errorf("read invalid range on matching source (hidden=%t)", hidden)
				}
				if _, _, err := LoadWithAssets(doc, nil); err == nil {
					t.Errorf("projected invalid range on matching source (hidden=%t)", hidden)
				}
				later := document.Snapshot{Path: doc.Path, Markdown: []byte("x")}
				_, history, err := LoadWithAssets(later, nil)
				if err != nil || !bytes.Equal(storedDiscussion(t, history), data) {
					t.Fatalf("lost historical evidence (hidden=%t): %v", hidden, err)
				}
				if !hidden && history.Threads[0].AddressStates(later.Revision())[report.ID] != AddressStale {
					t.Fatal("historical range is not stale")
				}
			}
		})
	}
}

func TestStoreInitialization(t *testing.T) {
	doc := storeDocument(t)
	dir := filepath.Dir(doc.Path)
	file, err := Load(doc.Path)
	if err != nil || file.Version != 1 || file.DocumentID != "" || file.Threads == nil || len(file.Threads) != 0 {
		t.Fatalf("missing review: %+v, %v", file, err)
	}
	rejected := errors.New("invalid selection")
	if err := Update(doc, func(*File) error { return rejected }); !errors.Is(err, rejected) {
		t.Fatalf("rejected annotation: %v", err)
	}
	storeFiles(t, dir, "notes")

	init := func(*File) error { return nil }
	if err := Update(doc, init); err != nil {
		t.Fatal(err)
	}
	name := doc.Path + ".doct.json"
	before := storeBytes(t, name)
	if !bytes.Contains(before, []byte("\n  \"threads\": []\n")) || !bytes.HasSuffix(before, []byte("\n")) {
		t.Fatalf("expected indented JSON with an empty array and final newline: %s", before)
	}
	info, err := os.Stat(name)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected a private sidecar: %v, %v", info, err)
	}
	if err := Update(doc, init); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(storeBytes(t, name), before) || !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) {
		t.Fatal("reinitialization changed the review or source")
	}
	storeFiles(t, dir, "notes", "notes.doct.json")
}

func TestStoreLongReviewBasename(t *testing.T) {
	doc := storeDocument(t)
	s := propose(t, doc, 0, "café", "tea")
	dir := filepath.Dir(doc.Path)
	base := strings.Repeat("n", 255-len(sidecarSuffix))
	long := filepath.Join(dir, base)
	for _, suffix := range []string{"", sidecarSuffix} {
		if err := os.Rename(doc.Path+suffix, long+suffix); err != nil {
			t.Fatal(err)
		}
	}
	doc.Path = long
	reply := func(f *File) error { return f.Threads[0].Reply("reader", "agreed") }
	if err := Update(doc, reply); err != nil {
		t.Fatal(err)
	}
	_, markdown, review := stagedAcceptance(t, doc, s, "tea\r\n")
	markdown.discard()
	review.discard()
	if err := Update(doc, reply); err == nil {
		t.Fatal("ignored interrupted acceptance for long basename")
	}
	if _, err := Accept(doc.Path, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	f, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	thread := f.Threads[0]
	if len(thread.Messages) != 2 || thread.Messages[1].Body != "agreed" ||
		thread.Suggestions[0].Status != "accepted" || string(storeBytes(t, doc.Path)) != "tea\r\n" {
		t.Fatalf("lost review history or edit: %+v", thread)
	}
	storeFiles(t, dir, base, base+sidecarSuffix)
}

func TestStoreConcurrentReplies(t *testing.T) {
	doc := storeDocument(t)
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "café", nil)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := Update(doc, func(f *File) error {
		thread, err := f.Add(a, "original", "")
		if err == nil {
			id = thread.ID
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	name := doc.Path + ".doct.json"
	before := storeBytes(t, name)
	reader, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	want := map[string]bool{}
	for i := range writers {
		body := fmt.Sprintf("reply %d", i)
		want[body] = true
		go func() {
			<-start
			results <- Update(doc, func(f *File) error {
				thread, err := f.Find(id)
				if err != nil {
					return err
				}
				return thread.Reply("reader", body)
			})
		}()
	}
	close(start)
	for range writers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if got, err := io.ReadAll(reader); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("open reader did not retain a complete old snapshot: %s, %v", got, err)
	}
	file, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := file.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range thread.Messages {
		if !want[m.Body] {
			t.Errorf("unexpected or duplicate reply %q", m.Body)
		}
		delete(want, m.Body)
	}
	if len(want) != 0 {
		t.Errorf("lost replies: %v", want)
	}
	storeFiles(t, filepath.Dir(name), "notes", "notes.doct.json")
}

func TestStoreFailedUpdatePreservesReview(t *testing.T) {
	doc := storeDocument(t)
	if err := Update(doc, func(*File) error { return nil }); err != nil {
		t.Fatal(err)
	}
	name := doc.Path + ".doct.json"
	before := storeBytes(t, name)
	for _, tc := range []struct {
		name string
		fn   func(*File) error
	}{
		{"rejected callback", func(f *File) error {
			f.DocumentID = "discarded"
			return errors.New("stop")
		}},
		{"invalid update", func(f *File) error {
			f.DocumentID = "\xff"
			return nil
		}},
		{"changed source", func(f *File) error {
			f.DocumentID = "stale"
			if err := os.WriteFile(doc.Path, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := Update(doc, tc.fn); err == nil {
				t.Fatal("update unexpectedly succeeded")
			}
			if !bytes.Equal(storeBytes(t, name), before) {
				t.Fatal("failed update changed review bytes")
			}
			storeFiles(t, filepath.Dir(name), "notes", "notes.doct.json")
		})
	}
}

func TestStoreStaleInitialization(t *testing.T) {
	doc := storeDocument(t)
	if err := os.WriteFile(doc.Path, []byte("saved externally"), 0600); err != nil {
		t.Fatal(err)
	}
	err := Update(doc, func(*File) error { return nil })
	if !errors.Is(err, ErrRevisionChanged) {
		t.Fatalf("stale source: %v", err)
	}
	storeFiles(t, filepath.Dir(doc.Path), "notes")
}

func TestStoreDestinationReplacedDuringUpdate(t *testing.T) {
	doc := storeDocument(t)
	name := doc.Path + ".doct.json"
	err := Update(doc, func(*File) error { return os.Symlink(doc.Path, name) })
	if err == nil {
		t.Fatal("overwrote a symlink created during update")
	}
	if target, err := os.Readlink(name); err != nil || target != doc.Path {
		t.Fatalf("sidecar changed: %q, %v", target, err)
	}
	storeFiles(t, filepath.Dir(name), "notes", "notes.doct.json")
}

func TestStoreTemporaryFileFailure(t *testing.T) {
	doc := storeDocument(t)
	if err := Update(doc, func(*File) error { return nil }); err != nil {
		t.Fatal(err)
	}
	before := storeBytes(t, doc.Path+".doct.json")
	moved := filepath.Join(t.TempDir(), "moved")
	err := Update(doc, func(f *File) error {
		// Make the temporary file's parent unavailable, even when run as root.
		if err := os.Rename(filepath.Dir(doc.Path), moved); err != nil {
			t.Fatal(err)
		}
		f.DocumentID = "discarded"
		return nil
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing directory: %v", err)
	}
	if !bytes.Equal(storeBytes(t, filepath.Join(moved, "notes.doct.json")), before) {
		t.Fatal("failed temp creation changed review bytes")
	}
	storeFiles(t, moved, "notes", "notes.doct.json")
}

func TestStoreRejectsInvalidSidecars(t *testing.T) {
	doc := storeDocument(t)
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "café", nil)
	if err != nil {
		t.Fatal(err)
	}
	file := NewFile()
	if _, err := file.Add(a, "author", "comment"); err != nil {
		t.Fatal(err)
	}
	file.Threads[0].CreatedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	name := doc.Path + ".doct.json"
	for _, tc := range []struct{ name, from, to string }{
		{"truncated", string(data), string(data[:len(data)-1])},
		{"trailing", string(data), string(data) + ` {}`},
		{"v2 without history", `"version":1`, `"version":2`},
		{"deliveries before v4", `"version":1`, `"version":3,"deliveries":[]`},
		{"v4 without deliveries", `"version":1`, `"version":4`},
		{"unsupported version", `"version":1`, `"version":999`},
		{"unknown nested field", `"body":`, `"other":42,"body":`},
		{"wrong case", `"document_id":`, `"Document_ID":`},
		{"duplicate field", `"start":0`, `"st\u0061rt":1,"start":0`},
		{"missing offset", `"start":0,`, ``},
		{"null offset", `"start":0`, `"start":null`},
		{"null optional field", `"start":0`, `"start":0,"before":null`},
		{"unsupported precision", `03:04:05Z`, `03:04:05.1234567891Z`},
		{"malformed timestamp", `03:04:05Z`, `03:04:05,01Z`},
		{"invalid UTF-8", `comment`, "bad\xff"},
		{"unpaired high surrogate", `comment`, `bad\uD800`},
		{"unpaired low surrogate", `comment`, `bad\udc00`},
		{"invalid pair", `comment`, `bad\udc00\ud800`},
		{"invalid model", `"open"`, `"archived"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := bytes.Replace(data, []byte(tc.from), []byte(tc.to), 1)
			if err := os.WriteFile(name, bad, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(doc.Path); err == nil {
				t.Fatal("loaded invalid sidecar")
			}
			if err := Update(doc, func(*File) error {
				t.Fatal("passed invalid sidecar to callback")
				return nil
			}); err == nil {
				t.Fatal("updated invalid sidecar")
			}
			if !bytes.Equal(storeBytes(t, name), bad) {
				t.Fatal("invalid sidecar was overwritten")
			}
			storeFiles(t, filepath.Dir(name), "notes", "notes.doct.json")
		})
	}
}

func TestArtifactStorageUpgrade(t *testing.T) {
	a, target := regionEvidence()
	for version := 1; version <= 4; version++ {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			doc := document.Snapshot{Path: filepath.Join(t.TempDir(), "design.md"), Markdown: []byte(regionSource)}
			if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
				t.Fatal(err)
			}
			f := managementFixture(t)
			switch version {
			case 2:
				f.Stamp(&f.Threads[0], Access{Role: "commenter", Name: "Ben", Key: []byte("authority")})
				localChange(t, &f, "edit", f.Controls(&f.Threads[0], Access{})[1], "correction")
			case 3:
				f = answeredReview(t)
			case 4:
				f = storedBatch(t)
			}
			th := &f.Threads[0]
			if err := th.Assign("reviewer"); err != nil {
				t.Fatal(err)
			}
			if _, err := th.Suggest(th.Anchor, "Ada", "change"); err != nil {
				t.Fatal(err)
			}
			name := doc.Path + sidecarSuffix
			before := storedDiscussion(t, f)
			if err := os.WriteFile(name, before, 0600); err != nil {
				t.Fatal(err)
			}
			read, err := Load(doc.Path)
			if err != nil || read.Version != version || !bytes.Equal(storeBytes(t, name), before) {
				t.Fatalf("inspection migrated v%d: %v", version, err)
			}
			invalid := target
			invalid.Rect.Height = 0
			if err := Update(doc, func(f *File) error {
				_, err := f.AddTarget(a, invalid, "Lee", "invalid")
				return err
			}); err == nil || !bytes.Equal(storeBytes(t, name), before) {
				t.Fatal("invalid selection published a change")
			}
			if err := Update(doc, func(f *File) error {
				_, err := f.AddTarget(a, target, "Lee", "Move this?")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			upgraded, err := Load(doc.Path)
			if err != nil || upgraded.Version != 5 || len(upgraded.Threads) != len(f.Threads)+1 {
				t.Fatalf("failed to upgrade v%d on first artifact comment: %v", version, err)
			}
			added := upgraded.Threads[len(f.Threads)]
			if added.Target != target || added.Anchor != a || added.OriginalQuote != a.Quote {
				t.Fatal("lost the exact artifact selection")
			}
			upgraded.Version, upgraded.Threads = version, upgraded.Threads[:len(f.Threads)]
			if !bytes.Equal(storedDiscussion(t, upgraded), before) || !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) {
				t.Fatal("upgrade changed prior discussion, history, deliveries or Markdown")
			}
		})
	}
}

func TestStoredRegionRequiresOriginalSourceBeforeRecovery(t *testing.T) {
	doc := document.Snapshot{Path: filepath.Join(t.TempDir(), "plan.md"), Markdown: []byte(regionSource)}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	f := regionReview(t)
	th := &f.Threads[0]
	th.Anchor.Start++
	// Commit the erroneous selection to the recovery history itself. The
	// retained copy is internally consistent but disagrees with the source.
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	bad := storedDiscussion(t, f)
	name := doc.Path + sidecarSuffix
	if err := os.WriteFile(name, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(doc.Path); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("accepted or disclosed inconsistent private selection: %v", err)
	}
	if err := Update(doc, func(*File) error {
		t.Error("gave corrupt recovery data to updater")
		return nil
	}); err == nil || !bytes.Equal(storeBytes(t, name), bad) {
		t.Fatal("published an update with mismatched retained evidence")
	}
}

func TestArtifactStorageRejectsInvalidRecovery(t *testing.T) {
	doc := storeDocument(t)
	f := regionReview(t)
	localChange(t, &f, "delete-thread", f.Controls(&f.Threads[0], Access{})[0], "")
	bad := bytes.Replace(storedDiscussion(t, f), []byte(`"version": 5`), []byte(`"version": 3`), 1)
	name := doc.Path + sidecarSuffix
	if err := os.WriteFile(name, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(doc.Path); err == nil || strings.Contains(err.Error(), "private.svg") {
		t.Fatalf("read or exposed a hidden region under v3: %v", err)
	}
	if err := Update(doc, func(*File) error {
		t.Fatal("provided corrupt private history to updater")
		return nil
	}); err == nil || !bytes.Equal(storeBytes(t, name), bad) {
		t.Fatal("overwrote an invalid recovery copy")
	}
}

func TestStoreValidUnicodeEscapes(t *testing.T) {
	doc := storeDocument(t)
	data := []byte(`{"document_id":"\ud834\uDD1E\\ud800\ufffd","version":1,"threads":[]}`)
	if err := os.WriteFile(doc.Path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := Load(doc.Path)
	if err != nil || file.DocumentID != "\U0001D11E\\ud800\ufffd" {
		t.Fatalf("lost valid Unicode: %q, %v", file.DocumentID, err)
	}
}

func TestStoreRejectsNonregularSidecars(t *testing.T) {
	for _, kind := range []string{"directory", "fifo", "symlink", "dangling symlink"} {
		t.Run(kind, func(t *testing.T) {
			doc := storeDocument(t)
			name := doc.Path + ".doct.json"
			target := filepath.Join(t.TempDir(), "other")
			var err error
			switch kind {
			case "directory":
				err = os.Mkdir(name, 0700)
			case "fifo":
				err = syscall.Mkfifo(name, 0600)
			case "symlink", "dangling symlink":
				if kind == "symlink" {
					if err := os.WriteFile(target, []byte(`{"version":1,"document_id":"valid","threads":[]}`), 0600); err != nil {
						t.Fatal(err)
					}
				}
				err = os.Symlink(target, name)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(doc.Path); err == nil {
				t.Fatal("loaded nonregular sidecar")
			}
			if err := Update(doc, func(*File) error { return nil }); err == nil {
				t.Fatal("updated nonregular sidecar")
			}
			after, err := os.Lstat(name)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("replaced nonregular sidecar: %v", err)
			}
			storeFiles(t, filepath.Dir(name), "notes", "notes.doct.json")
		})
	}
}

func TestStoreRefusesSourceAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes")
	name := path + ".doct.json"
	data := []byte(`{"version":1,"document_id":"source","threads":[]}`)
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(name, path); err != nil {
		t.Fatal(err)
	}
	doc, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	err = Update(doc, func(f *File) error { f.DocumentID = "changed"; return nil })
	if err == nil || !strings.Contains(err.Error(), "same file") {
		t.Fatalf("source alias: %v", err)
	}
	if !bytes.Equal(storeBytes(t, path), data) {
		t.Fatal("changed source through sidecar")
	}
	storeFiles(t, filepath.Dir(path), "notes", "notes.doct.json")
}
