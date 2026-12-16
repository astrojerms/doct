//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
)

func writeMergeInput(t *testing.T, name string, f File) []byte {
	t.Helper()
	data, err := encodeReview(&f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMergeDriverPublishesOnlyOurs(t *testing.T) {
	t.Chdir(t.TempDir())
	base, ours, theirs := mergeExample(t), mergeExample(t), mergeExample(t)
	ours.Threads[0].Assignee = "someone"
	theirs.Threads[0].Messages = append(theirs.Threads[0].Messages, mergeReply("other", 2))
	baseData := writeMergeInput(t, "base", base)
	oursData := writeMergeInput(t, "our file", ours)
	theirsData := writeMergeInput(t, "theirs", theirs)
	reader, err := os.Open("our file")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := Merge("base", "our file", "theirs"); err != nil {
		t.Fatal(err)
	}
	old, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(old, oursData) {
		t.Fatalf("open reader lost original snapshot: %s, %v", old, err)
	}
	theirs.Threads[0].Assignee = "someone"
	want, err := encodeReview(&theirs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(storeBytes(t, "our file"), want) || !bytes.Equal(storeBytes(t, "base"), baseData) ||
		!bytes.Equal(storeBytes(t, "theirs"), theirsData) {
		t.Fatal("merge did not update exactly OURS with the combined discussion")
	}
	storeFiles(t, ".", "base", "our file", "theirs")
}

func TestMergeConflictPreservesInputs(t *testing.T) {
	left, right := modelSelection(t, "left"), modelSelection(t, "right")
	for _, tc := range []struct {
		name, reason string
		change       func(base, ours, theirs *File)
	}{
		{"document", "document", func(_, _, b *File) { b.DocumentID = "unrelated" }},
		{"divergent submissions", "deliveries", func(_, a, b *File) {
			mergeSubmit(t, a, mergePresentationA, "operation-number-1", "first intention")
			mergeSubmit(t, b, mergePresentationA, "operation-number-1", "different intention")
		}},
		{"both rewrote region", "artifact selection", func(base, a, b *File) {
			mergeRegions(t, base)
			base.Deliveries = nil
			*a, *b = mergeSnapshot(t, *base), mergeSnapshot(t, *base)
			a.Threads[1].Target.Rect.Width--
			b.Threads[1].Target.Rect.Width--
		}},
		{"removed region binding", "deliveries", func(base, a, b *File) {
			mergeRegions(t, base)
			*a, *b = mergeSnapshot(t, *base), mergeSnapshot(t, *base)
			a.Threads[1].Target = artifact.Target{}
			a.Deliveries[0].Items[0].TargetDigest = ""
		}},
		{"thread deleted", "deleted", func(_, a, _ *File) { a.Threads = []Thread{} }},
		{"reply deleted on both sides", "deleted", func(_, a, b *File) {
			a.Threads[0].Messages, b.Threads[0].Messages = []Message{}, []Message{}
		}},
		{"proposal removed", "deleted", func(_, _, b *File) { b.Threads[0].Suggestions = nil }},
		{"proposal order", "order", func(_, a, _ *File) {
			s := a.Threads[0].Suggestions
			s[0], s[1] = s[1], s[0]
		}},
		{"assignment", "assignee", func(_, a, b *File) { a.Threads[0].Assignee, b.Threads[0].Assignee = "", "new" }},
		{"different selections", "anchor", func(_, a, b *File) {
			a.Threads[0].Anchor, b.Threads[0].Anchor = left, right
		}},
		{"original quote rewritten", "original quote", func(_, a, _ *File) { a.Threads[0].OriginalQuote = "rewrite" }},
		{"thread author rewritten", "author", func(_, a, b *File) { a.Threads[0].Author, b.Threads[0].Author = "new", "new" }},
		{"message rewritten", "message", func(_, _, b *File) { b.Threads[0].Messages[0].Body = "rewrite" }},
		{"proposal rebased", "proposal", func(_, a, _ *File) { a.Threads[0].Suggestions[0].Anchor = left }},
		{"replacement rewritten", "proposal", func(_, _, b *File) { b.Threads[0].Suggestions[1].Replacement = "no deletion" }},
		{"competing decisions", "decision", func(_, a, b *File) {
			a.Threads[0].Suggestions[0].Status, b.Threads[0].Suggestions[0].Status = "accepted", "rejected"
		}},
		{"final decision reverted", "decision", func(base, _, _ *File) { base.Threads[0].Suggestions[0].Status = "accepted" }},
		{"new thread collision", "additions", func(base, a, _ *File) {
			base.Threads = []Thread{}
			a.Threads[0].Messages[0].Body = "incompatible first message"
		}},
		{"new message collision", "message", func(base, a, _ *File) {
			base.Threads[0].Messages = []Message{}
			a.Threads[0].Messages[0].Author = "different"
		}},
		{"new suggestion collision", "decision", func(base, a, _ *File) {
			base.Threads[0].Suggestions = nil
			a.Threads[0].Suggestions[0].Status = "accepted"
		}},
		{"ID reused across histories", "duplicate ID", func(_, a, b *File) {
			a.Threads[0].Messages = append(a.Threads[0].Messages, mergeReply("collision", 3))
			s := b.Threads[0].Suggestions[0]
			s.ID = "collision"
			b.Threads[0].Suggestions = append(b.Threads[0].Suggestions, s)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			base, ours, theirs := mergeExample(t), mergeExample(t), mergeExample(t)
			tc.change(&base, &ours, &theirs)
			baseData := writeMergeInput(t, "base", base)
			oursData := writeMergeInput(t, "ours", ours)
			theirsData := writeMergeInput(t, "theirs", theirs)
			err := Merge("base", "ours", "theirs")
			if err == nil || !strings.Contains(err.Error(), "merge conflict") || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want merge conflict about %q, got %v", tc.reason, err)
			}
			if !bytes.Equal(storeBytes(t, "base"), baseData) || !bytes.Equal(storeBytes(t, "ours"), oursData) ||
				!bytes.Equal(storeBytes(t, "theirs"), theirsData) {
				t.Fatal("conflict changed an input")
			}
			storeFiles(t, ".", "base", "ours", "theirs")
		})
	}
}

func TestMergeDriverStrictInputs(t *testing.T) {
	for _, name := range []string{"base", "ours", "theirs"} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			f := mergeExample(t)
			writeMergeInput(t, "base", f)
			ours := writeMergeInput(t, "ours", f)
			writeMergeInput(t, "theirs", f)
			for _, bad := range []string{
				"", "{", `{"version":2,"document_id":"doc","threads":[]}`,
				strings.Replace(string(ours), `"version": 1`, `"unknown": 1, "version": 1`, 1),
				strings.Replace(string(ours), `"version": 1`, `"version": 1, "version": 1`, 1),
				strings.Replace(string(ours), `"id": "first"`, `"id": "topic"`, 1),
			} {
				if err := os.WriteFile(name, []byte(bad), 0600); err != nil {
					t.Fatal(err)
				}
				if err := Merge("base", "ours", "theirs"); err == nil {
					t.Fatalf("accepted corrupt %s: %q", name, bad)
				}
				if string(storeBytes(t, name)) != bad || name != "ours" && !bytes.Equal(storeBytes(t, "ours"), ours) {
					t.Fatal("invalid input was repaired or output replaced")
				}
			}
			storeFiles(t, ".", "base", "ours", "theirs")
		})
	}
}

