package review

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
)

var (
	ErrStale        = errors.New("discussion changed or action no longer available; inspect again")
	ErrDenied       = errors.New("not authorized to manage this discussion")
	ErrHTMLArtifact = errors.New("HTML artifact discussion requires an HTML artifact-aware client")
)

// Access comes from the trusted caller, never from an action or sidecar.
// The zero value denotes direct file access. Open loopback cannot purge
// or write source. An agent's grant is bound to an initialized review.
type Access struct {
	Role        string      `json:"-"`
	Name        string      `json:"-"`
	Agent       bool        `json:"-"`
	DocumentID  string      `json:"-"`
	SourceWrite bool        `json:"-"`
	Key         []byte      `json:"-"`
	Active      func() bool `json:"-"`
	// Observe reports the actual review binding to the listener, even
	// when the caller's grant or a write precondition rejects it.
	Observe func(time.Time, string, error) `json:"-"`
	// The listener sets this for snapshot and immediate action clients
	// that haven't opted into HTML artifact evidence.
	RequireHTMLArtifactFree bool `json:"-"`
}

// CheckTargetCompatibility is separate from permission checks. Writers
// check the actual target from the locked review before changing it.
func (a Access) CheckTargetCompatibility(target artifact.Target) error {
	if a.RequireHTMLArtifactFree && artifact.IsHTML(target.Artifact.Kind) {
		return ErrHTMLArtifact
	}
	return nil
}

func (a Access) moderates() bool {
	return !a.Agent && (a.Role == "" || a.Role == "open" || a.Role == "editor")
}

func (a Access) editor() string {
	if a.Role == "" {
		return "local"
	}
	if a.Role == "open" {
		return "open"
	}
	return a.Name
}

// Projection shares the document digest across one read of a review. IDs
// are opaque and can be much larger than all the messages combined.
type Projection struct {
	file     *File
	document string
	access   Access
}

func (f *File) Project(a Access) Projection {
	return Projection{file: f, document: stateDigest(f.DocumentID), access: a}
}

// Bind child guards and proofs to both IDs, not to the mutable thread state.
func (p Projection) messageScope(t *Thread) string {
	if !t.Target.IsZero() {
		return stateDigest([3]string{p.document, t.ID, threadTargetDigest(t)})
	}
	return stateDigest([2]string{p.document, t.ID})
}

// Key is already scoped to the authenticated server authority and credential.
// Bind it to this particular account and immutable contribution, not the body.
func ownership(scope string, m *Message, a Access) string {
	if a.Agent || m.Agent || m.typed() || len(a.Key) == 0 || a.Role != "commenter" && a.Role != "editor" || a.Name != m.Author {
		return ""
	}
	mac := hmac.New(sha256.New, a.Key)
	_ = json.NewEncoder(mac).Encode([4]string{"doct-message-owner-v2", scope, m.ID, a.Name})
	return "sha256:" + hex.EncodeToString(mac.Sum(nil))
}

// Stamp is called only at creation of a comment or reply, under Update.
func (f *File) Stamp(t *Thread, a Access) {
	if len(t.Messages) == 0 {
		return
	}
	m := &t.Messages[len(t.Messages)-1]
	if m.typed() {
		return
	}
	if a.Agent {
		m.Agent = true
		f.Version = max(f.Version, 3)
		return
	}
	if len(a.Key) == 0 {
		return
	}
	if proof := ownership(f.Project(a).messageScope(t), m, a); proof != "" {
		f.ensureHistory(m.ID).Owner = proof
	}
}

func owns(scope string, m *Message, h history, a Access) bool {
	return h.Owner != "" && hmac.Equal([]byte(h.Owner), []byte(ownership(scope, m, a)))
}

// Control describes a projected target, not a transferable permission.
type Control struct {
	ID     string `json:"id"`
	Guard  string `json:"guard"`
	Undo   string `json:"undo,omitempty"`
	Manage bool   `json:"manage,omitempty"`
	Purge  bool   `json:"purge,omitempty"`
}

// ThreadGuard covers the full inspected discussion, including its proposals.
func (p Projection) ThreadGuard(t *Thread) string {
	return p.threadGuard(t, p.file.history(t.ID))
}

