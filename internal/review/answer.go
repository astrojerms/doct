package review

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/question"
)

var ErrAnswerThread = errors.New("answer discussion requires an answer-aware client")

// IsAnswerThread uses the permanent delivery binding even when the opener
// is withdrawn or the whole thread is in the trash. No recovery data is read.
func (f *File) IsAnswerThread(id string) bool {
	if f.Version < 8 || id == "" {
		return false
	}
	for i := range f.Deliveries {
		for _, item := range f.Deliveries[i].Items {
			if item.ThreadID == id {
				return item.AnswerDigest != ""
			}
		}
	}
	return false
}

// AnswerSlot is the immutable occurrence, not the current discussion anchor.
// Its quote lives only on the original thread.
type AnswerSlot struct {
	Revision string
	Start    int
}

func (s AnswerSlot) Valid(quote string) bool {
	return validDigest(s.Revision) && s.Start >= 0 && quote != "" && s.Start <= MaxSharedBytes-len(quote)
}

// AnswerSlots indexes the deliveries of a validated review by thread ID. It
// never looks at recovery data. Only project a slot alongside a visible answer.
func (f *File) AnswerSlots() map[string]AnswerSlot {
	if f.Version < 8 {
		return nil
	}
	var slots map[string]AnswerSlot
	for i := range f.Deliveries {
		d := &f.Deliveries[i]
		for _, item := range d.Items {
			if item.AnswerDigest != "" {
				if slots == nil {
					slots = make(map[string]AnswerSlot)
				}
				slots[item.ThreadID] = AnswerSlot{Revision: d.Revision, Start: item.Start}
			}
		}
	}
	return slots
}

// ValidateAnswer checks a visible projection without requiring delivery or
// undo data. The caller separately verifies the reviewed revision and range.
func (t *Thread) ValidateAnswer() error {
	for i := range t.Messages {
		m := &t.Messages[i]
		submitted := isAnswerID(t.ID, m.ID)
		if !submitted && m.Answer == nil {
			continue
		}
		if !submitted || i != 0 || t.Hidden() || !t.Target.IsZero() || m.typed() || m.Agent ||
			m.Author != t.Author || !validTime(t.CreatedAt) || !validTime(m.CreatedAt) || !m.CreatedAt.Equal(t.CreatedAt) ||
			validateAnchor(t.Anchor) != nil || !m.validState(m.Deleted, m.EditedAt != nil) ||
			(m.Answer == nil) != m.Deleted || m.Answer != nil && question.ValidateOriginal(t.OriginalQuote, m.Answer) != nil {
			return errors.New("invalid answer opener")
		}
	}
	return nil
}

// A withdrawal clears the live annotation, but every recoverable version of
// the explanation must carry the same decision. This includes priors of a
// withdrawn opener inside a saved thread, and excludes unrelated histories.
func (h history) validateAnswer(m *Message, submitted bool) error {
	if (m.Answer != nil) != (submitted && !m.Deleted) {
		return errors.New("unexpected or missing answer")
	}
	original := m.Answer
	for i := range h.Steps {
		p := h.Steps[i].Prior
		if p == nil {
			continue
		}
		if (p.Answer != nil) != submitted || original != nil && !reflect.DeepEqual(original, p.Answer) {
			return errors.New("inconsistent answer recovery data")
		}
		original = p.Answer
	}
	return nil
}

// Commit to the literal selection, not mutable anchor context or explanation.
// The message ID below completes the binding to a particular submitted slot.
func answerDigest(threadID string, a anchor.Anchor, answer *question.Answer) string {
	if answer == nil {
		return ""
	}
	return stateDigest(struct {
		Domain, ThreadID, Revision string
		Start                      int
		Quote                      string
		Answer                     *question.Answer
	}{"doct-answer-v1", threadID, a.Revision, a.Start, a.Quote, answer})
}

// One half of this opaque ID identifies an answer opener even if the last
// payload was purged and someone drops its entire delivery. It depends on the
// specific parent, not a reserved prefix on arbitrary legacy message IDs.
func answerParent(threadID, slot string) string {
	sum := sha256.Sum256([]byte("doct-answer-parent-v1\x00" + threadID + "\x00" + slot))
	return replyEncoding.EncodeToString(sum[:16])
}

func isAnswerID(threadID, messageID string) bool {
	const size = 26 // base32 of 16 bytes without padding
	return len(messageID) == 2*size && len(threadID) == size && messageID[:size] == answerParent(threadID, messageID[size:])
}

