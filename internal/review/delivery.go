package review

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/question"
)

const (
	maxSubmissionAuthor   = 4096
	maxSubmissionComments = 100
)

// Delivery is permanent submission evidence, not a snapshot of the discussion.
// Items refer only to opening messages; their bodies live on the threads.
type Delivery struct {
	ReviewID     string          `json:"review_id"`
	SubmissionID string          `json:"submission_id"`
	Cursor       int             `json:"cursor"`
	Author       string          `json:"author"`
	Revision     string          `json:"revision"`
	Digest       string          `json:"digest"`
	Note         string          `json:"note,omitempty"`
	Finish       bool            `json:"finish,omitempty"`
	Items        []DeliveryItem  `json:"items,omitempty"`
	Replies      []DeliveryReply `json:"replies,omitempty"`
}

// DeliveryItem preserves the original occurrence even after reattachment.
type DeliveryItem struct {
	ThreadID     string `json:"thread_id"`
	MessageID    string `json:"message_id"`
	Start        int    `json:"start"`
	SectionID    string `json:"section_id"`
	SectionStart int    `json:"section_start"`
	TargetDigest string `json:"target_digest,omitempty"`
	AnswerDigest string `json:"answer_digest,omitempty"`
}

// DeliveryReply occupies Index in the combined preview. Items fill the gaps.
type DeliveryReply struct {
	Index     int    `json:"index"`
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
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

// The first action preserves the original mark even after reattachment or
// purge. Without an action the mark itself must still agree: a v1 anchor
// change during merge cannot silently redirect a submitted question.
func (f *File) initialMark(t *Thread) string {
	if steps := f.history(t.ID).Steps; len(steps) != 0 {
		return steps[0].Before
	}
	return markDigest(*t)
}

var replyEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Use the message ID itself to bind the ordinary reply to its delivery slot.
// The request digest covers the body and guard; neither needs a second copy.
// Only immutable evidence participates, so the ID survives moderation.
func (d *Delivery) replyID(index int, threadID, mark string, created time.Time) string {
	data, _ := json.Marshal([...]string{
		"doct-submitted-reply-v1", d.ReviewID, d.SubmissionID, d.Digest, d.Revision, d.Author,
		strconv.Itoa(d.Cursor), strconv.Itoa(index), threadID, mark, created.UTC().Format(time.RFC3339Nano),
	})
	sum := sha256.Sum256(data)
	return replyEncoding.EncodeToString(sum[:16])
}

// A reply may be the first message on a highlight. Its evidence belongs to
// the message, not the thread creator or the thread's creation time.
type replyEvidence struct {
	threadID string
	mark     string
	position int // one-based in the discussion; zero means not found
	message  *Message
	retired  *retired
}

// Index only the requested IDs, visiting even a much-discussed thread once.
// This includes private evidence and must never be used for projection.
func (f *File) replyIndex(deliveries []Delivery) map[string]replyEvidence {
	var index map[string]replyEvidence
	for i := range deliveries {
		for _, reply := range deliveries[i].Replies {
			if index == nil {
				index = make(map[string]replyEvidence, len(deliveries[i].Replies))
			}
			index[reply.MessageID] = replyEvidence{}
		}
	}
	if index == nil {
		return nil
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		if t.Hidden() {
			h := f.history(t.ID)
			if h.Saved == nil {
				for j := range h.Retired {
					r := &h.Retired[j]
					if r.Decision != "" {
						break // suggestions follow all retired messages
					}
					if _, wanted := index[r.ID]; wanted {
						index[r.ID] = replyEvidence{threadID: t.ID, mark: h.Steps[0].Before, position: j + 1, retired: r}
					}
				}
				continue
			}
			t = h.Saved
		}
		var mark string
		for j := range t.Messages {
			// Artifacts always start with an opener. Retirement binds it
			// to the target, so it cannot match a reply's origin either.
			if j == 0 && !t.Target.IsZero() {
				continue
			}
			m := &t.Messages[j]
			if _, wanted := index[m.ID]; wanted {
				if mark == "" {
					mark = f.initialMark(t)
				}
				index[m.ID] = replyEvidence{threadID: t.ID, mark: mark, position: j + 1, message: m}
			}
		}
	}
	return index
}

// Presentation streams may interleave, including after a Git merge. Each
// stream preserves its own opening order and reply order on each discussion.
// Across presentations a thread can recur, but no submitted message can.
func (f *File) validateDeliveries(ids map[string]bool, answers int) error {
	if f.Version == 8 && answers == 0 || answers != 0 && (f.Version < 8 || len(f.Deliveries) == 0) {
		return fmt.Errorf("submitted answers require version 8 or later and delivery evidence")
	}
	var replies map[string]replyEvidence
	if f.Version >= 6 {
		replies = f.replyIndex(f.Deliveries)
		if f.Version == 6 && len(replies) == 0 {
			return fmt.Errorf("version 6 requires submitted replies")
		}
	}
	if len(f.Deliveries) == 0 {
		return nil
	}
	type stream struct {
		cursor, lastThread int
		lastReply          map[string]int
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
		count := len(d.Items) + len(d.Replies)
		if d.Finish != (d.Note == "" && count == 0) || d.Note != "" && !validText(d.Note) ||
			count > maxSubmissionComments || d.Items != nil && len(d.Items) == 0 ||
			d.Replies != nil && (f.Version < 6 || len(d.Replies) == 0) {
			return fmt.Errorf("delivery %d: expected feedback or an explicit finish", i)
		}
		if len(d.Replies) != 0 && s.lastReply == nil {
			s.lastReply = make(map[string]int)
		}
		last := -1
		for j, reply := range d.Replies {
			e := replies[reply.MessageID]
			if reply.Index <= last || reply.Index >= count || e.threadID != reply.ThreadID ||
				e.position <= s.lastReply[reply.ThreadID] || !f.matchesReply(e, d, reply) {
				return fmt.Errorf("delivery %d reply %d: invalid submitted message reference", i, j)
			}
			last = reply.Index
			s.lastReply[reply.ThreadID] = e.position
			// Consume the evidence but reserve the ID against later openers.
			replies[reply.MessageID] = replyEvidence{}
		}
		if len(d.Items) != 0 && threads == nil {
			threads = make(map[string]int, len(f.Threads))
			for j := range f.Threads {
				threads[f.Threads[j].ID] = j + 1
			}
		}
		var questions submittedQuestions
		for j, item := range d.Items {
			pos := threads[item.ThreadID]
			_, submittedReply := replies[item.MessageID]
			if submittedReply || s.lastReply[item.ThreadID] != 0 || pos <= s.lastThread ||
				!validDeliverySection(item.SectionID, item.SectionStart, item.Start) ||
				!f.matchesOpener(&f.Threads[pos-1], d, item) {
				return fmt.Errorf("delivery %d item %d: invalid opening comment reference", i, j)
			}
			if item.AnswerDigest != "" {
				if !questions.observe(f, &f.Threads[pos-1], d, j) {
					return fmt.Errorf("delivery %d item %d: invalid submitted answer", i, j)
				}
				answers--
			}
			delete(threads, item.ThreadID)
			s.lastThread = pos
		}
		s.cursor, s.finished = d.Cursor, d.Finish
		streams[d.ReviewID] = s
	}
	if answers != 0 {
		return fmt.Errorf("missing answer delivery evidence")
	}
	return nil
}

// Validation may inspect private evidence. Projection must instead use only
// visible threads and non-withdrawn messages, never Saved or Retired.
func (f *File) matchesReply(e replyEvidence, d *Delivery, reply DeliveryReply) bool {
	var created time.Time
	if m := e.message; m != nil {
		if m.Author != d.Author || m.typed() || m.Answer != nil || m.Agent || f.history(m.ID).Owner != "" {
			return false
		}
		created = m.CreatedAt
	} else {
		r := e.retired
		if r == nil || r.Origin == r.Current || r.Origin != msgDigest(Message{ID: r.ID, Author: d.Author, CreatedAt: r.CreatedAt}) {
			return false
		}
		for _, step := range f.history(r.ID).Steps {
			if step.Own {
				return false
			}
		}
		created = r.CreatedAt
	}
	return reply.MessageID == d.replyID(reply.Index, reply.ThreadID, e.mark, created)
}

func (f *File) matchesOriginalReplies(d *Delivery, replies []DraftReply) bool {
	if len(d.Replies) != len(replies) {
		return false
	}
	if len(replies) == 0 {
		return true
	}
	index := f.replyIndex([]Delivery{*d})
	for i, reply := range replies {
		ref := d.Replies[i]
		e := index[ref.MessageID]
		if ref.Index != reply.Index || ref.ThreadID != reply.ThreadID || e.threadID != ref.ThreadID ||
			!f.matchesReply(e, d, ref) || !f.matchesOriginalBody(e.message, e.retired, d.Author, reply.Body, nil) {
			return false
		}
	}
	return true
}

// For an opener or reply, compare the retry with the original submission,
// never a correction. Only the fingerprint survives withdrawal and purge.
func (f *File) matchesOriginalBody(m *Message, r *retired, author, body string, answer *question.Answer) bool {
	var original string
	probe := Message{Author: author, Body: body, Answer: answer}
	if r != nil {
		probe.ID, probe.CreatedAt, original = r.ID, r.CreatedAt, r.Current
	} else {
		probe.ID, probe.CreatedAt = m.ID, m.CreatedAt
	}
	if steps := f.history(probe.ID).Steps; len(steps) > 0 {
		original = steps[0].Before
	}
	if original == "" {
		if m.Answer == nil && answer == nil {
			return m.Body == body
		}
		original = msgDigest(*m)
	}
	return original == msgDigest(probe)
}

func (f *File) matchesOpener(t *Thread, d *Delivery, item DeliveryItem) bool {
	if item.TargetDigest != "" && (f.Version < 5 || !validDigest(item.TargetDigest)) {
		return false
	}
	if t.Hidden() {
		h := f.history(t.ID)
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
	if f.Reattached(t.ID) {
		return t.Target.IsZero()
	}
	return t.Anchor.Revision == d.Revision && t.Anchor.Start == item.Start && t.Anchor.Quote == t.OriginalQuote
}
