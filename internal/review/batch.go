package review

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

var (
	ErrInvalidSubmission  = errors.New("invalid review submission")
	ErrSubmissionConflict = errors.New("review submission conflict")
)

// Submission describes one intended send or finish. A retry keeps the same
// submission ID and payload, including the revision originally reviewed.
type Submission struct {
	ReviewID     string         `json:"review_id"`
	DocumentID   string         `json:"document_id"`
	Instance     string         `json:"instance"`
	Revision     string         `json:"revision"`
	SubmissionID string         `json:"submission_id"`
	Author       string         `json:"author"`
	Note         string         `json:"note,omitempty"`
	Finish       bool           `json:"finish,omitempty"`
	Comments     []DraftComment `json:"comments,omitempty"`
}

type DraftComment struct {
	Start int    `json:"start"`
	Quote string `json:"quote"`
	Body  string `json:"body"`
}

type Receipt struct {
	ReviewID     string   `json:"review_id"`
	DocumentID   string   `json:"document_id"`
	Instance     string   `json:"instance"`
	Revision     string   `json:"revision"`
	SubmissionID string   `json:"submission_id"`
	Cursor       int      `json:"cursor"`
	Finish       bool     `json:"finish"`
	ThreadIDs    []string `json:"thread_ids"`
}

// Validate checks the request's shape and text before transmission or use.
// Submit checks the binding, prior intent, revision and exact selections.
func (req Submission) Validate() error {
	if !ValidReviewID(req.ReviewID) || !ValidSubmissionID(req.SubmissionID) ||
		!validText(req.DocumentID) || !validText(req.Instance) || !validText(req.Revision) {
		return fmt.Errorf("%w: expected review, document, instance, revision and submission IDs", ErrInvalidSubmission)
	}
	if len(req.Author) > maxSubmissionAuthor || !validText(req.Author) {
		return fmt.Errorf("%w: expected a nonblank author up to %d bytes", ErrInvalidSubmission, maxSubmissionAuthor)
	}
	if req.Finish {
		if req.Note != "" || len(req.Comments) != 0 {
			return fmt.Errorf("%w: finish cannot include feedback", ErrInvalidSubmission)
		}
		return nil
	}
	if (req.Note != "" || len(req.Comments) == 0) && !validText(req.Note) {
		return fmt.Errorf("%w: expected a nonblank cover note or comments", ErrInvalidSubmission)
	}
	if len(req.Comments) > maxSubmissionComments {
		return fmt.Errorf("%w: at most %d comments per batch", ErrInvalidSubmission, maxSubmissionComments)
	}
	for i, c := range req.Comments {
		if !validText(c.Body) || c.Quote == "" || !utf8.ValidString(c.Quote) || c.Start < 0 {
			return fmt.Errorf("%w: comment %d needs an exact selection and nonblank body", ErrInvalidSubmission, i+1)
		}
	}
	return nil
}

// The field order and JSON tags above define the stored digest. Omitted and
// empty comment lists are equivalent. Instance guards the current connection,
// not the identity of the durable operation across a resume.
func (req Submission) digest() string {
	req.Instance = ""
	return stateDigest(req)
}

func (d *Delivery) receipt(documentID, instance string) Receipt {
	ids := make([]string, len(d.Items))
	for i := range d.Items {
		ids[i] = d.Items[i].ThreadID
	}
	return Receipt{
		ReviewID: d.ReviewID, DocumentID: documentID, Instance: instance, Revision: d.Revision,
		SubmissionID: d.SubmissionID, Cursor: d.Cursor, Finish: d.Finish, ThreadIDs: ids,
	}
}

// Submit runs inside Store.UpdateChecked, after the caller verifies access,
// presentation ID and live instance. Return the bool to the store and disclose
// the receipt only if the entire checked update succeeds, even for a replay.
func (f *File) Submit(doc document.Snapshot, req Submission, section func(start int) (id string, offset int)) (Receipt, bool, error) {
	if err := req.Validate(); err != nil {
		return Receipt{}, false, err
	}
	if req.DocumentID != f.DocumentID {
		return Receipt{}, false, fmt.Errorf("%w: document changed", ErrSubmissionConflict)
	}

	// Reconcile before checking the current source or terminal state. An
	// earlier operation survives later edits, withdrawals and even finish.
	var last *Delivery
	for i := range f.Deliveries {
		d := &f.Deliveries[i]
		if d.ReviewID != req.ReviewID {
			continue
		}
		if d.SubmissionID == req.SubmissionID {
			if d.Digest != req.digest() {
				return Receipt{}, false, fmt.Errorf("%w: submission ID already used for different feedback", ErrSubmissionConflict)
			}
			return d.receipt(f.DocumentID, req.Instance), false, nil
		}
		last = d
	}
	cursor := 1
	if last != nil {
		if last.Finish {
			return Receipt{}, false, fmt.Errorf("%w: review already finished", ErrSubmissionConflict)
		}
		cursor = last.Cursor + 1
	}
	if req.Revision != doc.Revision() {
		return Receipt{}, false, fmt.Errorf("%w: source revision changed", ErrSubmissionConflict)
	}

	// Validate the entire batch before deriving sections or creating threads.
	anchors := make([]anchor.Anchor, len(req.Comments))
	for i, c := range req.Comments {
		a, err := anchor.Select(doc.Markdown, req.Revision, c.Quote, &c.Start)
		if err != nil {
			return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
		}
		anchors[i] = a
	}
	d := Delivery{
		ReviewID: req.ReviewID, SubmissionID: req.SubmissionID, Cursor: cursor,
		Author: req.Author, Revision: req.Revision, Note: req.Note, Finish: req.Finish,
	}
	if len(anchors) > 0 {
		d.Items = make([]DeliveryItem, len(anchors))
		for i, a := range anchors {
			id, offset := section(a.Start)
			if !validDeliverySection(id, offset, a.Start) {
				return Receipt{}, false, errors.New("invalid review section")
			}
			d.Items[i] = DeliveryItem{Start: a.Start, SectionID: id, SectionStart: offset}
		}
	}
	candidate := *f
	candidate.Threads = slices.Grow(candidate.Threads, len(anchors))
	for i, a := range anchors {
		t, err := candidate.Add(a, req.Author, req.Comments[i].Body)
		if err != nil {
			return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
		}
		d.Items[i].ThreadID, d.Items[i].MessageID = t.ID, t.Messages[0].ID
	}
	d.Digest = req.digest()
	candidate.Deliveries = append(candidate.Deliveries, d)
	candidate.Version = 4
	*f = candidate
	return d.receipt(f.DocumentID, req.Instance), true, nil
}
