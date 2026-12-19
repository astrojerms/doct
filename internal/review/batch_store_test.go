//go:build darwin || linux

package review

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func TestPresentationBatchAnswerCheckedPublication(t *testing.T) {
	b := newBoundCase(t, false)
	doc, req := batchVote(b.DocumentID())
	req.Note = "Shared note"
	req.Comments = append(req.Comments, DraftComment{Quote: "~~~", Body: "Also a comment"})
	save := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(b.doc.Path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(doc.Markdown)
	before := storeBytes(t, b.reviewPath)
	attempt := func(interrupt bool) error {
		return b.UpdateWithAssets(nil, nil, func(source *Source, f *File) (bool, error) {
			_, write, err := f.SubmitWithSource(source, req, preambleSection)
			if interrupt {
				if err != nil || !write || f.Version != 8 {
					t.Fatalf("expected staged answer before interruption: write=%v, err=%v", write, err)
				}
				save(append(doc.Markdown, '\n'))
			}
			return write, err
		})
	}
	if err := attempt(true); !errors.Is(err, ErrRevisionChanged) || !bytes.Equal(before, storeBytes(t, b.reviewPath)) {
		t.Fatalf("save during send allowed a partial upgrade: %v", err)
	}
	if err := attempt(false); !errors.Is(err, ErrSubmissionConflict) || !bytes.Equal(before, storeBytes(t, b.reviewPath)) {
		t.Fatalf("uncommitted retry ignored revision: %v", err)
	}
	save(doc.Markdown)
	if err := attempt(false); err != nil {
		t.Fatal(err)
	}
	committed := storeBytes(t, b.reviewPath)
	f, err := DecodeShared(committed)
	if err != nil || f.Version != 8 || len(f.Deliveries) != 1 || len(f.Threads) != 3 || !bytes.Equal(storeBytes(t, b.doc.Path), doc.Markdown) {
		t.Fatalf("send did not commit the whole batch on the original revision: %v", err)
	}
	// Losing the response now means uncertainty. A changed binding must
	// fail before the operation can return a receipt or prove rejection.
	binding := f.Deliveries[0].Items[0].AnswerDigest
	bad := bytes.Replace(committed, []byte(binding), []byte(digest([]byte("substitution"))), 1)
	if err := os.WriteFile(b.reviewPath, bad, 0600); err != nil {
		t.Fatal(err)
	}
	err = b.UpdateWithAssets(nil, nil, func(*Source, *File) (bool, error) {
		t.Fatal("checked intent on inconsistent stored evidence")
		return false, nil
	})
	if err == nil || !bytes.Equal(bad, storeBytes(t, b.reviewPath)) {
		t.Fatalf("damaged binding acknowledged or repaired: %v", err)
	}
}

func TestPresentationBatchAnswerRecordLimit(t *testing.T) {
	b := newBoundCase(t, false)
	const quote = "```doct-question\nversion: 1\nid: checks\nkind: checklist\nprompt: Verified?\noption: a One\noption: b Two\n```"
	if err := os.WriteFile(b.doc.Path, []byte(quote), 0600); err != nil {
		t.Fatal(err)
	}
	before := storeBytes(t, b.reviewPath)
	attempt := func(options []string) error {
		return b.UpdateWithAssets(nil, nil, func(source *Source, f *File) (bool, error) {
			// Existing thread and suggestion plus a thread, message,
			// delivery and item leave room for just one checked option.
			th := &f.Threads[0]
			th.Messages = make([]Message, MaxSharedRecords-7)
			for i := range th.Messages {
				th.Messages[i] = Message{ID: strconv.Itoa(i), CreatedAt: th.CreatedAt, Author: "A", Body: "B"}
			}
			req := Submission{ReviewID: storageReview, DocumentID: f.DocumentID, Instance: "live",
				Revision: source.Revision(), SubmissionID: storageSend, Author: "Jo",
				Comments: []DraftComment{batchAnswer(0, quote, "checks", "checklist", options)}}
			_, write, err := f.SubmitWithSource(source, req, preambleSection)
			return write, err
		})
	}
	if err := attempt([]string{"a", "b"}); !errors.Is(err, ErrReviewCapacity) || !bytes.Equal(before, storeBytes(t, b.reviewPath)) {
		t.Fatalf("extra answer array entry did not reject whole publication: %v", err)
	}
	if err := attempt([]string{"a"}); err != nil {
		t.Fatalf("exact array limit: %v", err)
	}
}

func TestPresentationBatchRejectsCorruptedReplay(t *testing.T) {
	b := newBoundCase(t, false)
	doc, images, req := mixedBatch(t, b.DocumentID())
	if err := os.WriteFile(b.doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	attempt := func() error {
		return b.UpdateChecked(nil, func(doc document.Snapshot, f *File) (bool, error) {
			_, write, err := f.SubmitWithAssets(doc, req, preambleSection, images)
			return write, err
		})
	}
	if err := attempt(); err != nil {
		t.Fatal(err)
	}
	data := storeBytes(t, b.reviewPath)
	f, err := DecodeShared(data)
	if err != nil {
		t.Fatal(err)
	}
	items := f.Deliveries[0].Items
	bad := bytes.Replace(data, []byte(items[1].TargetDigest), []byte(items[2].TargetDigest), 1)
	if err := os.WriteFile(b.reviewPath, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if err := attempt(); err == nil || !bytes.Equal(bad, storeBytes(t, b.reviewPath)) {
		t.Fatalf("replay acknowledged or repaired corrupt delivery: %v", err)
	}
	if _, err := b.ObserveFeedback(func(document.Snapshot, *File) error {
		t.Fatal("projected feedback with a substituted region")
		return nil
	}); err == nil {
		t.Fatal("read succeeded with a substituted region")
	}
}

func boundReplyBatch(t *testing.T) (boundCase, Submission) {
	t.Helper()
	b := newBoundCase(t, false)
	doc, f, err := b.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	return b, Submission{
		ReviewID: storageReview, DocumentID: b.DocumentID(),
		Instance: "live", Revision: doc.Revision(), SubmissionID: "draft-ABCDEFGHIJ",
		Author: "Jo", Note: "Two questions",
		Comments: []DraftComment{
			{Start: 0, Quote: "café", Body: "One?"},
			{Start: 3, Quote: "é", Body: "Two?"},
		},
		Replies: []DraftReply{inspectedReply(&f, 0, 0, "First reply"), inspectedReply(&f, 0, 2, "Second reply")},
	}
}

func TestPresentationBatchConcurrentReplies(t *testing.T) {
	for _, competing := range []string{"retry", "send", "finish"} {
		t.Run(competing, func(t *testing.T) {
			b, send := boundReplyBatch(t)
			other := send
			if competing != "retry" {
				other.SubmissionID = "competing-request"
			}
			if competing == "finish" {
				other.Note, other.Comments, other.Replies, other.Finish = "", nil, nil, true
			}
			type outcome struct {
				receipt Receipt
				write   bool
				err     error
			}
			start := make(chan struct{})
			results := make(chan outcome, 2)
			for _, req := range []Submission{send, other} {
				go func() {
					<-start
					var result outcome
					result.err = b.UpdateWithAssets(nil, nil, func(doc *Source, f *File) (bool, error) {
						var err error
						result.receipt, result.write, err = f.SubmitWithSource(doc, req, batchSection)
						return result.write, err
					})
					results <- result
				}()
			}
			close(start)
			a, bResult := <-results, <-results
			if !a.write {
				a, bResult = bResult, a
			}
			if a.err != nil || !a.write {
				t.Fatalf("no publication: %+v, %+v", a, bResult)
			}
			switch competing {
			case "retry":
				if bResult.err != nil || bResult.write || !reflect.DeepEqual(a.receipt, bResult.receipt) {
					t.Fatalf("concurrent retry: %+v, %+v", a, bResult)
				}
			case "send":
				if !errors.Is(bResult.err, ErrSubmissionConflict) || bResult.write {
					t.Fatalf("both sends used the same inspected state: %+v, %+v", a, bResult)
				}
			case "finish":
				if bResult.write {
					if bResult.err != nil || a.receipt.Finish == bResult.receipt.Finish {
						t.Fatalf("send before finish: %+v, %+v", a, bResult)
					}
				} else if !a.receipt.Finish || !errors.Is(bResult.err, ErrSubmissionConflict) {
					t.Fatalf("finish before send: %+v, %+v", a, bResult)
				}
			}
			doc, f, err := b.Read(nil)
			if err != nil {
				t.Fatal(err)
			}
			cursor, done := f.DeliveryState(send.ReviewID)
			sent := !a.receipt.Finish || bResult.write
			wantVersion, wantThreads, wantCursor := 4, 1, 1
			if sent {
				wantVersion, wantThreads = 6, 3
				if competing == "finish" {
					wantCursor++
				}
			}
			if cursor != wantCursor || done != (competing == "finish") || doc.Revision() != send.Revision ||
				f.Version != wantVersion || len(f.Threads) != wantThreads || len(f.Threads[0].Messages) != wantThreads {
				t.Fatalf("partial publication: cursor=%d finished=%t file=%+v", cursor, done, f)
			}
		})
	}
}

func TestPresentationBatchCheckedPublication(t *testing.T) {
	for _, failure := range []string{"save", "revoked", "revoked on replay"} {
		t.Run(failure, func(t *testing.T) {
			b, req := boundReplyBatch(t)
			active := true
			check := func(string) error {
				if !active {
					return ErrDenied
				}
				return nil
			}
			attempt := func(interrupt, replay bool) error {
				return b.UpdateChecked(check, func(doc document.Snapshot, f *File) (bool, error) {
					_, write, err := f.Submit(doc, req, batchSection)
					if err != nil || write == replay {
						t.Fatalf("submit before interruption: write=%t, replay=%t, err=%v", write, replay, err)
					}
					if interrupt {
						// Lose the precondition after preparing the entire candidate,
						// before the store rechecks it at the publication boundary.
						if failure == "save" {
							if err := os.WriteFile(b.doc.Path, []byte("café\r\nmore"), 0600); err != nil {
								t.Fatal(err)
							}
						} else {
							active = false
						}
					}
					return write, err
				})
			}
			replay := failure == "revoked on replay"
			if replay {
				if err := attempt(false, false); err != nil {
					t.Fatal(err)
				}
			}
			before := storeBytes(t, b.reviewPath)
			want := ErrDenied
			if failure == "save" {
				want = ErrRevisionChanged
			}
			if err := attempt(true, replay); !errors.Is(err, want) || !bytes.Equal(before, storeBytes(t, b.reviewPath)) {
				t.Fatalf("publication after lost precondition: got %v, want %v and unchanged review", err, want)
			}
		})
	}
}
