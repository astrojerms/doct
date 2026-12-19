package offline

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

type discussionPlan struct {
	changes   []Change
	conflicts []Conflict
	unchanged bool

	// The initial merge handles clean plans and all-hub decisions. Only
	// assignment choices can change these results, never a selection.
	work, hub                       []byte
	base, originalWork, originalHub []byte
	lineage, path                   string
	sources                         [3][]byte
}

func planDiscussion(base, work, hub, baseSource, workSource, hubSource []byte, lineage, path string) (discussionPlan, error) {
	r, err := review.SyncDiscussion(base, work, hub, lineage, nil)
	if err != nil {
		return discussionPlan{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	p := discussionPlan{
		work: r.Work, hub: r.Hub, unchanged: r.Unchanged, path: path,
		sources: [3][]byte{baseSource, workSource, hubSource},
	}
	// A selection made on one copy can still be checked against the
	// other copy or the base, even after a subsequent local editor save.
	for i, source := range p.sources {
		if !knownSource(p.sources[:i], source) {
			if err := validateDiscussionSource(path, source, r.Base, r.OriginalWork, r.OriginalHub); err != nil {
				return discussionPlan{}, err
			}
		}
	}
	if !r.Unchanged {
		p.describe(r)
	}
	if len(p.conflicts) != 0 {
		p.base, p.originalWork, p.originalHub, p.lineage = base, work, hub, lineage
	}
	return p, nil
}

func knownSource(sources [][]byte, data []byte) bool {
	for _, s := range sources {
		if bytes.Equal(s, data) {
			return true
		}
	}
	return false
}

func (p discussionPlan) resolve(choices []string, source []byte) (work, hub []byte, err error) {
	if len(choices) != len(p.conflicts) {
		return nil, nil, errors.New("expected one decision per assignment conflict")
	}
	var useWork map[string]bool
	for i, choice := range choices {
		switch choice {
		case "work":
			if useWork == nil {
				useWork = make(map[string]bool)
			}
			useWork[p.conflicts[i].ThreadID] = true
		case "hub":
		default:
			return nil, nil, errors.New("expected work or hub for assignment decision")
		}
	}
	work, hub = p.work, p.hub
	if len(useWork) != 0 {
		r, err := review.SyncDiscussion(p.base, p.originalWork, p.originalHub, p.lineage, useWork)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
		}
		work, hub = r.Work, r.Hub
	}
	// A mixed resolution can recreate a fourth, previously unseen revision.
	// The hub includes every shared selection plus local recovery evidence.
	if !knownSource(p.sources[:], source) {
		f, err := review.DecodeShared(hub)
		if err != nil {
			return nil, nil, err
		}
		if err := validateDiscussionSource(p.path, source, f); err != nil {
			return nil, nil, err
		}
	}
	return work, hub, nil
}

// Share one lazy artifact index across the discussions. As in review's
// ValidateSource, a mismatch on any *other* revision is just a placement
// outcome. Never request an image, relocate a mark or quote private evidence.
func validateDiscussionSource(path string, data []byte, files ...review.File) error {
	s := review.Source{Snapshot: document.Snapshot{Path: path, Markdown: data}}
	validText := func(a anchor.Anchor) bool {
		if a.Revision != s.Revision() {
			return true
		}
		end := a.Start + len(a.Quote)
		if end+a.After > len(data) || string(data[a.Start:end]) != a.Quote {
			return false
		}
		return a.Context == "" || fmt.Sprintf("%x", sha256.Sum256(data[a.Start-a.Before:end+a.After])) == a.Context
	}
	valid := func(t *review.Thread, version int) bool {
		if t.Hidden() {
			return true
		}
		if version >= 7 && s.ValidateAddressRanges(t) != nil {
			return false
		}
		if !t.Target.IsZero() {
			return t.Anchor.Revision != s.Revision() || s.Artifacts().ValidateOriginal(t.Target, t.Anchor) == nil
		}
		if !validText(t.Anchor) {
			return false
		}
		for i := range t.Suggestions {
			if !validText(t.Suggestions[i].Anchor) {
				return false
			}
		}
		for i := range t.Messages {
			if q := t.Messages[i].Request; q != nil && !validText(anchor.Anchor{Revision: q.Revision, Start: q.Start, Quote: q.Quote}) {
				return false
			}
		}
		return true
	}
	invalid := func() error {
		return fmt.Errorf("%w: discussion selection does not match the original Markdown", ErrUnsupported)
	}
	for _, f := range files {
		for i := range f.Threads {
			if !valid(&f.Threads[i], f.Version) {
				return invalid()
			}
		}
		for i := range f.History {
			if t := f.History[i].Saved; t != nil && !valid(t, f.Version) {
				return invalid()
			}
		}
	}
	return nil
}
