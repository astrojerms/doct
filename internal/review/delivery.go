package review

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
)

const (
	maxSubmissionAuthor   = 4096
	maxSubmissionComments = 100
)

// Delivery is permanent submission evidence, not a snapshot of the discussion.
// Items refer only to opening messages; their bodies live on the threads.
type Delivery struct {
	ReviewID     string         `json:"review_id"`
	SubmissionID string         `json:"submission_id"`
	Cursor       int            `json:"cursor"`
	Author       string         `json:"author"`
	Revision     string         `json:"revision"`
	Digest       string         `json:"digest"`
	Note         string         `json:"note,omitempty"`
	Finish       bool           `json:"finish,omitempty"`
	Items        []DeliveryItem `json:"items,omitempty"`
}

// DeliveryItem preserves the original occurrence even after reattachment.
type DeliveryItem struct {
	ThreadID     string `json:"thread_id"`
	MessageID    string `json:"message_id"`
	Start        int    `json:"start"`
	SectionID    string `json:"section_id"`
	SectionStart int    `json:"section_start"`
	TargetDigest string `json:"target_digest,omitempty"`
}

func threadTargetDigest(t *Thread) string {
	return targetDigest(t.Target, t.Anchor)
}

// A typed anchor contains only the original revision, start and exact quote.
// Commit to that selection and its meaning, never to mutable message content
// or current placement. Text deliveries keep their original v4 encoding.
func targetDigest(target artifact.Target, a anchor.Anchor) string {
	if target.IsZero() {
		return ""
	}
	return stateDigest(struct {
		Target artifact.Target `json:"target"`
		Anchor anchor.Anchor   `json:"anchor"`
	}{target, a})
}

func ValidReviewID(id string) bool {
	return len(id) == 26 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func ValidSubmissionID(id string) bool {
	return len(id) >= 16 && len(id) <= 64 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") == ""
}

// DeliveryState reports the latest position in one presentation, not in
// other presentations sharing this document.
func (f *File) DeliveryState(reviewID string) (cursor int, finished bool) {
	for i := len(f.Deliveries) - 1; i >= 0; i-- {
		d := &f.Deliveries[i]
		if d.ReviewID == reviewID {
			return d.Cursor, d.Finish
		}
	}
	return 0, false
}

// Outline IDs contain a 12-byte label digest and a one-based occurrence.
// Each preceding heading occupies at least one byte of the reviewed source.
var deliveryHeading = regexp.MustCompile(`^s[0-9a-f]{24}-[1-9][0-9]*$`)

func validDeliverySection(id string, offset, start int) bool {
	if offset < 0 || offset > start || start >= MaxSharedBytes {
		return false
	}
	if id == "preamble" {
		return offset == 0
	}
	if !deliveryHeading.MatchString(id) {
		return false
	}
	_, occurrence, _ := strings.Cut(id, "-")
	n, err := strconv.Atoi(occurrence)
	return err == nil && n <= offset+1
}

// Presentation streams may interleave, including after a Git merge. Each
// stream preserves its own operation order and the creation order of its
// threads. A thread can be submitted only once across the entire document.
func (f *File) validateDeliveries(ids map[string]bool) error {
	if len(f.Deliveries) == 0 {
		return nil
	}
	type stream struct {
		cursor, lastThread int
		finished           bool
	}
	streams := make(map[string]stream)
	seen := make(map[[2]string]bool, len(f.Deliveries))
	var threads map[string]int
	for i := range f.Deliveries {
		d := &f.Deliveries[i]
		key := [2]string{d.ReviewID, d.SubmissionID}
		if !ValidReviewID(d.ReviewID) || ids[d.ReviewID] || !ValidSubmissionID(d.SubmissionID) || seen[key] {
			return fmt.Errorf("delivery %d: invalid or duplicate identity", i)
		}
		seen[key] = true
		s := streams[d.ReviewID]
		if s.finished || d.Cursor != s.cursor+1 {
			return fmt.Errorf("delivery %d: invalid order or already finished", i)
		}
		if len(d.Author) > maxSubmissionAuthor || !validText(d.Author) || !validDigest(d.Revision) || !validDigest(d.Digest) {
			return fmt.Errorf("delivery %d: invalid attribution, revision or digest", i)
		}
		if d.Finish != (d.Note == "" && d.Items == nil) || d.Note != "" && !validText(d.Note) ||
			d.Items != nil && (len(d.Items) == 0 || len(d.Items) > maxSubmissionComments) {
			return fmt.Errorf("delivery %d: expected feedback or an explicit finish", i)
		}
		if len(d.Items) != 0 && threads == nil {
			threads = make(map[string]int, len(f.Threads))
			for j := range f.Threads {
				threads[f.Threads[j].ID] = j + 1
			}
		}
		for j, item := range d.Items {
			pos := threads[item.ThreadID]
			if pos <= s.lastThread || !validDeliverySection(item.SectionID, item.SectionStart, item.Start) ||
				!f.matchesOpener(&f.Threads[pos-1], d, item) {
				return fmt.Errorf("delivery %d item %d: invalid opening comment reference", i, j)
			}
			delete(threads, item.ThreadID)
			s.lastThread = pos
		}
		s.cursor, s.finished = d.Cursor, d.Finish
		streams[d.ReviewID] = s
	}
	return nil
}

// Validation may inspect private evidence. Projection must instead use only
// visible threads and non-withdrawn messages, never Saved or Retired.
func (f *File) matchesOpener(t *Thread, d *Delivery, item DeliveryItem) bool {
	if item.TargetDigest != "" && (f.Version < 5 || !validDigest(item.TargetDigest)) {
		return false
	}
	h := f.history(t.ID)
	if t.Hidden() {
		if h.Saved == nil {
			// Retirement preserves the position and ordinary message origin,
			// not the quote, author or body of the deleted discussion.
			if len(h.Retired) == 0 {
				return false
			}
			r := h.Retired[0]
			origin := msgDigest(Message{ID: r.ID, Author: d.Author, CreatedAt: r.CreatedAt})
			return r.ID == item.MessageID && r.Decision == "" && r.CreatedAt.Equal(t.CreatedAt) &&
				r.Origin != r.Current && r.Origin == retiredOpenerOrigin(origin, item.TargetDigest)
		}
		t = h.Saved
	}
	if t.Author != d.Author || len(t.Messages) == 0 || len(t.OriginalQuote) > MaxSharedBytes-item.Start ||
		item.TargetDigest != threadTargetDigest(t) {
		return false
	}
	m := &t.Messages[0]
	if m.ID != item.MessageID || m.Author != d.Author || !m.CreatedAt.Equal(t.CreatedAt) ||
		m.typed() || m.Agent || f.history(m.ID).Owner != "" {
		return false
	}
	// Only text can be explicitly reattached. No other operation can
	// change the reviewed quote, revision or start.
	for _, step := range h.Steps {
		if step.Op == "reattach" {
			return t.Target.IsZero()
		}
	}
	return t.Anchor.Revision == d.Revision && t.Anchor.Start == item.Start && t.Anchor.Quote == t.OriginalQuote
}