func TestMergeDriverRecordLimit(t *testing.T) {
	empty := strings.Repeat("{},", MaxSharedRecords-1) + "{}"
	for _, tc := range []struct{ name, threads string }{
		{"base", empty + ",{}"},
		{"ours", `{"messages":[` + empty + `]}`},
		{"theirs", `{"\u0073uggestions":[` + empty + `]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			f := mergeExample(t)
			before := map[string][]byte{
				"base":   writeMergeInput(t, "base", f),
				"ours":   writeMergeInput(t, "ours", f),
				"theirs": writeMergeInput(t, "theirs", f),
			}
			before[tc.name] = []byte(`{"version":1,"document_id":"doc","threads":[` + tc.threads + `]}`)
			if err := os.WriteFile(tc.name, before[tc.name], 0600); err != nil {
				t.Fatal(err)
			}
			if err := Merge("base", "ours", "theirs"); err == nil || !strings.Contains(err.Error(), "record limit") {
				t.Fatalf("expected rejection before decoding the malformed history, got %v", err)
			}
			for name, data := range before {
				if !bytes.Equal(storeBytes(t, name), data) {
					t.Fatalf("merge modified %s", name)
				}
			}
			storeFiles(t, ".", "base", "ours", "theirs")
		})
	}
}

func TestMergeDriverByteLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	f := mergeExample(t)
	base := writeMergeInput(t, "base", f)
	ours := writeMergeInput(t, "ours", f)
	writeMergeInput(t, "theirs", f)
	if err := os.Truncate("theirs", MaxSharedBytes+1); err != nil {
		t.Fatal(err)
	}
	if err := Merge("base", "ours", "theirs"); err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("expected size rejection before decoding, got %v", err)
	}
	if !bytes.Equal(storeBytes(t, "base"), base) || !bytes.Equal(storeBytes(t, "ours"), ours) {
		t.Fatal("oversized input changed another sidecar")
	}
	if info, err := os.Stat("theirs"); err != nil || info.Size() != MaxSharedBytes+1 {
		t.Fatal("oversized input replaced or removed")
	}
	storeFiles(t, ".", "base", "ours", "theirs")
}

func TestMergeDriverInterruptedAcceptanceCaseAlias(t *testing.T) {
	doc := storeDocument(t)
	s := propose(t, doc, 0, "café", "tea")
	tx, markdown, _ := stagedAcceptance(t, doc, s, "tea\r\n")
	if err := tx.publish(markdown, &tx.source); err != nil {
		t.Fatal(err)
	}
	ours := doc.Path + ".DOCT.JSON"
	// On case-sensitive filesystems give the alias the same initial inode.
	if _, err := os.Stat(ours); os.IsNotExist(err) {
		if err := os.Link(tx.review.name, ours); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	base, theirs := doc.Path+".base", doc.Path+".theirs"
	pending := writeMergeInput(t, base, f)
	f.Threads[0].Suggestions[0].Status = "rejected"
	rejected := writeMergeInput(t, theirs, f)
	marker := doc.Path + intentSuffix
	journal := storeBytes(t, marker)
	if err := Merge(base, ours, theirs); err == nil || !strings.Contains(err.Error(), "interrupted acceptance") {
		t.Fatalf("merged over an interrupted acceptance: %v", err)
	}
	for name, want := range map[string][]byte{base: pending, ours: pending, theirs: rejected, marker: journal, doc.Path: markdown.data} {
		if !bytes.Equal(storeBytes(t, name), want) {
			t.Fatalf("merge modified %s", name)
		}
	}
	if _, err := Accept(doc.Path, s.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestMergeDriverUnsafeFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	base := mergeExample(t)
	original := writeMergeInput(t, "base", base)
	writeMergeInput(t, "ours", base)
	writeMergeInput(t, "doc.doct.json", base)
	base.Threads[0].Assignee = "other"
	other := writeMergeInput(t, "theirs", base)
	if err := os.WriteFile("doc.doct.txn", []byte("interrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("ours", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("ours", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, names := range [][3]string{
		{"missing", "ours", "theirs"}, {"base", "missing", "theirs"}, {"base", "ours", "missing"},
		{"base", "base", "theirs"}, {"base", "ours", "alias"}, {"link", "ours", "theirs"},
		{"base", "link", "theirs"}, {"base", "ours", "."}, {"base", "doc.doct.json", "theirs"},
	} {
		if err := Merge(names[0], names[1], names[2]); err == nil {
			t.Fatalf("accepted unsafe inputs %q", names)
		}
	}
	if target, err := os.Readlink("link"); err != nil || target != "ours" {
		t.Fatalf("symlink replaced: %q, %v", target, err)
	}
	for _, name := range []string{"ours", "base", "alias", "doc.doct.json"} {
		if !bytes.Equal(storeBytes(t, name), original) {
			t.Fatalf("unsafe merge changed %s", name)
		}
	}
	if !bytes.Equal(storeBytes(t, "theirs"), other) || string(storeBytes(t, "doc.doct.txn")) != "interrupted" {
		t.Fatal("changed other input or recovery file")
	}
	storeFiles(t, ".", "alias", "base", "doc.doct.json", "doc.doct.txn", "link", "ours", "theirs")
}
