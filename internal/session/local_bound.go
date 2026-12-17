package session

import (
	"fmt"
	"time"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/review"
)

// MaxActorBytes keeps new workspace authors and recipients queryable.
const MaxActorBytes = 4096

// The caller narrows the configured IDs before acquiring a store. Check this
// grant before opening files and ask the store to verify the actual review
// under that same authority. The label is for display, never path-based I/O.
func readBoundSnapshot(store *review.Store, access review.Access, images asset.Set) (localSnapshot, error) {
	if err := checkAccess(access, store.DocumentID()); err != nil {
		return localSnapshot{}, err
	}
	started := time.Now()
	doc, file, err := store.ReadWithAssets(func(id string) error { return checkAccess(access, id) }, images)
	if access.Observe != nil {
		access.Observe(started, file.DocumentID, err)
	}
	if err != nil {
		return localSnapshot{}, err
	}
	return localSnapshot{doc, doc.Revision(), file}, nil
}

// BoundViewAs returns the current visible discussion for one workspace ID.
func BoundViewAs(store *review.Store, access review.Access) (View, error) {
	return BoundThreadsAs(store, ThreadFilter{}, access)
}

// BoundThreadsAs narrows the visible discussion before computing placement.
func BoundThreadsAs(store *review.Store, filter ThreadFilter, access review.Access) (View, error) {
	return BoundThreadsWithAssets(store, filter, access, nil)
}

// BoundThreadsWithAssets supports a presentation's explicit launch grants.
func BoundThreadsWithAssets(store *review.Store, filter ThreadFilter, access review.Access, images asset.Set) (View, error) {
	if filter.Inbox != "" && access.Role != "" && access.Role != "open" && filter.Inbox != access.Name {
		return View{}, ErrDenied
	}
	s, err := readBoundSnapshot(store, access, images)
	if err != nil {
		return View{}, err
	}
	return s.boundView(filter, access)
}

func (s *localSnapshot) boundView(filter ThreadFilter, access review.Access) (View, error) {
	v := s.view(filter, access)
	if access.Role == "" {
		removePurge(v.Trash)
		for i := range v.Threads {
			removePurge(v.Threads[i].Controls)
		}
	}
	return disclose(v, access)
}

// ThreadEvidence distinguishes a redirected selection and submitted messages
// from ordinary replies without exposing delivery or management records.
type ThreadEvidence struct {
	Reattached          bool     `json:"reattached"`
	SubmittedMessageIDs []string `json:"submitted_message_ids"`
}

// BoundPresentationThread inspects one visible discussion. Use the same
// checked snapshot for its placement, guard and reconciliation evidence.
func BoundPresentationThread(store *review.Store, id string, access review.Access, images asset.Set) (Result, ThreadEvidence, error) {
	s, err := readBoundSnapshot(store, access, images)
	if err != nil {
		return Result{}, ThreadEvidence{}, err
	}
	t, err := s.file.Find(id)
	if err != nil {
		return Result{}, ThreadEvidence{}, err
	}
	var index *artifact.Index
	if !t.Target.IsZero() {
		index = s.doc.Artifacts()
	}
	r := result(&s.file, t, access, s.doc.Markdown, s.revision, index)
	evidence := ThreadEvidence{
		Reattached:          s.file.Reattached(id),
		SubmittedMessageIDs: submittedMessageIDs(t, s.file.Deliveries),
	}
	if err := checkAccess(access, r.DocumentID); err != nil {
		return Result{}, ThreadEvidence{}, err
	}
	return r, evidence, nil
}

