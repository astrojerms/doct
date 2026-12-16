//go:build darwin || linux

package review

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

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

func TestPresentationBatchCheckedPublication(t *testing.T) {
	for _, failure := range []string{"save", "revoked", "revoked on replay"} {
		t.Run(failure, func(t *testing.T) {
			b := newBoundCase(t, false)
			req := Submission{
				ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: b.DocumentID(),
				Instance: "live", Revision: b.doc.Revision(), SubmissionID: "draft-ABCDEFGHIJ",
				Author: "Jo", Note: "Two questions",
				Comments: []DraftComment{
					{Start: 0, Quote: "café", Body: "One?"},
					{Start: 3, Quote: "é", Body: "Two?"},
				},
			}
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
