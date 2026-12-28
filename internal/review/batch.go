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
	"github.com/astrojerms/doct/internal/question"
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
	Replies      []DraftReply   `json:"replies,omitempty"`
}

type DraftComment struct {
	Start  int              `json:"start"`
	Quote  string           `json:"quote"`
	Body   string           `json:"body,omitempty"` // empty only for an omitted answer explanation
	Target artifact.Target  `json:"target,omitzero"`
	Answer *question.Answer `json:"answer,omitempty"`
}

// CheckSubmissionField supplements strictjson.Decode for fields whose
// omission differs from an explicit zero or empty string.
func CheckSubmissionField(field string, value any) error {
	switch field {
	case "comments":
		keys := value.(map[string]bool)
		if !keys["start"] || keys["answer"] && keys["target"] {
			return ErrInvalidSubmission
		}
	case "replies":
		if !value.(map[string]bool)["index"] {
			return ErrInvalidSubmission
		}
	case "body", "note":
		if value == "" {
			return ErrInvalidSubmission
		}
	}
	return nil
}

// Keep the request unchanged: explicitly supplying the generated summary
// is a different intent from omitting the explanation.
func (c *DraftComment) openingBody() string {
	if c.Answer != nil && c.Body == "" {
		return c.Answer.Summary()
	}
	return c.Body
}

// DraftReply occupies Index in the combined preview. Comments fill the
// remaining positions. Guard describes the whole thread before this send.
type DraftReply struct {
	Index    int    `json:"index"`
	ThreadID string `json:"thread_id"`
	Guard    string `json:"guard"`
	Body     string `json:"body"`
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
	ReplyIDs     []string `json:"reply_ids,omitempty"`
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
	total := len(req.Comments) + len(req.Replies)
	if req.Finish {
		if req.Note != "" || total != 0 {
			return fmt.Errorf("%w: finish cannot include feedback", ErrInvalidSubmission)
		}
		return nil
	}
	if (req.Note != "" || total == 0) && !validText(req.Note) {
		return fmt.Errorf("%w: expected a nonblank cover note, comment or reply", ErrInvalidSubmission)
	}
	if total > maxSubmissionComments {
		return fmt.Errorf("%w: at most %d comments and replies combined", ErrInvalidSubmission, maxSubmissionComments)
	}
	var answered map[string]bool
	for i := range req.Comments {
		c := &req.Comments[i]
		if c.Quote == "" || !utf8.ValidString(c.Quote) || c.Start < 0 {
			return fmt.Errorf("%w: comment %d needs an exact selection", ErrInvalidSubmission, i+1)
		}
		if (c.Answer == nil || c.Body != "") && !validText(c.Body) {
			return fmt.Errorf("%w: comment %d needs a nonblank body", ErrInvalidSubmission, i+1)
		}
		if c.Answer != nil {
			if !c.Target.IsZero() || question.ValidateOriginal(c.Quote, c.Answer) != nil {
				return fmt.Errorf("%w: comment %d has an invalid answer", ErrInvalidSubmission, i+1)
			}
			if answered == nil {
				answered = make(map[string]bool)
			}
			if answered[c.Answer.QuestionID] {
				return fmt.Errorf("%w: comment %d answers a question twice", ErrInvalidSubmission, i+1)
			}
			answered[c.Answer.QuestionID] = true
		} else if !c.Target.IsZero() && c.Target.Validate() != nil {
			return fmt.Errorf("%w: comment %d has an invalid artifact target", ErrInvalidSubmission, i+1)
		}
	}
	previous := -1
	for i := range req.Replies {
		r := &req.Replies[i]
		if r.Index <= previous || r.Index >= total {
			return fmt.Errorf("%w: reply %d has an invalid preview position", ErrInvalidSubmission, i+1)
		}
		if !validText(r.ThreadID) || !validText(r.Guard) || !validText(r.Body) {
			return fmt.Errorf("%w: reply %d needs a thread ID, guard and nonblank body", ErrInvalidSubmission, i+1)
		}
		previous = r.Index
	}
	return nil
}