func (p Projection) threadGuard(t *Thread, h history) string {
	// The thread action ID commits to the saved discussion while hidden.
	// Include child heads even if an intervening undo restored identical text.
	sum := sha256.New()
	enc := json.NewEncoder(sum)
	_ = enc.Encode([2]string{p.document, h.last().ID})
	_ = enc.Encode(t)
	if h.Saved != nil {
		t = h.Saved
	}
	for _, m := range t.Messages {
		child := p.file.history(m.ID)
		_ = enc.Encode([2]string{child.last().ID, child.Owner})
	}
	return "sha256:" + hex.EncodeToString(sum.Sum(nil))
}

func messageGuard(scope, threadHead string, m *Message, h history) string {
	return stateDigest([5]string{scope, threadHead, msgDigest(*m), h.last().ID, h.Owner})
}

// Controls projects a single thread. For multiple threads share a Projection.
func (f *File) Controls(t *Thread, a Access) []Control {
	return f.Project(a).Controls(t)
}

// Controls returns thread first, then each message in discussion order.
func (p Projection) Controls(t *Thread) []Control {
	if t.Hidden() || p.access.CheckTargetCompatibility(t.Target) != nil {
		return nil
	}
	a := p.access
	h := p.file.history(t.ID)
	last := h.last()
	out := make([]Control, len(t.Messages)+1)
	out[0] = Control{ID: t.ID, Guard: p.threadGuard(t, h), Manage: a.moderates()}
	if a.moderates() && last.Op == "unhighlight" {
		out[0].Undo = last.ID
	}
	if len(t.Messages) == 0 {
		return out
	}
	scope := p.messageScope(t)
	for i := range t.Messages {
		m := &t.Messages[i]
		h := p.file.history(m.ID)
		allowed := !m.typed() && (a.moderates() || owns(scope, m, h, a))
		c := Control{ID: m.ID, Guard: messageGuard(scope, last.ID, m, h), Manage: allowed && !m.Deleted, Purge: allowed && a.Role == "" && h.hasPrior()}
		if s := h.last(); s.Prior != nil && allowed && (a.moderates() || s.Own) {
			c.Undo = s.ID
		}
		out[i+1] = c
	}
	return out
}

// Trash lists only recoverable threads, never their quotes or children.
func (f *File) Trash(a Access) []Control {
	return f.Project(a).Trash()
}

func (p Projection) Trash() []Control {
	f, a := p.file, p.access
	out := []Control{}
	if !a.moderates() {
		return out
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		if !t.Hidden() {
			continue
		}
		h := f.history(t.ID)
		if h.Saved != nil && a.CheckTargetCompatibility(h.Saved.Target) == nil {
			out = append(out, Control{ID: t.ID, Guard: p.threadGuard(t, h), Undo: h.last().ID, Purge: a.Role == ""})
		}
	}
	return out
}

// Reattached reports whether a discussion has ever been explicitly moved,
// including a return to its original selection.
func (f *File) Reattached(threadID string) bool {
	for _, step := range f.history(threadID).Steps {
		if step.Op == "reattach" {
			return true
		}
	}
	return false
}

// Reattach supersedes intentional mark removal. Record every selection,
// including a return to the original anchor, to invalidate stale confirmations.
func (f *File) Reattach(t *Thread, a anchor.Anchor) error {
	if t.Hidden() {
		return errors.New("cannot reattach a deleted thread")
	}
	if !t.Target.IsZero() {
		return errors.New("cannot reattach an artifact discussion to text")
	}
	if err := validateAnchor(a); err != nil {
		return err
	}
	h := f.ensureHistory(t.ID)
	before := h.last().After
	if h.Origin == "" {
		h.Origin = threadOrigin(*t)
		before = markDigest(*t)
	}
	t.Anchor, t.Unhighlighted = a, false
	f.record(h, step{Op: "reattach", Before: before, After: markDigest(*t)})
	return nil
}

