package review

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// History belongs only to the stored File, never a projected Thread or Message.
// Each target has one ordered chain. Redaction strips recovery, not ancestry.
type history struct {
	Target  string    `json:"target"`
	Owner   string    `json:"owner,omitempty"`
	Origin  string    `json:"origin,omitempty"`
	Steps   []step    `json:"steps,omitempty"`
	Saved   *Thread   `json:"saved,omitempty"`
	Retired []retired `json:"retired,omitempty"`
}

type step struct {
	ID       string   `json:"id"`
	Nonce    string   `json:"nonce,omitempty"`
	Op       string   `json:"op"`
	Before   string   `json:"before"`
	After    string   `json:"after"`
	Snapshot string   `json:"snapshot,omitempty"`
	Own      bool     `json:"own,omitempty"`
	Prior    *Message `json:"prior,omitempty"`
}

// Retired children reserve their original IDs and positions. A final proposal
// decision remains checkable without keeping the proposal text or selection.
type retired struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Origin    string    `json:"origin"`
	Current   string    `json:"current,omitempty"`
	Decision  string    `json:"decision,omitempty"`
}

func stateDigest(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		// An out-of-range timestamp cannot be encoded or validated.
		return ""
	}
	return digest(data)
}

func msgDigest(m Message) string { return stateDigest(m) }

func markDigest(t Thread) string {
	if !t.Target.IsZero() {
		return threadTargetDigest(&t)
	}
	return stateDigest(t.Anchor)
}

func threadOrigin(t Thread) string {
	origin := Thread{ID: t.ID, Author: t.Author, CreatedAt: t.CreatedAt, OriginalQuote: t.OriginalQuote}
	// Only text anchors may change. Preserve their existing history hashes.
	if !t.Target.IsZero() {
		origin.Anchor, origin.Target = t.Anchor, t.Target
	}
	return stateDigest(origin)
}

func retiredMessage(m Message) retired {
	r := retired{ID: m.ID, CreatedAt: m.CreatedAt, Current: msgDigest(m)}
	if m.typed() {
		// The entire question or answer is immutable. Commit to it without
		// retaining the recipient, selection, outcome or message body.
		r.Origin = r.Current
	} else {
		r.Origin = msgDigest(Message{ID: m.ID, Author: m.Author, CreatedAt: m.CreatedAt, Agent: m.Agent})
	}
	return r
}

func retiredSuggestion(s Suggestion) retired {
	r := retired{ID: s.ID, CreatedAt: s.CreatedAt, Decision: s.Status}
	s.Status = ""
	r.Origin = stateDigest(s)
	return r
}

// Bind a retired opener to its immutable artifact evidence so a delivery
// can still be checked after the original selection has been erased.
func retiredOpenerOrigin(origin, targetDigest string) string {
	if targetDigest == "" {
		return origin
	}
	return stateDigest([2]string{origin, targetDigest})
}

// A projection or merge may retire (or compare) many discussions. Index
// submitted replies once per input, only when child evidence is needed.
type discussionSource struct {
	*File
	replies map[string]replySlot
}

type replySlot struct {
	delivery *Delivery
	reply    *DeliveryReply
}

func (f *File) discussions() *discussionSource {
	return &discussionSource{File: f}
}

func (s *discussionSource) retiredRecords(t Thread) []retired {
	if s.Version == 6 && s.replies == nil && len(t.Messages) != 0 {
		s.replies = make(map[string]replySlot)
		for i := range s.Deliveries {
			d := &s.Deliveries[i]
			for j := range d.Replies {
				ref := &d.Replies[j]
				s.replies[ref.MessageID] = replySlot{d, ref}
			}
		}
	}
	var records []retired
	for i, m := range t.Messages {
		r := retiredMessage(m)
		if i == 0 && !t.Target.IsZero() {
			r.Origin = retiredOpenerOrigin(r.Origin, threadTargetDigest(&t))
		} else if slot, ok := s.replies[m.ID]; ok && s.history(m.ID).Owner == "" {
			r.Origin = retiredReplyOrigin(r.Origin, slot.delivery, *slot.reply)
		}
		records = append(records, r)
	}
	for _, s := range t.Suggestions {
		records = append(records, retiredSuggestion(s))
	}
	return records
}

