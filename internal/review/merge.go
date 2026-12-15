package review

import (
	"errors"
	"fmt"
	"time"
)

// mergeReviews owns the three decoded snapshots. Reuse OURS for common
// records, then validate the whole result, including IDs across histories.
func mergeReviews(base, ours, theirs File) ([]byte, error) {
	if base.DocumentID != ours.DocumentID || base.DocumentID != theirs.DocumentID {
		return nil, errors.New("different document IDs")
	}
	if ours.Version < base.Version || theirs.Version < base.Version {
		return nil, errors.New("review version downgraded")
	}
	m := mergeInputs{&base, &ours, &theirs}
	threads, err := mergeHistory("thread", base.Threads, ours.Threads, theirs.Threads, threadKey, m.mergeThread)
	if err != nil {
		return nil, err
	}
	ours.Threads = threads
	ours.History = m.histories(threads)
	ours.Version = max(ours.Version, theirs.Version)
	return encodeReview(&ours)
}

type mergeInputs struct {
	base, ours, theirs *File
}

// Only independent, mutable fields get a three-way choice. In particular an
// anchor is a single selection: never combine coordinates from two revisions.
func mergeField[T comparable](field string, base T, ours *T, theirs T) error {
	if *ours == base {
		*ours = theirs
	} else if theirs != base && *ours != theirs {
		return fmt.Errorf("different changes to %s", field)
	}
	return nil
}

func sameOrigin(a, b *Thread) bool {
	return a.Author == b.Author && a.CreatedAt.Equal(b.CreatedAt) && a.OriginalQuote == b.OriginalQuote
}

func (m mergeInputs) mergeThread(base, ours, theirs *Thread) error {
	if base == nil {
		// No common state from which to infer a change to this ID.
		if !discussionAt(m.ours, ours).same(discussionAt(m.theirs, theirs)) {
			return errors.New("different additions with the same ID")
		}
		return nil
	}
	if ours.Hidden() || theirs.Hidden() {
		return m.mergeDeletion(base, ours, theirs)
	}
	if base.Hidden() {
		// Both branches must prove the same restoration in mergeMark. Use the
		// saved discussion as the common state for subsequent child changes.
		base = m.base.history(base.ID).Saved
		if base == nil {
			return errors.New("retired discussion restored")
		}
	}
	if !sameOrigin(ours, theirs) || !sameOrigin(ours, base) {
		return errors.New("different author, creation time or original quote")
	}
	if err := mergeField("status", base.Status, &ours.Status, theirs.Status); err != nil {
		return err
	}
	if err := mergeField("assignee", base.Assignee, &ours.Assignee, theirs.Assignee); err != nil {
		return err
	}
	if err := m.mergeMark(base, ours, theirs); err != nil {
		return err
	}
	messages, err := mergeHistory("message", base.Messages, ours.Messages, theirs.Messages, messageKey, m.mergeMessage)
	if err != nil {
		return err
	}
	ours.Messages = messages
	ours.Suggestions, err = mergeHistory("suggestion", base.Suggestions, ours.Suggestions, theirs.Suggestions, suggestionKey, mergeSuggestion)
	return err
}

