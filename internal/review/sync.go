package review

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
)

// SyncResult retains the original snapshots for source validation and the
// shared result for reporting. Hub and OriginalHub can contain private data.
type SyncResult struct {
	Base, OriginalWork, OriginalHub, Shared File
	Hub, Work                               []byte
	Assignments                             []string
	Unchanged                               bool
}

var (
	errSyncHistory = errors.New("inconsistent discussion identity, selection, attribution, decision or history")
	errSyncRemoved = errors.New("offline activity targets a deleted or purged discussion")
)

// SyncDiscussion compares a checkout with its last agreed projection. Only
// ordinary additions, assignments and status flow back to the hub. For a
// disputed assignment the provisional result keeps the hub value unless
// useWork names that thread; Assignments lists all disputes either way.
func SyncDiscussion(base, work, hub []byte, lineage string, useWork map[string]bool) (SyncResult, error) {
	var result SyncResult
	for _, input := range []struct {
		data []byte
		file *File
	}{{base, &result.Base}, {work, &result.OriginalWork}, {hub, &result.OriginalHub}} {
		f, err := DecodeShared(input.data)
		if err != nil {
			return SyncResult{}, err
		}
		*input.file = f
	}
	root, recoverable, err := syncAncestor(&result.Base, base, lineage)
	if err != nil {
		return SyncResult{}, err
	}
	original, local := &result.OriginalHub, &result.OriginalWork
	if original.DocumentID != root.DocumentID || local.DocumentID != root.DocumentID || original.Version < root.Version {
		return SyncResult{}, errSyncHistory
	}
	if err := validateOffline(&result.Base, local); err != nil {
		return SyncResult{}, err
	}
	// Deliveries can interleave after an independent Git merge. Compare by
	// immutable stream slot, without changing the hub's order or replaying any.
	deliveries, err := mergeDeliveries(root.Deliveries, root.Deliveries, original.Deliveries)
	if err != nil || checkNewContributions(local, deliveries[len(root.Deliveries):]) != nil {
		return SyncResult{}, errSyncHistory
	}
	merged := *original
	merged.Version = max(original.Version, local.Version)
	common, remote, checkout := root.discussions(), original.discussions(), local.discussions()
	join := func(base, current, offline *Thread) error {
		tip := remote.discussionAt(current)
		if base == nil {
			if !tip.same(checkout.discussionAt(offline)) {
				return errSyncHistory
			}
			return nil
		}
		ancestor := common.discussionAt(base)
		owners, saved := recoverable[base.ID]
		if saved && owners != "" && tip.content != nil && owners != hiddenOwners(original, ancestor.records) {
			return errSyncHistory
		}
		if err := tip.checkAncestry(ancestor, saved); err != nil {
			return errSyncHistory
		}
		if base.Hidden() {
			return nil // only the hub can have restored it
		}
		if current.Hidden() {
			if offline.Status != base.Status || offline.Assignee != base.Assignee || len(offline.Messages) != len(base.Messages) {
				return errSyncRemoved
			}
			return nil
		}
		if !sameOrigin(base, current) || len(tip.h.Steps) == 0 && current.Anchor != base.Anchor {
			return errSyncHistory
		}
		if err := mergeField("status", base.Status, &current.Status, offline.Status); err != nil {
			return errSyncHistory
		}
		if err := mergeField("assignment", base.Assignee, &current.Assignee, offline.Assignee); err != nil {
			result.Assignments = append(result.Assignments, base.ID)
			if useWork[base.ID] {
				current.Assignee = offline.Assignee
			}
		}
		// checkAncestry has already proved every base message is retained
		// with valid transitions. A new ID present twice must be the exact
		// same ordinary contribution, never a collision with a managed one.
		joinMessage := func(prior, a, b *Message) error {
			if prior == nil && (!sameMessage(*a, *b) || original.history(a.ID).Target != "") {
				return errSyncHistory
			}
			return nil
		}
		messages, err := mergeHistory("message", base.Messages, slices.Clip(current.Messages), offline.Messages, messageKey, joinMessage)
		if err != nil {
			return errSyncHistory
		}
		current.Messages = messages
		return nil
	}
	merged.Threads, err = mergeHistory("thread", root.Threads, slices.Clone(original.Threads), local.Threads, threadKey, join)
	if err != nil {
		// mergeHistory diagnostics include opaque IDs. Never disclose those
		// from a removed or otherwise inconsistent history.
		if errors.Is(err, errSyncRemoved) {
			return SyncResult{}, errSyncRemoved
		}
		return SyncResult{}, errSyncHistory
	}
	result.Hub = hub
	if !reflect.DeepEqual(&merged, original) {
		result.Hub, err = encodeSync(&merged)
		if err != nil {
			return SyncResult{}, err
		}
	}
	result.Shared = merged.SharingCopy()
	// syncAncestor proved the base is canonical. Reuse it for an exact
	// match, but compare encodings on a mismatch: optional empty arrays
	// and equivalent UTC timestamps need not decode to identical Go values.
	projected := base
	if !reflect.DeepEqual(&result.Shared, &result.Base) {
		projected, err = encodeSync(&result.Shared)
		if err != nil {
			return SyncResult{}, err
		}
	}
	// Preserve independently formatted work. Only the new common state
	// needs to fit the shared limits in canonical form.
	sameWork := bytes.Equal(work, projected)
	if !sameWork && !bytes.Equal(work, base) {
		canonical, err := encodeReview(local)
		if err != nil {
			return SyncResult{}, errSyncHistory
		}
		sameWork = bytes.Equal(canonical, projected)
	}
	result.Work = work
	if !sameWork {
		result.Work = projected
	}
	result.Unchanged = sameWork && bytes.Equal(projected, base) && syncLineage(&merged, &result.Shared) == lineage
	return result, nil
}