func (f *File) historyIndex(id string) (int, bool) {
	return slices.BinarySearchFunc(f.History, id, func(h history, target string) int {
		return strings.Compare(h.Target, target)
	})
}

func (f *File) history(id string) history {
	if i, ok := f.historyIndex(id); ok {
		return f.History[i]
	}
	return history{}
}

func (f *File) ensureHistory(id string) *history {
	i, ok := f.historyIndex(id)
	if !ok {
		f.Version = max(f.Version, 2)
		f.History = slices.Insert(f.History, i, history{Target: id})
	}
	return &f.History[i]
}

func (h history) last() step {
	if len(h.Steps) == 0 {
		return step{}
	}
	return h.Steps[len(h.Steps)-1]
}

// The chain commits to the target, predecessor and transition, excluding
// the separately validated recovery copy. It detects gaps, not authorship.
func (s step) actionID(root, previous string) string {
	s.ID, s.Prior = "", nil
	return stateDigest(struct {
		Root, Previous string
		Step           step
	}{root, previous, s})
}

func (f *File) record(h *history, s step) {
	h.record(stateDigest(f.DocumentID), s)
}

func (h *history) record(document string, s step) {
	if s.Op != "archive" {
		var nonce [16]byte
		rand.Read(nonce[:])
		s.Nonce = hex.EncodeToString(nonce[:])
	}
	root := stateDigest([2]string{document, h.Target})
	s.ID = s.actionID(root, h.last().ID)
	h.Steps = append(h.Steps, s)
}

func (h history) hasPrior() bool {
	// Only the most recent edit/delete can be followed by an undo, and
	// redaction clears every preceding prior together.
	switch h.last().Op {
	case "edit", "delete", "undo":
		return true
	}
	return false
}

func (h *history) stripPriors() {
	for i := range h.Steps {
		h.Steps[i].Prior = nil
	}
}

// redact acts on one message, a recoverable deleted thread, or an undoable
// mark in a sharing copy. It never stores a second copy of removed content.
func (f *File) redact(h *history, op string) {
	f.discussions().redactTarget(stateDigest(f.DocumentID), h, op)
}

func (f *discussionSource) redactTarget(document string, h *history, op string) {
	s := step{Op: op, Before: h.last().After, After: h.last().After}
	if t := h.Saved; t != nil {
		h.Retired = f.retiredRecords(*t)
		s.Snapshot = stateDigest(h.Retired)
		h.Saved = nil
		for _, m := range t.Messages {
			if i, ok := f.historyIndex(m.ID); ok {
				child := &f.History[i]
				child.Owner = ""
				child.stripPriors()
			}
		}
	} else {
		h.stripPriors()
	}
	h.record(document, s)
}

func (f *File) dropEmptyHistory() {
	// An ownership-only entry has no evidence left once its parent retires.
	f.History = slices.DeleteFunc(f.History, func(h history) bool { return h.Owner == "" && len(h.Steps) == 0 })
}

// SharingCopy returns an editable archive projection without the sender's
// recovery capabilities. Repacking an already stripped review is idempotent.
func (f *File) SharingCopy() File {
	out := *f
	// Submitted references and notes are permanent. Share the immutable
	// prefix, but never let an append in one copy overwrite the other's.
	out.Deliveries = slices.Clip(f.Deliveries)
	out.Threads = slices.Clone(f.Threads)
	for i, t := range out.Threads {
		out.Threads[i].Messages = slices.Clone(t.Messages)
		out.Threads[i].Suggestions = slices.Clone(t.Suggestions)
	}
	if len(f.History) == 0 {
		return out
	}
	document := stateDigest(f.DocumentID)
	out.History = slices.Clone(f.History)
	for i := range out.History {
		h := &out.History[i]
		h.Steps = slices.Clone(h.Steps)
	}
	discussions := out.discussions()
	for _, t := range out.Threads {
		if i, ok := out.historyIndex(t.ID); ok {
			h := &out.History[i]
			if h.Saved != nil || h.last().Op == "unhighlight" {
				discussions.redactTarget(document, h, "archive")
			}
		}
		for _, m := range t.Messages {
			if i, ok := out.historyIndex(m.ID); ok && out.History[i].hasPrior() {
				discussions.redactTarget(document, &out.History[i], "archive")
			}
		}
	}
	out.dropEmptyHistory()
	return out
}
