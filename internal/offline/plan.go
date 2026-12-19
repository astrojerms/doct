package offline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// Plans exist only for the lifetime of the two locks. Even after deferral,
// build the decisions from the pairs again, never from a saved preview.
type syncPlan struct {
	preview    Result
	source     sourcePlan
	discussion discussionPlan
}

// The pair identities bind physical files as well as their bytes. Binding
// covers the checkout, lineage and common state, but not the reminder. Bump
// the domain version if reconciliation or choice semantics change.
func planID(work, hub *pair, s *checkoutState) (string, error) {
	h := sha256.New()
	err := json.NewEncoder(h).Encode(struct {
		Domain, Checkout, Binding string
		Work, Hub                 pairIdentity
	}{"doct.sync.plan.v4", s.ID, s.Binding, work.identity(), hub.identity()})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// An ordinal distinguishes decisions even when the same words occur twice.
// Include the target as well so reordering can never redirect an old choice.
func conflictID(plan string, i int, c Conflict) string {
	h := sha256.New()
	fmt.Fprintf(h, "doct.sync.choice.v1:%s:%d:%s:%d:%d:", plan, i, c.Kind, c.StartLine, c.LineCount)
	h.Write([]byte(c.ThreadID))
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func makePlan(work, hub *pair, s *checkoutState, id string) (syncPlan, error) {
	d, err := planDiscussion(s.Review, work.Review.Data, hub.Review.Data,
		s.Source, work.Source.Data, hub.Source.Data, s.Lineage, hub.Path)
	if err != nil {
		return syncPlan{}, err
	}
	m, err := planSource(s.Source, work.Source.Data, hub.Source.Data)
	if err != nil {
		return syncPlan{}, err
	}
	r := pairResult(work, hub, "ready")
	r.Plan = id
	if s.Deferred == id {
		r.Deferral = "current"
	} else if s.Deferred != "" {
		r.Deferral = "stale"
	}
	r.Conflicts = append(m.conflicts, d.conflicts...)
	r.Changes = append(m.changes, d.changes...)
	if err := checkPreviewSize(r); err != nil {
		return syncPlan{}, err
	}
	if len(r.Conflicts) != 0 {
		r.State = "conflicts"
		for i, c := range r.Conflicts {
			r.Conflicts[i].ID = conflictID(id, i, c)
		}
	} else if len(m.changes) == 0 && d.unchanged {
		r.State = "unchanged"
	}
	return syncPlan{r, m, d}, nil
}

// Labels, quotes and source context can be repeated across many records.
// Bound the aggregate before CLI quoting or JSON encoding amplifies it.
func checkPreviewSize(r Result) error {
	// Leave room for all --resolve arguments in a single command. Do not
	// truncate a preview and then accept choices for only the visible part.
	if len(r.Conflicts) > 1024 {
		return errors.New("too many sync conflicts for a single command (limit 1024); reconcile a smaller set of edits")
	}
	remaining := int64(64 << 20)
	for i := range r.Changes {
		c := &r.Changes[i]
		remaining -= int64(256 + len(c.Base) + len(c.Value) + len(c.ID) + len(c.ThreadID) + len(c.Quote) + len(c.Author))
		if a := c.Answer; a != nil {
			remaining -= int64(len(a.QuestionID) + len(a.Kind) + len(a.Digest))
			switch v := a.Value.Data.(type) {
			case string:
				remaining -= int64(len(v))
			case []string:
				for _, id := range v {
					remaining -= int64(len(id))
				}
			}
		}
	}
	for i := range r.Conflicts {
		c := &r.Conflicts[i]
		remaining -= int64(256 + len(c.Base) + len(c.Before) + len(c.After) + len(c.Work) + len(c.Hub) + len(c.ThreadID) + len(c.Quote))
	}
	if remaining < 0 {
		return errors.New("sync preview exceeds the 64 MiB output budget; reconcile a smaller set of edits")
	}
	return nil
}

func orderedChoices(conflicts []Conflict, choices map[string]string) ([]string, error) {
	if len(choices) != len(conflicts) {
		return nil, errors.New("provide exactly one --resolve ID=work or ID=hub per sync conflict")
	}
	sides := make([]string, len(conflicts))
	for i, c := range conflicts {
		side, ok := choices[c.ID]
		if !ok {
			return nil, errors.New("unknown or stale conflict ID; use only the IDs from the current preview")
		}
		if side != "work" && side != "hub" {
			return nil, errors.New("resolve a sync conflict with work or hub")
		}
		sides[i] = side
	}
	return sides, nil
}