// The other half binds the slot to the original thread and mark. Both
// fingerprints survive a reattachment and retirement. As with replyID, this
// is consistency evidence, not authentication.
func (d *Delivery) answerID(i int, created time.Time, origin, mark string) string {
	item := &d.Items[i]
	data, _ := json.Marshal([...]string{
		"doct-answer-opener-v1", d.ReviewID, d.SubmissionID, d.Digest, d.Revision, d.Author,
		strconv.Itoa(d.Cursor), strconv.Itoa(i), item.ThreadID, strconv.Itoa(item.Start),
		item.SectionID, strconv.Itoa(item.SectionStart), item.AnswerDigest, origin, mark,
		created.UTC().Format(time.RFC3339Nano),
	})
	sum := sha256.Sum256(data)
	slot := replyEncoding.EncodeToString(sum[:16])
	return answerParent(item.ThreadID, slot) + slot
}

func (d *Delivery) bindAnswer(i int, t *Thread, answer *question.Answer) {
	item := &d.Items[i]
	item.AnswerDigest = answerDigest(t.ID, t.Anchor, answer)
	item.MessageID = d.answerID(i, t.CreatedAt, threadOrigin(*t), markDigest(*t))
	t.Messages[0].ID, t.Messages[0].Answer = item.MessageID, answer
}

// A purged thread has no definition, but even then its original byte start
// cannot have been used by a second answer in this submission.
type submittedQuestions struct {
	starts map[int]bool
	ids    map[string]bool
}

// Called after checking the ordinary opener identity and message history.
func (q *submittedQuestions) observe(f *File, t *Thread, d *Delivery, i int) bool {
	item := &d.Items[i]
	if f.Version != 8 || item.TargetDigest != "" || !validDigest(item.AnswerDigest) ||
		!isAnswerID(item.ThreadID, item.MessageID) || q.starts[item.Start] {
		return false
	}
	if q.starts == nil {
		q.starts = make(map[int]bool)
	}
	q.starts[item.Start] = true
	if t.Hidden() {
		parent := f.history(t.ID)
		if parent.Saved == nil {
			for _, step := range f.history(item.MessageID).Steps {
				if step.Own {
					return false
				}
			}
			return item.MessageID == d.answerID(i, t.CreatedAt, parent.Origin, parent.Steps[0].Before)
		}
		t = parent.Saved
	}
	if item.MessageID != d.answerID(i, t.CreatedAt, threadOrigin(*t), f.initialMark(t)) {
		return false
	}
	definition, err := question.Parse(t.OriginalQuote)
	if err != nil || q.ids[definition.ID] {
		return false
	}
	if q.ids == nil {
		q.ids = make(map[string]bool)
	}
	q.ids[definition.ID] = true
	answer := t.Messages[0].Answer
	if answer == nil {
		if prior := f.history(item.MessageID).last().Prior; prior != nil {
			answer = prior.Answer
		}
	}
	if answer == nil {
		return true // withdrawn and purged; the message ID still binds the digest
	}
	a := anchor.Anchor{Revision: d.Revision, Start: item.Start, Quote: t.OriginalQuote}
	return definition.ValidateAnswer(answer) == nil && item.AnswerDigest == answerDigest(t.ID, a, answer)
}

// ValidateAnswers checks reviewed occurrences against the complete source
// inventory. A later revision or unsupported source cannot contradict them.
// Compare retired threads by origin without restoring any content.
func (s *Source) ValidateAnswers(f *File) error {
	if f.Version < 8 {
		return nil
	}
	type occurrence struct{ author, quote string }
	var expected map[string]occurrence
	var questions map[int]string
	for i := range f.Deliveries {
		d := &f.Deliveries[i]
		if d.Revision != s.Revision() {
			continue
		}
		for _, item := range d.Items {
			if item.AnswerDigest == "" {
				continue
			}
			if expected == nil {
				inventory := s.Questions()
				if inventory.QuestionScan != question.Complete {
					return nil
				}
				questions = make(map[int]string, len(inventory.Questions))
				for _, q := range inventory.Questions {
					questions[q.Start] = q.Quote
				}
				expected = make(map[string]occurrence)
			}
			expected[item.ThreadID] = occurrence{d.Author, questions[item.Start]}
		}
	}
	if expected == nil {
		return nil
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		q, ok := expected[t.ID]
		if !ok {
			continue
		}
		matches := t.OriginalQuote == q.quote
		if t.Hidden() {
			origin := Thread{ID: t.ID, Author: q.author, CreatedAt: t.CreatedAt, OriginalQuote: q.quote}
			matches = f.history(t.ID).Origin == threadOrigin(origin)
		}
		if q.quote == "" || !matches {
			return errors.New("invalid review: answer does not match original source")
		}
	}
	return nil
}