// Manage applies one guarded transition on the latest review under Update.
// A hidden result never returns the private saved thread to its caller.
func (f *File) Manage(op, id, guard, undo, body string, a Access) (*Thread, error) {
	if a.Agent || !a.moderates() && a.Role != "commenter" || op == "purge" && a.Role != "" {
		return nil, ErrDenied
	}
	if !validText(id) || guard == "" || (op == "undo") != (undo != "") || op != "edit" && body != "" {
		return nil, errors.New("expected a target, guard and applicable discussion action fields")
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		if t.ID == id {
			if !a.moderates() {
				return nil, ErrDenied
			}
			h := f.history(t.ID)
			if guard != f.Project(a).threadGuard(t, h) {
				return nil, ErrStale
			}
			target := t.Target
			if h.Saved != nil {
				target = h.Saved.Target
			}
			if err := a.CheckTargetCompatibility(target); err != nil {
				return nil, err
			}
			if err := f.manageThread(t, op, undo); err != nil {
				return nil, err
			}
			if t.Hidden() {
				return nil, nil
			}
			return t, nil
		}
		for j := range t.Messages {
			m := &t.Messages[j]
			if m.ID != id {
				continue
			}
			if m.typed() {
				return nil, ErrDenied
			}
			h := f.history(id)
			scope := f.Project(a).messageScope(t)
			own := owns(scope, m, h, a)
			if !a.moderates() && (!own || op == "undo" && h.last().Prior != nil && !h.last().Own) {
				return nil, ErrDenied
			}
			if guard != messageGuard(scope, f.history(t.ID).last().ID, m, h) {
				return nil, ErrStale
			}
			if err := a.CheckTargetCompatibility(t.Target); err != nil {
				return nil, err
			}
			if err := f.manageMessage(m, op, undo, body, a, own); err != nil {
				return nil, err
			}
			return t, nil
		}
	}
	return nil, ErrStale
}

// Keep only the slot and attribution. In particular an answer belongs in
// the undo payload, never alongside the withdrawn message's empty body.
func (m Message) withdrawn() Message {
	return Message{ID: m.ID, Author: m.Author, CreatedAt: m.CreatedAt, Deleted: true, Agent: m.Agent}
}

func (f *File) manageMessage(m *Message, op, undo, body string, a Access, own bool) error {
	previous := *m
	s := step{Op: op}
	switch op {
	case "edit", "delete":
		if m.Deleted {
			return errors.New("message has been withdrawn")
		}
		s.Own, s.Prior = own, &previous
		if op == "edit" {
			if !validText(body) {
				return errors.New("expected a nonblank UTF-8 body")
			}
			now := time.Now().UTC()
			m.Body, m.EditedAt, m.EditedBy = body, &now, a.editor()
		} else {
			*m = previous.withdrawn()
		}
	case "undo":
		last := f.history(m.ID).last()
		if last.ID != undo || last.Prior == nil {
			return ErrStale
		}
		*m = *last.Prior
	case "purge":
		if !f.history(m.ID).hasPrior() {
			return ErrStale
		}
		f.redact(f.ensureHistory(m.ID), op)
		return nil
	default:
		return errors.New("not a message action")
	}
	s.Before, s.After = msgDigest(previous), msgDigest(*m)
	f.record(f.ensureHistory(m.ID), s)
	return nil
}

func (f *File) manageThread(t *Thread, op, undo string) error {
	prior := f.history(t.ID)
	if t.Hidden() && (prior.Saved == nil || op != "undo" && op != "purge") {
		return ErrStale
	}
	switch op {
	case "delete-thread":
		for _, s := range t.Suggestions {
			if s.Status == "pending" {
				return errors.New("accept or reject pending suggestions before deleting the thread")
			}
		}
	case "unhighlight":
		if t.Unhighlighted {
			return errors.New("highlight already removed")
		}
	case "undo":
		last := prior.last()
		if last.ID != undo || last.Op != "delete-thread" && last.Op != "unhighlight" {
			return ErrStale
		}
	case "purge":
		if !t.Hidden() {
			return errors.New("only a deleted thread may be purged")
		}
		f.redact(f.ensureHistory(t.ID), op)
		f.dropEmptyHistory()
		return nil
	default:
		return errors.New("not a thread action")
	}
	h := f.ensureHistory(t.ID)
	if h.Origin == "" {
		h.Origin = threadOrigin(*t)
	}
	mark := prior.last().After
	if mark == "" {
		mark = markDigest(*t)
	}
	s := step{Op: op, Before: mark, After: mark}
	switch op {
	case "unhighlight":
		t.Unhighlighted = true
	case "delete-thread":
		saved := *t
		h.Saved = &saved
		s.Snapshot = stateDigest(saved)
		*t = Thread{ID: saved.ID, CreatedAt: saved.CreatedAt, Deleted: true}
	case "undo":
		if h.Saved != nil {
			*t = *h.Saved
			h.Saved = nil
		} else {
			t.Unhighlighted = false
		}
	}
	f.record(h, s)
	return nil
}
