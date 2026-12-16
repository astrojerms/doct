package review

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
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
	Start  int             `json:"start"`
	Quote  string          `json:"quote"`
	Body   string          `json:"body"`
	Target artifact.Target `json:"target,omitzero"`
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
	for i := range req.Comments {
		c := &req.Comments[i]
		if !validText(c.Body) || c.Quote == "" || !utf8.ValidString(c.Quote) || c.Start < 0 {
			return fmt.Errorf("%w: comment %d needs an exact selection and nonblank body", ErrInvalidSubmission, i+1)
		}
		if !c.Target.IsZero() && c.Target.Validate() != nil {
			return fmt.Errorf("%w: comment %d has an invalid artifact target", ErrInvalidSubmission, i+1)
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

// A replay supplies the original intent even after withdrawal or purge.
// Do not acknowledge a rewritten item and thread that agree with each
// other but no longer describe that intent.
func (d *Delivery) matchesSelections(req Submission) bool {
	if d.Revision != req.Revision || len(d.Items) != len(req.Comments) {
		return false
	}
	for i := range req.Comments {
		c := &req.Comments[i]
		a := anchor.Anchor{Revision: req.Revision, Start: c.Start, Quote: c.Quote}
		if d.Items[i].Start != c.Start || d.Items[i].TargetDigest != targetDigest(c.Target, a) {
			return false
		}
	}
	return true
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

// Submit uses no image grants. See SubmitWithAssets for publication checks.
func (f *File) Submit(doc document.Snapshot, req Submission, section func(start int) (id string, offset int)) (Receipt, bool, error) {
	return f.SubmitWithAssets(doc, req, section, nil)
}

// SubmitWithAssets runs inside Store.UpdateChecked, after the caller verifies
// access, presentation ID and live instance. Only the listener's immutable
// grants can verify new regions. Disclose the receipt only if the entire
// checked update succeeds, even for a replay.
func (f *File) SubmitWithAssets(doc document.Snapshot, req Submission, section func(start int) (id string, offset int), images asset.Set) (Receipt, bool, error) {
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
			if !d.matchesSelections(req) {
				return Receipt{}, false, errors.New("delivery evidence does not match the original submission")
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
	var index *artifact.Index
	for i := range req.Comments {
		c := &req.Comments[i]
		if c.Target.IsZero() {
			a, err := anchor.Select(doc.Markdown, req.Revision, c.Quote, &c.Start)
			if err != nil {
				return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
			}
			anchors[i] = a
			continue
		}
		if index == nil {
			index = artifact.Build(doc.Path, doc.Markdown, images)
		}
		a, err := index.Select(c.Target, req.Revision)
		if err != nil || a.Start != c.Start || a.Quote != c.Quote {
			return Receipt{}, false, fmt.Errorf("%w: comment %d does not match the selected artifact", ErrInvalidSubmission, i+1)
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
		c := &req.Comments[i]
		var t *Thread
		var err error
		if c.Target.IsZero() {
			t, err = candidate.Add(a, req.Author, c.Body)
		} else {
			t, err = candidate.AddTarget(a, c.Target, req.Author, c.Body)
		}
		if err != nil {
			return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
		}
		d.Items[i].ThreadID, d.Items[i].MessageID = t.ID, t.Messages[0].ID
		d.Items[i].TargetDigest = threadTargetDigest(t)
	}
	d.Digest = req.digest()
	candidate.Deliveries = append(candidate.Deliveries, d)
	candidate.Version = max(candidate.Version, 4)
	*f = candidate
	return d.receipt(f.DocumentID, req.Instance), true, nil
}
