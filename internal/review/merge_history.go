package review

import (
	"errors"
	"slices"
	"strings"
)

// Decode has checked each action and its recovery payload in isolation. Compare
// the immutable chain here, not the payload: purge and archive must erase Prior.
func extends(root, tip history) bool {
	return len(root.Steps) <= len(tip.Steps) && slices.EqualFunc(root.Steps, tip.Steps[:len(root.Steps)], func(a, b step) bool {
		a.Prior, b.Prior = nil, nil
		return a == b
	})
}

func sameEvidence(a, b history) bool {
	return a.Owner == b.Owner && a.Origin == b.Origin && len(a.Steps) == len(b.Steps) && extends(a, b)
}

func compatibleActions(a, b history) bool {
	if len(a.Steps) > len(b.Steps) {
		return extends(b, a)
	}
	return extends(a, b)
}

// Existing steps already bind each successor to its predecessor. For a
// thread's first action the common base supplies that missing anchor digest.
func extendsMark(root, tip history, base *Thread) bool {
	return extends(root, tip) && (len(root.Steps) != 0 || len(tip.Steps) == 0 || tip.Steps[0].Before == markDigest(*base))
}

func (m mergeInputs) mergeMark(base, ours, theirs *Thread) error {
	root, a, b := m.base.history(base.ID), m.ours.history(base.ID), m.theirs.history(base.ID)
	if !extendsMark(root, a, base) || !extendsMark(root, b, base) || !compatibleActions(a, b) {
		return errors.New("incompatible highlight history")
	}
	// Older clients could change a v1 anchor without recording an action.
	// Do not combine such a change with a competing managed selection.
	// Validation of the merged reply IDs also requires that this choice
	// preserve the initial mark of every submitted reply.
	if m.base.Version == 1 && len(a.Steps) == 0 && len(b.Steps) == 0 {
		return mergeField("anchor", base.Anchor, &ours.Anchor, theirs.Anchor)
	}
	if len(a.Steps) == 0 && ours.Anchor != base.Anchor || len(b.Steps) == 0 && theirs.Anchor != base.Anchor {
		return errors.New("competing anchor and highlight changes")
	}
	if len(b.Steps) > len(a.Steps) {
		ours.Anchor, ours.Unhighlighted = theirs.Anchor, theirs.Unhighlighted
	}
	return nil
}

// A shared target's chains have already been proved comparable. Keep one
// complete record, never a union that might restore an older recovery payload.
func (m mergeInputs) latest(id string) (*File, history) {
	a, b := m.ours.history(id), m.theirs.history(id)
	if a.Target == "" || len(b.Steps) > len(a.Steps) {
		return m.theirs, b
	}
	return m.ours, a
}

func (m mergeInputs) histories(threads []Thread) []history {
	if len(m.ours.History) == 0 {
		return m.theirs.History
	}
	if len(m.theirs.History) == 0 {
		return m.ours.History
	}
	out := make([]history, 0, max(len(m.ours.History), len(m.theirs.History)))
	keep := func(h history) {
		if h.Target != "" {
			out = append(out, h)
		}
	}
	for i := range threads {
		t := &threads[i]
		from, h := m.latest(t.ID)
		keep(h)
		if t.Hidden() {
			// A retired child loses its Prior and Owner without gaining an
			// action of its own. Only the winning parent can supply its record.
			if h.Saved != nil {
				for _, msg := range h.Saved.Messages {
					keep(from.history(msg.ID))
				}
			} else {
				for _, child := range h.Retired {
					if child.Decision == "" {
						keep(from.history(child.ID))
					}
				}
			}
			continue
		}
		for _, msg := range t.Messages {
			_, child := m.latest(msg.ID)
			keep(child)
		}
	}
	slices.SortFunc(out, func(a, b history) int { return strings.Compare(a.Target, b.Target) })
	return out
}

// Compare a whole discussion only for colliding additions or a thread-wide
// deletion. The same non-content record format works before and after purge.
type discussion struct {
	file    *File
	thread  *Thread
	content *Thread // active or saved; nil once retired
	h       history
	origin  string
	records []retired
}

func (f *File) discussionAt(t *Thread) discussion {
	h := f.history(t.ID)
	d := discussion{file: f, thread: t, content: t, h: h, origin: h.Origin}
	if t.Hidden() {
		d.content = h.Saved
	} else if d.origin == "" {
		d.origin = threadOrigin(*t)
	}
	if d.content == nil {
		d.records = h.Retired
	} else {
		d.records = retiredRecords(d.content)
	}
	return d
}