// The canonical base has no Saved or Prior payloads, so pointer equality
// requires their absence on the working copy too. Compare every retired
// child in order, independent of the decoded UTC location.
func sameSyncHistory(a, b history) bool {
	return a.Target == b.Target && a.Owner == b.Owner && a.Origin == b.Origin &&
		a.Saved == b.Saved && slices.Equal(a.Steps, b.Steps) &&
		slices.EqualFunc(a.Retired, b.Retired, func(x, y retired) bool {
			x.CreatedAt, y.CreatedAt = x.CreatedAt.UTC(), y.CreatedAt.UTC()
			return x == y
		})
}

// A working copy is an ordinary review, not authority to import management
// history. Existing records must still be in order; local posting appends.
func validateOffline(base, work *File) error {
	if len(work.Deliveries) != len(base.Deliveries) || !deliveryPrefix(base.Deliveries, work.Deliveries) {
		return errors.New("offline presentation deliveries cannot be synchronized")
	}
	if !slices.EqualFunc(base.History, work.History, sameSyncHistory) {
		for _, h := range work.History {
			prior := base.history(h.Target)
			if h.Owner != prior.Owner {
				return errors.New("offline protected ownership cannot be synchronized")
			}
			if len(h.Steps) > len(prior.Steps) {
				// DecodeShared has restricted operations to known literals.
				return errors.New("offline moderation (" + h.last().Op + ") cannot be synchronized")
			}
		}
		return errSyncHistory
	}
	if len(work.Threads) < len(base.Threads) {
		return errSyncHistory
	}
	version := base.Version
	for i := range work.Threads {
		t := &work.Threads[i]
		var prior Thread
		if i < len(base.Threads) {
			prior = base.Threads[i]
			if t.ID != prior.ID || !sameOrigin(t, &prior) || t.Anchor != prior.Anchor || t.Hidden() != prior.Hidden() || t.Unhighlighted != prior.Unhighlighted {
				return errSyncHistory
			}
		} else {
			if t.OriginalQuote != t.Anchor.Quote || t.Hidden() || t.Unhighlighted {
				return errSyncHistory
			}
			if !t.Target.IsZero() {
				version = max(version, 5)
			}
		}
		if !slices.EqualFunc(t.Suggestions, prior.Suggestions, func(a, b Suggestion) bool {
			return sameProposal(a, b) && a.Status == b.Status
		}) {
			return errors.New("offline proposals or suggestion decisions cannot be synchronized")
		}
		if len(t.Messages) < len(prior.Messages) || !slices.EqualFunc(prior.Messages, t.Messages[:len(prior.Messages)], sameMessage) {
			return errSyncHistory
		}
		for _, m := range t.Messages[len(prior.Messages):] {
			if m.typed() || m.Agent {
				return errors.New("offline review requests, responses or agent attribution cannot be synchronized")
			}
		}
	}
	if version != work.Version {
		return errors.New("unsupported offline discussion version change")
	}
	return nil
}
