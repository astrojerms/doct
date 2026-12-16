package offline

import (
	"errors"
	"fmt"
)

// Checkout creates an exclusive, private working copy of an initialized hub.
func Checkout(hub, dir string) (Result, error) {
	return finish(createCheckout(hub, dir))
}

func pairResult(work, hub *pair, state string) Result {
	return Result{
		Work: work.Path, Hub: hub.Path, DocumentID: hub.DocumentID,
		WorkRevision: work.Revision, HubRevision: hub.Revision,
		State: state, Deferral: "none",
	}
}

// A failed final pair check must not return a previously computed preview.
// Keep the JSON shape uniform on success.
func finish(r Result, err error) (Result, error) {
	if err != nil {
		return Result{}, err
	}
	if r.Conflicts == nil {
		r.Conflicts = []Conflict{}
	}
	if r.Changes == nil {
		r.Changes = []Change{}
	}
	if r.Deferral == "" {
		r.Deferral = "none"
	}
	return r, nil
}

// Preview inspects both pairs and their last completed common state, read-only.
func Preview(work, hub string) (Result, error) {
	return reconnect(work, hub, previewOp, "", nil)
}

// Defer stores only the ID of a current, conflicting plan in the checkout.
func Defer(work, hub, plan string) (Result, error) {
	return reconnect(work, hub, deferOp, plan, nil)
}

// Apply publishes one inspected plan. Each conflict ID must occur exactly
// once; callers parsing repeated options must reject duplicates before Apply.
func Apply(work, hub, plan string, choices map[string]string) (Result, error) {
	return reconnect(work, hub, applyOp, plan, choices)
}

// Recover resumes only an explicitly requested, interrupted publication.
func Recover(work, hub string) (Result, error) {
	return reconnect(work, hub, recoverOp, "", nil)
}

type operation int

const (
	previewOp operation = iota
	deferOp
	applyOp
	recoverOp
)

func reconnect(workPath, hubPath string, op operation, expected string, choices map[string]string) (Result, error) {
	var result Result
	err := withPairs(workPath, hubPath, op == recoverOp, func(work, hub *pair) error {
		s, err := loadState(work, hub)
		if err != nil {
			return err
		}
		if op == recoverOp {
			state, err := recoverPublication(work, hub, s)
			if err != nil {
				return err
			}
			result = pairResult(work, hub, state)
			return nil
		}
		// The journal can outlive either endpoint's pending marker.
		if err := work.Root.Absent(journalPath); err != nil {
			return fmt.Errorf("%w: %v", ErrPending, err)
		}
		id, err := planID(work, hub, s)
		if err != nil {
			return err
		}
		if op != previewOp && id != expected {
			return ErrStalePlan
		}
		p, err := makePlan(work, hub, s, id)
		if err != nil {
			return err
		}
		// withPairs checks both endpoints again before releasing the result.
		// The state is separate from those files and must still match too.
		if err := s.Check(); err != nil {
			return err
		}
		switch op {
		case previewOp:
			result = p.preview
		case deferOp:
			if len(p.preview.Conflicts) == 0 {
				return errors.New("only a conflicting sync plan can be deferred")
			}
			if s.Deferred != id {
				if err := deferState(work, hub, s, id); err != nil {
					return err
				}
			}
			result = pairResult(work, hub, "deferred")
			result.Plan, result.Deferral = id, "current"
		case applyOp:
			result, err = p.apply(work, hub, s, choices)
		}
		return err
	})
	return finish(result, err)
}

func (p *syncPlan) apply(work, hub *pair, s *checkoutState, choices map[string]string) (Result, error) {
	sides, err := orderedChoices(p.preview.Conflicts, choices)
	if err != nil {
		return Result{}, err
	}
	if p.preview.State == "unchanged" {
		if s.Deferred != "" {
			if err := deferState(work, hub, s, ""); err != nil {
				return Result{}, err
			}
		}
		return pairResult(work, hub, "unchanged"), nil
	}
	n := len(p.source.conflicts)
	source, err := p.source.resolve(sides[:n])
	if err != nil {
		return Result{}, err
	}
	workReview, hubReview, err := p.discussion.resolve(sides[n:], source)
	if err != nil {
		return Result{}, err
	}
	if err := publish(work, hub, s, source, workReview, hubReview); err != nil {
		return Result{}, err
	}
	return pairResult(work, hub, "applied"), nil
}