func sameAnnotation[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func sameMessage(a, b Message) bool {
	return a.ID == b.ID && a.Author == b.Author && a.CreatedAt.Equal(b.CreatedAt) && a.Body == b.Body &&
		a.Agent == b.Agent && sameAnnotation(a.Request, b.Request) && sameAnnotation(a.Response, b.Response) &&
		a.Deleted == b.Deleted && a.EditedBy == b.EditedBy &&
		(a.EditedAt == b.EditedAt || a.EditedAt != nil && b.EditedAt != nil && a.EditedAt.Equal(*b.EditedAt))
}

func (m mergeInputs) mergeMessage(base, ours, theirs *Message) error {
	a, b := m.ours.history(ours.ID), m.theirs.history(theirs.ID)
	if base == nil {
		if !sameMessage(*ours, *theirs) || !sameEvidence(a, b) {
			return errors.New("different messages with the same ID")
		}
		return nil
	}
	root := m.base.history(base.ID)
	for _, tip := range []struct {
		msg *Message
		h   history
	}{{ours, a}, {theirs, b}} {
		if tip.msg.Author != base.Author || !tip.msg.CreatedAt.Equal(base.CreatedAt) || tip.msg.Agent != base.Agent ||
			tip.h.Owner != root.Owner || !extends(root, tip.h) {
			return errors.New("rewritten message origin or history")
		}
		if len(tip.h.Steps) == len(root.Steps) {
			if !sameMessage(*base, *tip.msg) {
				return errors.New("message rewritten without an action")
			}
		} else if base.typed() || tip.h.Steps[len(root.Steps)].Before != msgDigest(*base) {
			return errors.New("message action does not start at the base")
		}
	}
	if !compatibleActions(a, b) {
		return errors.New("competing message actions")
	}
	if len(b.Steps) > len(a.Steps) {
		*ours = *theirs
	}
	return nil
}

func sameProposal(a, b Suggestion) bool {
	return a.ID == b.ID && a.Author == b.Author && a.CreatedAt.Equal(b.CreatedAt) &&
		a.Agent == b.Agent && a.Anchor == b.Anchor && a.Replacement == b.Replacement
}

func mergeSuggestion(base, ours, theirs *Suggestion) error {
	if !sameProposal(*ours, *theirs) || base != nil && !sameProposal(*ours, *base) {
		return errors.New("different proposals with the same ID")
	}
	if base != nil && base.Status == "pending" {
		return mergeField("decision", base.Status, &ours.Status, theirs.Status)
	}
	if ours.Status != theirs.Status || base != nil && ours.Status != base.Status {
		return errors.New("incompatible suggestion decisions")
	}
	return nil
}

type historyKey struct {
	id      string
	created time.Time
}

func threadKey(t *Thread) historyKey         { return historyKey{t.ID, t.CreatedAt} }
func messageKey(m *Message) historyKey       { return historyKey{m.ID, m.CreatedAt} }
func suggestionKey(s *Suggestion) historyKey { return historyKey{s.ID, s.CreatedAt} }

func (k historyKey) before(other historyKey) bool {
	return k.created.Before(other.created) || k.created.Equal(other.created) && k.id < other.id
}

// mergeHistory preserves both input orders, including when a previous merge
// interleaved new records among those from BASE. Shared IDs must agree in
// order and include all of BASE. Only independent heads compete by time/ID.
func mergeHistory[T any](kind string, base, ours, theirs []T, key func(*T) historyKey, join func(base, ours, theirs *T) error) ([]T, error) {
	const (
		left  = 1
		right = 2
		both  = left | right
	)
	var sides map[string]uint8
	var merged []T
	i, j := 0, 0
	for i < len(ours) && j < len(theirs) {
		a, b := key(&ours[i]), key(&theirs[j])
		if a.id == b.id {
			var ancestor *T
			if len(base) > 0 && key(&base[0]).id == a.id {
				ancestor, base = &base[0], base[1:]
			}
			if err := join(ancestor, &ours[i], &theirs[j]); err != nil {
				return nil, fmt.Errorf("%s %q: %w", kind, a.id, err)
			}
			if sides != nil {
				merged = append(merged, ours[i])
			}
			i++
			j++
			continue
		}

		// A common prefix and a one-sided append need no index or copy.
		if sides == nil {
			sides = make(map[string]uint8, len(ours)-i)
			for n := i; n < len(ours); n++ {
				sides[key(&ours[n]).id] = left
			}
			for n := j; n < len(theirs); n++ {
				sides[key(&theirs[n]).id] |= right
			}
			merged = make([]T, i, i+len(sides))
			copy(merged, ours[:i])
		}
		switch {
		case sides[a.id] == both && sides[b.id] == both:
			return nil, fmt.Errorf("incompatible %s order at %q and %q", kind, a.id, b.id)
		case sides[b.id] == both || sides[a.id] != both && a.before(b):
			merged = append(merged, ours[i])
			i++
		default:
			merged = append(merged, theirs[j])
			j++
		}
	}
	if len(base) > 0 {
		return nil, fmt.Errorf("%s %q deleted or reordered", kind, key(&base[0]).id)
	}
	if sides == nil {
		if len(ours) == 0 && len(theirs) > 0 {
			return theirs, nil
		}
		return append(ours, theirs[j:]...), nil
	}
	merged = append(merged, ours[i:]...)
	return append(merged, theirs[j:]...), nil
}