// A submission in any presentation sharing this document rules out an
// immediate reply. Return only IDs still visible on the inspected thread.
func submittedMessageIDs(t *review.Thread, deliveries []review.Delivery) []string {
	submitted := make(map[string]bool)
	for i := range deliveries {
		d := &deliveries[i]
		for _, item := range d.Items {
			if item.ThreadID == t.ID {
				submitted[item.MessageID] = true
			}
		}
		for _, reply := range d.Replies {
			if reply.ThreadID == t.ID {
				submitted[reply.MessageID] = true
			}
		}
	}
	ids := []string{}
	for i := range t.Messages {
		m := &t.Messages[i]
		if !m.Deleted && submitted[m.ID] {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// BoundCatalogViewAs projects only the evidence needed by a catalog query.
// Counts need neither the source string nor placements. Search and inbox
// retain the current context for typed discussions without granting images.
func BoundCatalogViewAs(store *review.Store, op string, access review.Access) (View, error) {
	s, err := readBoundSnapshot(store, access, nil)
	if err != nil {
		return View{}, err
	}
	v := s.header()
	v.Threads = s.project(ThreadFilter{}, func(t *review.Thread) Thread {
		item := Thread{Thread: *t}
		if !t.Target.IsZero() {
			if op == "search" || op == "inbox" && t.Status == "open" {
				item.locateTarget(s.doc.Markdown, s.doc.Artifacts())
			}
		} else if op == "inbox" && t.Status == "open" {
			for i := range t.Messages {
				if q := t.Messages[i].Request; q != nil && q.Revision == s.revision {
					item.Location = t.Anchor.Locate(s.doc.Markdown, s.revision)
					break
				}
			}
		}
		return item
	})
	if op == "search" {
		v.Markdown = string(s.doc.Markdown)
	}
	return disclose(v, access)
}

func disclose(v View, access review.Access) (View, error) {
	if err := checkAccess(access, v.DocumentID); err != nil {
		return View{}, err
	}
	if access.Role != "" && access.Role != "open" {
		v.Actor = &Actor{Name: access.Name, Role: access.Role, Agent: access.Agent, SourceWrite: Allowed(access, "accept")}
	}
	return v, nil
}

// BoundReplyAs lets an explicitly bound host condition a reply on the whole
// inspected discussion, including its placement. Ordinary replies (including
// HTTP) still reject the guard field.
func BoundReplyAs(store *review.Store, a Action, access review.Access) (Result, error) {
	return BoundReplyWithAssets(store, a, access, nil)
}

// BoundReplyWithAssets projects the answer using the host's admitted images.
func BoundReplyWithAssets(store *review.Store, a Action, access review.Access, images asset.Set) (Result, error) {
	if err := a.guardReply(); err != nil {
		return Result{}, err
	}
	return BoundApplyWithAssets(store, a, access, images)
}

// BoundApplyAs always targets the initialized review in store. An explicit
// inspection is an additional precondition, including on operations whose
// single-file form does not accept expected_document_id.
func BoundApplyAs(store *review.Store, a Action, access review.Access) (Result, error) {
	if !a.Target.IsZero() && a.ExpectedDocumentID == nil {
		id := store.DocumentID()
		a.ExpectedDocumentID = &id
	}
	return BoundApplyWithAssets(store, a, access, nil)
}

// BoundApplyWithAssets uses launch grants supplied by a presentation host.
// Neither the action nor the store's document binding grants image access.
func BoundApplyWithAssets(store *review.Store, a Action, access review.Access, images asset.Set) (Result, error) {
	id := store.DocumentID()
	if err := checkAccess(access, id); err != nil {
		return Result{}, err
	}
	if a.Op == "purge" || a.Op == "init" {
		return Result{}, ErrDenied
	}
	a.attribute(access)
	if len(a.Author) > MaxActorBytes || len(a.Assignee) > MaxActorBytes {
		return Result{}, fmt.Errorf("%w: author and assignee must each fit in %d bytes", ErrInvalid, MaxActorBytes)
	}
	if a.ExpectedDocumentID != nil && *a.ExpectedDocumentID != id {
		return Result{}, ErrStale
	}
	// The store enforces this exact ID under lock for every operation. Keep
	// the independent workspace precondition out of legacy field validation.
	if a.Target.IsZero() {
		a.ExpectedDocumentID = nil
	}
	r, err := applyAs(store, a, access, images)
	// Once source is published, acceptance must finish recording the decision
	// even if the caller's login expires. Don't return the result in that case.
	if denied := checkAccess(access, id); denied != nil {
		return Result{}, denied
	}
	if err != nil {
		return Result{}, err
	}
	r.Path = store.Path()
	if access.Role == "" && r.Thread != nil {
		removePurge(r.Thread.Controls)
	}
	return r, nil
}

// Purge is an administrative single-file operation, even for a local owner.
func removePurge(controls []review.Control) {
	for i := range controls {
		controls[i].Purge = false
	}
}
