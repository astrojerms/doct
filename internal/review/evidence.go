package review

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

// Address is immutable typed evidence that its message's author reports an
// earlier message in the same discussion as addressed. It resolves nothing.
// FeedbackDigest commits to the target's exact state when it was addressed,
// so a later correction or withdrawal makes the evidence stale or unavailable
// instead of transferring it. Start and End are UTF-8 byte offsets on Revision.
type Address struct {
	MessageID      string `json:"message_id"`
	FeedbackDigest string `json:"feedback_digest"`
	Revision       string `json:"revision"`
	SuggestionID   string `json:"suggestion_id,omitempty"`
	Start          *int   `json:"start,omitempty"`
	End            *int   `json:"end,omitempty"`
}

// AddressLink names at most one piece of evidence: a proposal in the same
// discussion, or an exact range of the reviewed revision.
type AddressLink struct {
	SuggestionID string
	Start, End   *int
}

// Derived states of address evidence. Only the current visible review is
// consulted; nothing is inferred from text, proximity or decisions.
const (
	AddressCurrent     = "current"
	AddressStale       = "stale"
	AddressUnavailable = "unavailable"
)

func sameOffset(a, b *int) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func sameAddress(a, b *Address) bool {
	return a == b || a != nil && b != nil && a.MessageID == b.MessageID && a.FeedbackDigest == b.FeedbackDigest &&
		a.Revision == b.Revision && a.SuggestionID == b.SuggestionID && sameOffset(a.Start, b.Start) && sameOffset(a.End, b.End)
}

// feedback reports whether a message is eligible as an address target: a
// comment, an ordinary reply or a request question, never another report.
func (m *Message) feedback() bool {
	return m.Response == nil && m.Address == nil
}

// checkLink always checks shape. Only the exact reported revision can
// establish whether a range fits the source and falls on rune boundaries.
func (a *Address) checkLink(revision string, source []byte) error {
	if (a.Start == nil) != (a.End == nil) {
		return errors.New("an address range requires both start and end")
	}
	if a.Start != nil {
		if a.SuggestionID != "" {
			return errors.New("an address links either a suggestion or a range, not both")
		}
		start, end := *a.Start, *a.End
		if start < 0 || start > end {
			return errors.New("invalid address range")
		}
		if revision == a.Revision && (end > len(source) || !utf8.RuneStart(byteAt(source, start)) || !utf8.RuneStart(byteAt(source, end))) {
			return errors.New("address range must lie within the source on UTF-8 character boundaries")
		}
	}
	return nil
}

// ValidateAddresses checks the evidence in a projected discussion without
// requiring private management history. Pass an empty revision when no
// Markdown is available, as in a mutation response.
func (t *Thread) ValidateAddresses(revision string, source []byte) error {
	x := addressIndex{thread: t, revision: revision, source: source}
	for j := range t.Messages {
		if m := &t.Messages[j]; m.Address != nil && !m.validState(false, false) {
			return errors.New("invalid address message")
		}
		if err := x.observe(7, j); err != nil {
			return err
		}
	}
	return nil
}

// addressIndex validates the address evidence of one discussion in message
// order. Messages and proposals are indexed only when needed.
type addressIndex struct {
	thread      *Thread
	revision    string
	source      []byte
	feedback    map[string]bool // earlier message ID -> eligible target
	suggestions map[string]bool
}

func (x *addressIndex) observe(version int, j int) error {
	m := &x.thread.Messages[j]
	if x.feedback == nil {
		if m.Address == nil {
			return nil
		}
		x.feedback = make(map[string]bool, j+1)
		for i := range x.thread.Messages[:j] {
			earlier := &x.thread.Messages[i]
			x.feedback[earlier.ID] = earlier.feedback()
		}
	}
	defer func() { x.feedback[m.ID] = m.feedback() }()
	a := m.Address
	if a == nil {
		return nil
	}
	if version < 7 {
		return errors.New("address evidence requires version 7")
	}
	if m.Request != nil || m.Response != nil {
		return errors.New("address evidence cannot be a review request or response")
	}
	if !x.feedback[a.MessageID] {
		return errors.New("address must target an earlier comment, reply or request in its discussion")
	}
	if !validDigest(a.FeedbackDigest) || !validDigest(a.Revision) {
		return errors.New("invalid address digest or revision")
	}
	if err := a.checkLink(x.revision, x.source); err != nil {
		return err
	}
	if a.SuggestionID != "" {
		if x.suggestions == nil {
			x.suggestions = make(map[string]bool, len(x.thread.Suggestions))
			for i := range x.thread.Suggestions {
				x.suggestions[x.thread.Suggestions[i].ID] = true
			}
		}
		if !x.suggestions[a.SuggestionID] {
			return errors.New("address links a suggestion outside its discussion")
		}
	}
	return nil
}

