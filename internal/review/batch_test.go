package review

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func batchFixture() (File, document.Snapshot, Submission) {
	f := NewFile()
	doc := document.Snapshot{Markdown: []byte("éaaa\r\n## A\r\naaa")}
	req := Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID,
		Instance: "live", Revision: doc.Revision(), SubmissionID: "draft-ABCDEFGHIJ",
		Author: " Jo ", Note: "Two questions:\r\n",
		Comments: []DraftComment{
			{Start: 14, Quote: "aa", Body: "Last occurrence?"},
			{Start: 3, Quote: "aa", Body: "  Another **one**?\n"},
			{Start: 0, Quote: "éaaa\r\n", Body: "Compare these."},
		},
	}
	return f, doc, req
}

func batchSection(start int) (string, int) {
	if start >= 7 {
		return "s559aead08264d5795d390971-1", 7
	}
	return "preamble", 0
}

func TestPresentationBatchTargets(t *testing.T) {
	f, doc, req := batchFixture()
	var starts []int
	receipt, write, err := f.Submit(doc, req, func(start int) (string, int) {
		starts = append(starts, start)
		return batchSection(start)
	})
	if err != nil || !write || f.Version != 4 || len(f.Deliveries) != 1 || len(f.Threads) != 3 {
		t.Fatalf("submit: write=%t err=%v file=%+v", write, err, f)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	d := f.Deliveries[0]
	if d.Author != req.Author || d.Note != req.Note || d.Finish || len(d.Items) != 3 || !slices.Equal(starts, []int{14, 3, 0}) {
		t.Fatalf("delivery: %+v, section starts requested: %v", d, starts)
	}
	want := Receipt{
		ReviewID: req.ReviewID, DocumentID: f.DocumentID, Instance: req.Instance,
		Revision: doc.Revision(), SubmissionID: req.SubmissionID, Cursor: 1,
	}
	for i, c := range req.Comments {
		thread := &f.Threads[i]
		if thread.Author != req.Author || thread.Status != "open" || thread.OriginalQuote != c.Quote ||
			thread.Anchor.Start != c.Start || thread.Anchor.Quote != c.Quote || thread.Anchor.Revision != req.Revision || len(thread.Messages) != 1 {
			t.Fatalf("thread %d: %+v", i, thread)
		}
		m := thread.Messages[0]
		if m.Body != c.Body || m.Author != req.Author || m.typed() || m.Agent {
			t.Fatalf("opener %d: %+v", i, m)
		}
		id, offset := batchSection(c.Start)
		item := DeliveryItem{ThreadID: thread.ID, MessageID: m.ID, Start: c.Start, SectionID: id, SectionStart: offset}
		if d.Items[i] != item {
			t.Fatalf("item %d: got %+v, want %+v", i, d.Items[i], item)
		}
		want.ThreadIDs = append(want.ThreadIDs, thread.ID)
	}
	if !reflect.DeepEqual(receipt, want) {
		t.Fatalf("receipt: got %+v, want %+v", receipt, want)
	}
}

func rejectBatch(t *testing.T, f *File, doc document.Snapshot, req Submission, want error) {
	t.Helper()
	before := stateDigest(f)
	r, write, err := f.Submit(doc, req, func(int) (string, int) {
		t.Fatal("computed section before checking all preconditions and targets")
		return "", 0
	})
	if !errors.Is(err, want) || write || !reflect.DeepEqual(r, Receipt{}) || stateDigest(f) != before {
		t.Fatalf("rejected batch: receipt=%+v write=%t err=%v, want %v and no mutation", r, write, err, want)
	}
}

func TestPresentationBatchRejectsWholeRequest(t *testing.T) {
	for name, change := range map[string]func(*Submission){
		"missing review":     func(r *Submission) { r.ReviewID = "" },
		"missing document":   func(r *Submission) { r.DocumentID = "" },
		"missing instance":   func(r *Submission) { r.Instance = "" },
		"missing revision":   func(r *Submission) { r.Revision = "" },
		"short ID":           func(r *Submission) { r.SubmissionID = r.SubmissionID[:15] },
		"long ID":            func(r *Submission) { r.SubmissionID = strings.Repeat("x", 65) },
		"invalid ID":         func(r *Submission) { r.SubmissionID += "/" },
		"blank author":       func(r *Submission) { r.Author = "\t " },
		"long author":        func(r *Submission) { r.Author = strings.Repeat("é", 2048) + "a" },
		"empty":              func(r *Submission) { r.Note, r.Comments = "", nil },
		"blank note":         func(r *Submission) { r.Note, r.Comments = " \n", nil },
		"bad note encoding":  func(r *Submission) { r.Note = "\xff" },
		"blank body":         func(r *Submission) { r.Comments[1].Body = " \n" },
		"missing body":       func(r *Submission) { r.Comments[1].Body = "" },
		"bad body encoding":  func(r *Submission) { r.Comments[1].Body = "\xff" },
		"empty quote":        func(r *Submission) { r.Comments[1].Quote = "" },
		"split encoding":     func(r *Submission) { r.Comments[2].Quote = "\xc3" },
		"negative start":     func(r *Submission) { r.Comments[1].Start = -1 },
		"overflowing end":    func(r *Submission) { r.Comments[1].Start = math.MaxInt },
		"wrong occurrence":   func(r *Submission) { r.Comments[1].Start = 4 },
		"normalized newline": func(r *Submission) { r.Comments[2].Quote = "éaaa\n" },
		"too many comments":  func(r *Submission) { r.Comments = slices.Repeat(r.Comments[:1], 101) },
		"finish with note":   func(r *Submission) { r.Finish, r.Comments = true, nil },
		"finish with inline": func(r *Submission) { r.Finish, r.Note = true, "" },
	} {
		t.Run(name, func(t *testing.T) {
			f, doc, req := batchFixture()
			change(&req)
			rejectBatch(t, &f, doc, req, ErrInvalidSubmission)
		})
	}
}

func TestPresentationBatchLimits(t *testing.T) {
	f, doc, req := batchFixture()
	req.Author = strings.Repeat("é", 2048)
	req.SubmissionID = strings.Repeat("a_7-", 16)
	req.Note = ""
	req.Comments = slices.Repeat(req.Comments[2:], 100)
	r, write, err := f.Submit(doc, req, batchSection)
	if err != nil || !write || len(r.ThreadIDs) != 100 || len(f.Threads) != 100 || f.Threads[99].Author != req.Author {
		t.Fatalf("boundary values: %v, write=%t, threads=%d", err, write, len(f.Threads))
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPresentationBatchConflict(t *testing.T) {
	f, doc, req := batchFixture()
	changed := document.Snapshot{Markdown: []byte("éaaa\r\n## A\r\naaa!")}
	rejectBatch(t, &f, changed, req, ErrSubmissionConflict)
	if _, write, err := f.Submit(doc, req, batchSection); err != nil || !write {
		t.Fatalf("unchanged retry: %v, write=%t", err, write)
	}
	for name, change := range map[string]func(*Submission){
		"document": func(r *Submission) { r.DocumentID = "replacement" },
		"revision": func(r *Submission) { r.Revision = changed.Revision() },
		"author":   func(r *Submission) { r.Author = "Jo" },
		"note":     func(r *Submission) { r.Note += "!" },
		"body":     func(r *Submission) { r.Comments[1].Body += "!" },
		"order":    func(r *Submission) { slices.Reverse(r.Comments) },
		"start":    func(r *Submission) { r.Comments[1].Start = 2 },
		"quote":    func(r *Submission) { r.Comments[1].Quote = "a" },
		"finish":   func(r *Submission) { r.Finish, r.Note, r.Comments = true, "", nil },
	} {
		t.Run(name, func(t *testing.T) {
			other := req
			other.Comments = slices.Clone(req.Comments)
			change(&other)
			rejectBatch(t, &f, doc, other, ErrSubmissionConflict)
		})
	}
}

func TestPresentationBatchReplayRewrittenIntent(t *testing.T) {
	for _, change := range []string{"author", "note", "finish", "quote", "opener", "retired opener"} {
		t.Run(change, func(t *testing.T) {
			f, doc, req := batchFixture()
			if change == "author" || change == "finish" {
				req.Comments = nil
			}
			if _, _, err := f.Submit(doc, req, batchSection); err != nil {
				t.Fatal(err)
			}
			// Change internally consistent evidence without changing the
			// normalized intent digest supplied by the original operation.
			d := &f.Deliveries[0]
			switch change {
			case "author":
				d.Author = "Another reviewer"
			case "note":
				d.Note = "A different note"
			case "finish":
				d.Note, d.Finish = "", true
			case "quote":
				f.Threads[0].OriginalQuote, f.Threads[0].Anchor.Quote = "a", "a"
			case "opener", "retired opener":
				f.Threads[0].Messages[0].Body = "A different question"
				if change == "retired opener" {
					localChange(t, &f, "delete-thread", f.Controls(&f.Threads[0], Access{})[0], "")
					f = f.SharingCopy()
				}
			}
			f = reloadDiscussion(t, f)
			rejectBatch(t, &f, doc, req, ErrPublicationUncertain)
		})
	}
}

func TestPresentationBatchReplayAfterFinish(t *testing.T) {
	f, doc, req := batchFixture()
	first, write, err := f.Submit(doc, req, batchSection)
	if err != nil || !write {
		t.Fatalf("send: %v, write=%t", err, write)
	}
	control := f.Controls(&f.Threads[0], Access{})[1]
	if _, err := f.Manage("delete", control.ID, control.Guard, "", "", Access{}); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "edit", f.Controls(&f.Threads[1], Access{})[1], "A correction")
	localChange(t, &f, "delete-thread", f.Controls(&f.Threads[2], Access{})[0], "")
	f = f.SharingCopy()
	doc.Markdown = []byte("replacement source")
	note := req
	note.Revision, note.SubmissionID, note.Comments = doc.Revision(), "second-ABCDEFGHIJ", nil
	second, write, err := f.Submit(doc, note, nil)
	if err != nil || !write || second.Cursor != 2 || second.Finish || second.ThreadIDs == nil || len(second.ThreadIDs) != 0 {
		t.Fatalf("note only: %+v, write=%t, %v", second, write, err)
	}
	finish := note
	finish.SubmissionID, finish.Finish, finish.Note = "finish-ABCDEFGHIJ", true, ""
	third, write, err := f.Submit(doc, finish, nil)
	if err != nil || !write || third.Cursor != 3 || !third.Finish || third.ThreadIDs == nil || len(third.ThreadIDs) != 0 {
		t.Fatalf("finish: %+v, write=%t, %v", third, write, err)
	}
	data, err := encodeReview(&f)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Threads) != 3 || !loaded.Threads[0].Messages[0].Deleted || loaded.Threads[0].Status != "open" {
		t.Fatalf("note or finish changed discussion: %+v", loaded.Threads)
	}
	before := stateDigest(&loaded)
	note.Comments = []DraftComment{} // equivalent to omitted
	for i, retry := range []Submission{req, note, finish} {
		want := []Receipt{first, second, third}[i]
		retry.Instance, want.Instance = "resumed", "resumed"
		got, write, err := loaded.Submit(doc, retry, nil)
		if err != nil || write || !reflect.DeepEqual(got, want) || stateDigest(&loaded) != before {
			t.Fatalf("replay %d: got %+v, want %+v without write, write=%t, err=%v", i, got, want, write, err)
		}
	}
}

func TestPresentationBatchFinishAlone(t *testing.T) {
	f, doc, req := batchFixture()
	finish := req
	finish.Finish, finish.Note, finish.Comments = true, "", nil
	r, write, err := f.Submit(doc, finish, nil)
	if err != nil || !write || !r.Finish || r.Cursor != 1 || len(f.Threads) != 0 || f.Version != 4 {
		t.Fatalf("finish: %+v, write=%t, %v", r, write, err)
	}
	finish.SubmissionID += "2"
	rejectBatch(t, &f, doc, finish, ErrSubmissionConflict)
	req.SubmissionID += "3"
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	// The same document and operation ID in a separate presentation start
	// an independent stream, without reopening the finished presentation.
	req.ReviewID, req.SubmissionID = "ZYXWVUTSRQPONMLKJIHGFEDCBA", r.SubmissionID
	other, write, err := f.Submit(doc, req, batchSection)
	if err != nil || !write || other.Cursor != 1 || other.Finish || len(other.ThreadIDs) != 3 {
		t.Fatalf("second presentation: %+v, write=%t, %v", other, write, err)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	if cursor, finished := f.DeliveryState(r.ReviewID); cursor != 1 || !finished {
		t.Fatalf("original presentation: cursor=%d, finished=%t", cursor, finished)
	}
}