// The field order and JSON tags above define the stored digest. Omitted and
// empty lists are equivalent. Instance guards the current connection,
// not the identity of the durable operation across a resume.
func (req Submission) digest() string {
	req.Instance = ""
	return stateDigest(req)
}

func (req Submission) digestFor(reviewerID string) string {
	digest := req.digest()
	if reviewerID == "" {
		return digest
	}
	return stateDigest([3]string{"doct-protected-presentation-intent-v1", reviewerID, digest})
}

// The digest identifies a replay. Check the delivery and the messages it
// references against that intent before returning their IDs. File validation
// guarantees the new threads occur in order, even across merges.
func (f *File) matchesDelivery(d *Delivery, req *Submission) bool {
	if d.Revision != req.Revision || d.Author != req.Author || d.Note != req.Note ||
		d.Finish != req.Finish || len(d.Items) != len(req.Comments) {
		return false
	}
	threads := f.Threads
	for i := range d.Items {
		item, c := &d.Items[i], &req.Comments[i]
		for len(threads) > 0 && threads[0].ID != item.ThreadID {
			threads = threads[1:]
		}
		if len(threads) == 0 || !f.matchesOriginal(&threads[0], d, item, c) {
			return false
		}
		threads = threads[1:]
	}
	return f.matchesOriginalReplies(d, req.Replies)
}

func (f *File) matchesOriginal(t *Thread, d *Delivery, item *DeliveryItem, c *DraftComment) bool {
	a := anchor.Anchor{Revision: d.Revision, Start: c.Start, Quote: c.Quote}
	if item.Start != c.Start || item.TargetDigest != targetDigest(c.Target, a) ||
		item.AnswerDigest != answerDigest(item.ThreadID, a, c.Answer) {
		return false
	}

	// Reattachment preserves OriginalQuote. After purge, compare only the
	// surviving fingerprints, using the retry itself as the source of text.
	if t.Hidden() {
		h := f.history(t.ID)
		if h.Saved == nil {
			origin := Thread{ID: t.ID, Author: d.Author, CreatedAt: t.CreatedAt, OriginalQuote: c.Quote, Anchor: a, Target: c.Target}
			return h.Origin == threadOrigin(origin) && f.matchesOriginalBody(nil, &h.Retired[0], d.Author, c.openingBody(), c.Answer)
		}
		t = h.Saved
	}
	return t.OriginalQuote == c.Quote && f.matchesOriginalBody(&t.Messages[0], nil, d.Author, c.openingBody(), c.Answer)
}

func (d *Delivery) receipt(documentID, instance string) Receipt {
	ids := make([]string, len(d.Items))
	for i := range d.Items {
		ids[i] = d.Items[i].ThreadID
	}
	r := Receipt{
		ReviewID: d.ReviewID, DocumentID: documentID, Instance: instance, Revision: d.Revision,
		SubmissionID: d.SubmissionID, Cursor: d.Cursor, Finish: d.Finish, ThreadIDs: ids,
	}
	if len(d.Replies) != 0 {
		r.ReplyIDs = make([]string, len(d.Replies))
		for i := range d.Replies {
			r.ReplyIDs[i] = d.Replies[i].MessageID
		}
	}
	return r
}

// Submit uses no image grants. See SubmitWithAssets for publication checks.
func (f *File) Submit(doc document.Snapshot, req Submission, section func(start int) (id string, offset int)) (Receipt, bool, error) {
	return f.SubmitWithAssets(doc, req, section, nil)
}

// SubmitWithAssets uses a standalone snapshot and its image grants.
func (f *File) SubmitWithAssets(doc document.Snapshot, req Submission, section func(start int) (id string, offset int), images asset.Set) (Receipt, bool, error) {
	source := NewSource(doc, images)
	return f.SubmitWithSource(&source, req, section)
}

