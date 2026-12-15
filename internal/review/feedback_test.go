//go:build darwin || linux

package review

import (
	"errors"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

func TestFeedbackProjectionRecheckedBeforeDisclosure(t *testing.T) {
	b := newBoundCase(t, false)
	if err := b.UpdateChecked(nil, func(doc document.Snapshot, f *File) (bool, error) {
		_, write, err := f.Submit(doc, Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID, Instance: "live",
			Revision: doc.Revision(), SubmissionID: "original-ABCDEF1", Author: "Jo",
			Comments: []DraftComment{{Quote: "café", Body: "withdrawn"}},
		}, func(int) (string, int) { return "preamble", 0 })
		return write, err
	}); err != nil {
		t.Fatal(err)
	}
	// Withdraw the opener just after it was projected, without racing a timer.
	var body string
	_, err := b.ObserveFeedback(func(_ document.Snapshot, f *File) error {
		thread := &f.Threads[len(f.Threads)-1]
		body = thread.Messages[0].Body
		if thread.Messages[0].Deleted {
			return nil
		}
		c := f.Controls(thread, Access{})[1]
		return b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
			_, err := f.Manage("delete", c.ID, c.Guard, "", "", Access{})
			return true, err
		})
	})
	if err != nil || body != "" {
		t.Fatalf("withdrawal during projection: body %q, error %v", body, err)
	}
	// Continuous publication must not disclose the last unverified attempt.
	_, err = b.ObserveFeedback(func(document.Snapshot, *File) error {
		return b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
			return true, f.Threads[0].Reply("Jo", "another publication")
		})
	})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("raced every projection: %v", err)
	}
}
