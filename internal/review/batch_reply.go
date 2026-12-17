package review

import (
	"fmt"
	"slices"
)

// Attached checks current placement with this reader's image grants.
// Mark suppression does not change placement. Never use the original text
// anchor as a fallback for an unavailable artifact.
func (s *Source) Attached(t *Thread) bool {
	if t.Target.IsZero() {
		return t.Anchor.Locate(s.Markdown, s.Revision()).State == "attached"
	}
	return s.Artifacts().Locate(t.Target).State == "attached"
}

type replyTarget struct {
	guard    string
	count    int
	position int
	staged   Thread
}

// stageReplies checks the same pre-batch snapshot for every reply. Index
// only requested threads and compute placement and the guard once per target.
func (f *File) stageReplies(doc *Source, replies []DraftReply, d *Delivery) (map[string]*replyTarget, error) {
	if len(replies) == 0 {
		return nil, nil
	}
	targets := make(map[string]*replyTarget, len(replies))
	for _, r := range replies {
		target := targets[r.ThreadID]
		if target == nil {
			target = &replyTarget{guard: r.Guard}
			targets[r.ThreadID] = target
		} else if target.guard != r.Guard {
			return nil, fmt.Errorf("%w: replies refer to different states of the same discussion", ErrSubmissionConflict)
		}
		target.count++
	}

	p := f.Project(Access{Role: "open"})
	remaining := len(targets)
	for i := range f.Threads {
		t := &f.Threads[i]
		target := targets[t.ID]
		if target == nil {
			continue
		}
		if t.Hidden() || t.Status != "open" || p.ThreadGuard(t) != target.guard || !doc.Attached(t) {
			return nil, fmt.Errorf("%w: reply target changed or is unavailable", ErrSubmissionConflict)
		}
		target.position, target.staged = i, *t
		remaining--
		if remaining == 0 {
			break
		}
	}
	if remaining != 0 {
		return nil, fmt.Errorf("%w: reply target is unavailable", ErrSubmissionConflict)
	}

	// Clip first so even a thread with spare capacity gets a private message
	// array. Repeated replies share that array, in preview order.
	for _, target := range targets {
		target.staged.Messages = slices.Grow(slices.Clip(target.staged.Messages), target.count)
	}
	d.Replies = make([]DeliveryReply, len(replies))
	for i, r := range replies {
		t := &targets[r.ThreadID].staged
		if err := t.Reply(d.Author, r.Body); err != nil {
			return nil, fmt.Errorf("%w: reply %d: %v", ErrInvalidSubmission, i+1, err)
		}
		d.Replies[i] = DeliveryReply{Index: r.Index, ThreadID: t.ID, MessageID: t.Messages[len(t.Messages)-1].ID}
	}
	return targets, nil
}