// SubmitWithSource runs inside Store.UpdateWithAssets, after the caller verifies
// access, presentation ID and live instance. Only the listener's immutable
// grants can verify image regions. Disclose the receipt only if the entire
// checked update succeeds, even for a replay.
func (f *File) SubmitWithSource(doc *Source, req Submission, section func(start int) (id string, offset int)) (Receipt, bool, error) {
	return f.SubmitAsWithSource(doc, req, section, "")
}

// SubmitAsWithSource binds durable intent to the authenticated reviewer, not
// the login instance. The listener must check role, binding and attribution
// under the store lock before calling. An empty reviewerID means open access.
func (f *File) SubmitAsWithSource(doc *Source, req Submission, section func(start int) (id string, offset int), reviewerID string) (Receipt, bool, error) {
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
			if d.Digest != req.digestFor(reviewerID) {
				return Receipt{}, false, fmt.Errorf("%w: submission ID already used for different feedback", ErrSubmissionConflict)
			}
			if !f.matchesDelivery(d, &req) {
				// A matching intent cannot be rejected just because its
				// receipt can no longer be confirmed.
				return Receipt{}, false, ErrPublicationUncertain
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
	for i := range req.Comments {
		c := &req.Comments[i]
		if c.Target.IsZero() {
			if c.Answer != nil && doc.Questions().ValidateAnswer(c.Start, c.Quote, c.Answer) != nil {
				return Receipt{}, false, fmt.Errorf("%w: comment %d does not match an eligible question", ErrInvalidSubmission, i+1)
			}
			a, err := anchor.Select(doc.Markdown, req.Revision, c.Quote, &c.Start)
			if err != nil {
				return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
			}
			anchors[i] = a
			continue
		}
		a, err := doc.Artifacts().Select(c.Target, req.Revision)
		if err != nil || a.Start != c.Start || a.Quote != c.Quote {
			return Receipt{}, false, fmt.Errorf("%w: comment %d does not match the selected artifact", ErrInvalidSubmission, i+1)
		}
		anchors[i] = a
	}
	d := Delivery{
		ReviewID: req.ReviewID, SubmissionID: req.SubmissionID, Cursor: cursor,
		Author: req.Author, Revision: req.Revision, Note: req.Note, Finish: req.Finish, Digest: req.digestFor(reviewerID),
	}
	targets, err := f.stageReplies(doc, req.Replies, &d)
	if err != nil {
		return Receipt{}, false, err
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
			t, err = candidate.Add(a, req.Author, c.openingBody())
		} else {
			t, err = candidate.AddTarget(a, c.Target, req.Author, c.Body)
		}
		if err != nil {
			return Receipt{}, false, fmt.Errorf("%w: comment %d: %v", ErrInvalidSubmission, i+1, err)
		}
		d.Items[i].ThreadID, d.Items[i].MessageID = t.ID, t.Messages[0].ID
		d.Items[i].TargetDigest = threadTargetDigest(t)
		if c.Answer != nil {
			// The caller can reuse its draft for another send. Neither the
			// annotation nor its ordered option IDs may change with it.
			answer := *c.Answer
			if ids, ok := answer.Value.Data.([]string); ok {
				answer.Value.Data = slices.Clone(ids)
			}
			d.bindAnswer(i, t, &answer)
			candidate.Version = max(candidate.Version, 8)
		}
	}
	candidate.Deliveries = append(candidate.Deliveries, d)
	candidate.Version = max(candidate.Version, 4)
	// Only now can we replace existing message lists: candidate.Threads
	// may still share its backing array with the pre-batch review.
	if len(targets) != 0 {
		for _, target := range targets {
			candidate.Threads[target.position].Messages = target.messages
		}
		candidate.Version = max(candidate.Version, 6)
	}
	*f = candidate
	return d.receipt(f.DocumentID, req.Instance), true, nil
}