// Address appends one evidence message for an earlier message on an open,
// visible discussion. The caller holds the write lock and has already checked
// the binding, whole-thread guard, role and that revision is the current
// source revision. Detached, ambiguous and artifact discussions are eligible.
// Agent attribution must come from the caller's access. Nothing changes on error.
func (f *File) Address(t *Thread, author string, agent bool, body, messageID, revision string, link AddressLink, source []byte) (*Message, error) {
	if t.Hidden() {
		return nil, fmt.Errorf("thread is deleted: %w", ErrStale)
	}
	if t.Status != "open" {
		return nil, errors.New("reopen the resolved thread before addressing feedback")
	}
	if !validText(author) || agent && !ValidHandle(author) {
		return nil, errors.New("expected a nonblank UTF-8 author or valid agent handle")
	}
	if !validText(body) {
		return nil, errors.New("expected nonblank UTF-8 evidence")
	}
	if !validDigest(revision) {
		return nil, errors.New("expected the reviewed SHA-256 revision")
	}
	var target *Message
	for i := range t.Messages {
		if t.Messages[i].ID == messageID {
			target = &t.Messages[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("message %q not found in this discussion", messageID)
	}
	if !target.feedback() {
		return nil, errors.New("only a comment, ordinary reply or request can be addressed")
	}
	if target.Deleted {
		return nil, fmt.Errorf("message has been withdrawn: %w", ErrStale)
	}
	a := Address{
		MessageID: messageID, FeedbackDigest: msgDigest(*target), Revision: revision,
		SuggestionID: link.SuggestionID, Start: link.Start, End: link.End,
	}
	if err := a.checkLink(revision, source); err != nil {
		return nil, err
	}
	if a.Start != nil {
		start, end := *a.Start, *a.End
		a.Start, a.End = &start, &end
	}
	if a.SuggestionID != "" {
		found := false
		for i := range t.Suggestions {
			if t.Suggestions[i].ID == a.SuggestionID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("suggestion %q not found in this discussion", a.SuggestionID)
		}
	}
	t.Messages = append(t.Messages, Message{ID: rand.Text(), Author: author, CreatedAt: time.Now().UTC(), Body: body, Address: &a, Agent: agent})
	f.Version = max(f.Version, 7)
	return &t.Messages[len(t.Messages)-1], nil
}

// byteAt returns a rune-starting byte at the end of the source.
func byteAt(source []byte, i int) byte {
	if i == len(source) {
		return 0
	}
	return source[i]
}

// AddressStates maps each report ID to its state in this visible discussion.
// Index only referenced feedback and hash it once, even if many reports name
// the same long message. Only earlier, visible feedback can establish a match.
func (t *Thread) AddressStates(currentRevision string) map[string]string {
	var targets map[string]string
	for i := range t.Messages {
		if a := t.Messages[i].Address; a != nil {
			if targets == nil {
				targets = make(map[string]string)
			}
			targets[a.MessageID] = ""
		}
	}
	if targets == nil {
		return nil
	}
	states := make(map[string]string, len(targets))
	for i := range t.Messages {
		m := &t.Messages[i]
		a := m.Address
		if a == nil {
			if _, needed := targets[m.ID]; needed && !m.Deleted && m.feedback() {
				targets[m.ID] = msgDigest(*m)
			}
			continue
		}
		switch digest := targets[a.MessageID]; {
		case digest == "":
			states[m.ID] = AddressUnavailable
		case digest != a.FeedbackDigest, a.Start != nil && a.Revision != currentRevision:
			states[m.ID] = AddressStale
		default:
			states[m.ID] = AddressCurrent
		}
	}
	return states
}

// AddressedBy maps each addressed message ID and each linked suggestion ID
// to the IDs of the address messages naming it, in discussion order.
func (t *Thread) AddressedBy() map[string][]string {
	var out map[string][]string
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.Address == nil {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		out[m.Address.MessageID] = append(out[m.Address.MessageID], m.ID)
		if id := m.Address.SuggestionID; id != "" {
			out[id] = append(out[id], m.ID)
		}
	}
	return out
}