func (d discussion) same(other discussion) bool {
	if d.origin != other.origin || !d.thread.CreatedAt.Equal(other.thread.CreatedAt) ||
		d.thread.Hidden() != other.thread.Hidden() || !sameEvidence(d.h, other.h) ||
		(d.content == nil) != (other.content == nil) || len(d.records) != len(other.records) {
		return false
	}
	if a, b := d.content, other.content; a != nil && (a.Status != b.Status || a.Assignee != b.Assignee ||
		a.Target != b.Target || a.Anchor != b.Anchor || a.Unhighlighted != b.Unhighlighted) {
		return false
	}
	for i, a := range d.records {
		b := other.records[i]
		if a.ID != b.ID || !a.CreatedAt.Equal(b.CreatedAt) || a.Origin != b.Origin || a.Current != b.Current ||
			a.Decision != b.Decision || a.AppliedRevision != b.AppliedRevision ||
			a.Decision == "" && !sameEvidence(d.file.history(a.ID), other.file.history(a.ID)) {
			return false
		}
	}
	return true
}

// A deletion cannot conceal a prior rewrite, missing child or reversed final
// decision. A saved discussion stays frozen until an explicit undo; retirement
// may then discard only the payloads, not the evidence or the child order.
func (d discussion) checkFrom(base discussion) error {
	return d.checkAncestry(base, false)
}

// A checkout can have a retired projection of a still-recoverable discussion.
// Only sync can prove that exception and check the stripped ownership evidence.
func (d discussion) checkAncestry(base discussion, recoverable bool) error {
	if d.origin != base.origin || !d.thread.CreatedAt.Equal(base.thread.CreatedAt) || !extendsMark(base.h, d.h, base.thread) {
		return errors.New("rewritten thread origin or history")
	}
	if base.content == nil && !recoverable {
		if !d.same(base) {
			return errors.New("retired discussion changed")
		}
		return nil
	}
	added := d.h.Steps[len(base.h.Steps):]
	frozen := base.thread.Hidden() && (len(added) == 0 || added[0].Op != "undo")
	if frozen && len(d.records) != len(base.records) {
		return errors.New("deleted discussion gained or lost children")
	}
	remaining := base.records
	for _, next := range d.records {
		if len(remaining) == 0 || next.ID != remaining[0].ID {
			continue
		}
		prev := remaining[0]
		remaining = remaining[1:]
		if !next.CreatedAt.Equal(prev.CreatedAt) || next.Origin != prev.Origin || (next.Decision == "") != (prev.Decision == "") {
			return errors.New("rewritten child origin")
		}
		if prev.Decision != "" {
			if prev.Decision != "pending" && (next.Decision != prev.Decision || next.AppliedRevision != prev.AppliedRevision) {
				return errors.New("rewritten final suggestion decision")
			}
			continue
		}
		a, b := base.file.history(prev.ID), d.file.history(next.ID)
		if !extends(a, b) || d.content != nil && !recoverable && a.Owner != b.Owner {
			return errors.New("rewritten child history or ownership")
		}
		if len(a.Steps) == len(b.Steps) {
			if prev.Current != next.Current {
				return errors.New("rewritten child message")
			}
		} else if frozen || prev.Origin == prev.Current || b.Steps[len(a.Steps)].Before != prev.Current {
			return errors.New("invalid child message transition")
		}
	}
	if len(remaining) != 0 {
		return errors.New("message or suggestion deleted or reordered")
	}
	return nil
}

func (m mergeInputs) mergeDeletion(base, ours, theirs *Thread) error {
	root := m.base.discussionAt(base)
	a, b := m.ours.discussionAt(ours), m.theirs.discussionAt(theirs)
	switch {
	case a.same(b), root.same(b):
		return a.checkFrom(root)
	case root.same(a):
		if err := b.checkFrom(root); err != nil {
			return err
		}
		*ours = *theirs
		return nil
	case ours.Hidden() && theirs.Hidden() && (a.content == nil) != (b.content == nil):
		// Both branches have the same deletion, but only one has redacted it.
		if a.content == nil {
			a, b = b, a
		}
		if err := a.checkFrom(root); err != nil {
			return err
		}
		if err := b.checkFrom(a); err != nil {
			return err
		}
		*ours = *b.thread
		return nil
	default:
		return errors.New("thread deletion conflicts with other discussion changes")
	}
}
