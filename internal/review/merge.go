package review

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// mergeReviews owns the three decoded snapshots. Reuse OURS for common
// records, then validate the whole result, including IDs across histories.
func mergeReviews(base, ours, theirs File) ([]byte, error) {
	if base.DocumentID != ours.DocumentID || base.DocumentID != theirs.DocumentID {
		return nil, errors.New("different document IDs")
	}
	threads, err := mergeHistory("thread", base.Threads, ours.Threads, theirs.Threads, threadKey, mergeThread)
	if err != nil {
		return nil, err
	}
	ours.Threads = threads
	return encodeReview(&ours)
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

func mergeThread(base, ours, theirs *Thread) error {
	if !sameOrigin(ours, theirs) || base != nil && !sameOrigin(ours, base) {
		return errors.New("different author, creation time or original quote")
	}
	if base == nil {
		// No common state from which to infer a change to this ID.
		if ours.Status != theirs.Status || ours.Assignee != theirs.Assignee || ours.Anchor != theirs.Anchor ||
			!slices.EqualFunc(ours.Messages, theirs.Messages, sameMessage) ||
			!slices.EqualFunc(ours.Suggestions, theirs.Suggestions, func(a, b Suggestion) bool {
				return sameProposal(a, b) && a.Status == b.Status
			}) {
			return errors.New("different additions with the same ID")
		}
		return nil
	}
	if err := mergeField("status", base.Status, &ours.Status, theirs.Status); err != nil {
		return err
	}
	if err := mergeField("assignee", base.Assignee, &ours.Assignee, theirs.Assignee); err != nil {
		return err
	}
	if err := mergeField("anchor", base.Anchor, &ours.Anchor, theirs.Anchor); err != nil {
		return err
	}
	messages, err := mergeHistory("message", base.Messages, ours.Messages, theirs.Messages, messageKey, mergeMessage)
	if err != nil {
		return err
	}
	ours.Messages = messages
	ours.Suggestions, err = mergeHistory("suggestion", base.Suggestions, ours.Suggestions, theirs.Suggestions, suggestionKey, mergeSuggestion)
	return err
}

func sameMessage(a, b Message) bool {
	return a.ID == b.ID && a.Author == b.Author && a.CreatedAt.Equal(b.CreatedAt) && a.Body == b.Body
}

func mergeMessage(base, ours, theirs *Message) error {
	if !sameMessage(*ours, *theirs) || base != nil && !sameMessage(*ours, *base) {
		return errors.New("different messages with the same ID")
	}
	return nil
}

func sameProposal(a, b Suggestion) bool {
	return a.ID == b.ID && a.Author == b.Author && a.CreatedAt.Equal(b.CreatedAt) &&
		a.Anchor == b.Anchor && a.Replacement == b.Replacement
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
