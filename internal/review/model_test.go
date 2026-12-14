package review

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func modelSelection(t *testing.T, quote string) anchor.Anchor {
	t.Helper()
	doc := document.Snapshot{Markdown: []byte("Review " + quote + " here.")}
	a, err := anchor.Select(doc.Markdown, doc.Revision(), quote, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDiscussionHistory(t *testing.T) {
	f := NewFile()
	original := modelSelection(t, "**café**\r\n")
	const body = "  What about `x`?\r\n\r\n    code  \n"
	thread, err := f.Add(original, "Ada", body)
	if err != nil {
		t.Fatal(err)
	}
	if thread.Status != "open" || thread.Author != "Ada" || thread.Anchor != original || len(thread.Messages) != 1 {
		t.Fatalf("new comment: %+v", thread)
	}
	first := thread.Messages[0]
	if first.Author != "Ada" || first.Body != body {
		t.Fatalf("first message: %+v", first)
	}
	id, created := thread.ID, thread.CreatedAt
	thread.SetResolved(true)
	thread.SetResolved(true)
	if err := thread.Reply("Bo", "not yet"); err == nil {
		t.Fatal("accepted reply to resolved thread")
	}
	if err := f.Reattach(thread, modelSelection(t, "replacement")); err != nil {
		t.Fatal(err)
	}
	latest := modelSelection(t, "revised")
	if err := f.Reattach(thread, latest); err != nil {
		t.Fatal(err)
	}
	if thread.Status != "resolved" {
		t.Fatal("reattaching reopened the thread")
	}

	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var loaded File
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if err := loaded.Validate(); err != nil {
		t.Fatal(err)
	}
	if loaded.DocumentID != f.DocumentID {
		t.Fatal("document identity changed on reload")
	}
	thread, err = loaded.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	if thread.Status != "resolved" || thread.Anchor != latest || thread.OriginalQuote != original.Quote {
		t.Fatalf("lost selection or status: %+v", thread)
	}
	thread.SetResolved(false)
	thread.SetResolved(false)
	const reply = "\tYes, **here**.  "
	if err := thread.Reply("Bo", reply); err != nil {
		t.Fatal(err)
	}
	got := loaded.Threads[0]
	if got.Author != "Ada" || got.CreatedAt != created || got.ID != id || got.Status != "open" || got.Anchor != latest {
		t.Fatalf("lost thread history: %+v", got)
	}
	if len(got.Messages) != 2 || got.Messages[0] != first || got.Messages[1].Author != "Bo" || got.Messages[1].Body != reply {
		t.Fatalf("lost message history: %+v", got.Messages)
	}
	if err := loaded.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestHighlightCanBeDiscussed(t *testing.T) {
	f := NewFile()
	a := modelSelection(t, "\r\n")
	highlight, err := f.Add(a, "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	if highlight.Messages == nil || len(highlight.Messages) != 0 || highlight.Status != "open" {
		t.Fatalf("new highlight: %+v", highlight)
	}
	id := highlight.ID
	other, err := f.Add(a, "Ada", "same passage, separate discussion")
	if err != nil {
		t.Fatal(err)
	}
	other.SetResolved(true)
	highlight, err = f.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := highlight.Reply("Bo", "Why the line break?"); err != nil {
		t.Fatal(err)
	}
	if highlight.Author != "Ada" || highlight.OriginalQuote != "\r\n" || len(highlight.Messages) != 1 || highlight.Messages[0].Author != "Bo" {
		t.Fatalf("first reply to highlight: %+v", highlight)
	}
	if f.Threads[0].ID != id || f.Threads[1].Status != "resolved" || len(other.Messages) != 1 {
		t.Fatalf("threads on same passage interfered: %+v", f.Threads)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidEditsPreserveReview(t *testing.T) {
	f := NewFile()
	a := modelSelection(t, "one")
	thread, err := f.Add(a, "Ada", "initial")
	if err != nil {
		t.Fatal(err)
	}
	before := *thread
	before.Messages = []Message{thread.Messages[0]}
	for _, bad := range []string{"", "  \t\n", "\xff"} {
		if _, err := f.Find(bad); err == nil {
			t.Errorf("found invalid ID %q", bad)
		}
		if _, err := f.Add(a, bad, ""); err == nil {
			t.Errorf("accepted highlight author %q", bad)
		}
		if bad != "" {
			if _, err := f.Add(a, "Bo", bad); err == nil {
				t.Errorf("accepted comment %q", bad)
			}
		}
		if err := thread.Reply(bad, "text"); err == nil {
			t.Errorf("accepted reply author %q", bad)
		}
		if err := thread.Reply("Bo", bad); err == nil {
			t.Errorf("accepted reply %q", bad)
		}
	}
	if _, err := f.Find(thread.Messages[0].ID); err == nil {
		t.Fatal("looked up a thread by message ID")
	}
	badRevision, badContext := a, a
	badRevision.Revision = "sha256:abc"
	badContext.Context = ""
	for _, bad := range []anchor.Anchor{badRevision, badContext} {
		if _, err := f.Add(bad, "Ada", "comment"); err == nil {
			t.Errorf("accepted bad selection: %+v", bad)
		}
		if err := f.Reattach(thread, bad); err == nil {
			t.Errorf("reattached to bad selection: %+v", bad)
		}
	}
	if f.Version != 1 || f.History != nil || len(f.Threads) != 1 || !reflect.DeepEqual(f.Threads[0], before) {
		t.Fatalf("invalid edits changed review: %+v", f)
	}
}

func TestValidateCorruptReview(t *testing.T) {
	a := modelSelection(t, "one")
	for _, tc := range []struct {
		name    string
		corrupt func(*File, *Thread, *Message)
	}{
		{"version", func(f *File, _ *Thread, _ *Message) { f.Version++ }},
		{"document ID", func(f *File, _ *Thread, _ *Message) { f.DocumentID = " " }},
		{"null threads", func(f *File, _ *Thread, _ *Message) { f.Threads = nil }},
		{"document collision", func(f *File, th *Thread, _ *Message) { th.ID = f.DocumentID }},
		{"duplicate thread", func(f *File, th *Thread, _ *Message) { th.ID = f.Threads[0].ID }},
		{"thread ID", func(_ *File, th *Thread, _ *Message) { th.ID = "" }},
		{"author", func(_ *File, th *Thread, _ *Message) { th.Author = "\xff" }},
		{"time", func(_ *File, th *Thread, _ *Message) { th.CreatedAt = time.Time{} }},
		{"status", func(_ *File, th *Thread, _ *Message) { th.Status = "detached" }},
		{"lost quote", func(_ *File, th *Thread, _ *Message) { th.OriginalQuote = "" }},
		{"invalid quote", func(_ *File, th *Thread, _ *Message) { th.OriginalQuote = "\xff" }},
		{"invalid start", func(_ *File, th *Thread, _ *Message) { th.Anchor.Start = -1 }},
		{"missing context", func(_ *File, th *Thread, _ *Message) { th.Anchor.Context = "" }},
		{"wrong algorithm", func(_ *File, th *Thread, _ *Message) { th.Anchor.Revision = "sha512:" + strings.Repeat("a", 64) }},
		{"short digest", func(_ *File, th *Thread, _ *Message) { th.Anchor.Revision = "sha256:" + strings.Repeat("a", 63) }},
		{"invalid hex", func(_ *File, th *Thread, _ *Message) { th.Anchor.Revision = "sha256:" + strings.Repeat("z", 64) }},
		{"upper case", func(_ *File, th *Thread, _ *Message) { th.Anchor.Revision = "sha256:" + strings.Repeat("A", 64) }},
		{"null messages", func(_ *File, th *Thread, _ *Message) { th.Messages = nil }},
		{"message ID", func(_ *File, _ *Thread, m *Message) { m.ID = "" }},
		{"thread collision", func(_ *File, th *Thread, m *Message) { m.ID = th.ID }},
		{"duplicate across threads", func(f *File, _ *Thread, m *Message) { m.ID = f.Threads[0].Messages[0].ID }},
		{"message author", func(_ *File, _ *Thread, m *Message) { m.Author = " " }},
		{"message time", func(_ *File, _ *Thread, m *Message) { m.CreatedAt = time.Time{} }},
		{"blank body", func(_ *File, _ *Thread, m *Message) { m.Body = "\n" }},
		{"invalid body", func(_ *File, _ *Thread, m *Message) { m.Body = "\xff" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFile()
			for _, body := range []string{"first", "second"} {
				if _, err := f.Add(a, "Ada", body); err != nil {
					t.Fatal(err)
				}
			}
			th := &f.Threads[1]
			tc.corrupt(&f, th, &th.Messages[0])
			if err := f.Validate(); err == nil {
				t.Fatal("accepted corrupt review")
			}
		})
	}
}
