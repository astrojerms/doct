package session

import (
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/review"
)

// MaxActorBytes keeps new workspace authors and recipients queryable.
const MaxActorBytes = 4096

// The caller narrows the configured IDs before acquiring a store. Check this
// grant before opening files and ask the store to verify the actual review
// under that same authority. The label is for display, never path-based I/O.
func readBoundSnapshot(store *review.Store, access review.Access) (localSnapshot, error) {
	if err := checkAccess(access, store.DocumentID()); err != nil {
		return localSnapshot{}, err
	}
	doc, file, err := store.Read(func(id string) error { return checkAccess(access, id) })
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
	if filter.Inbox != "" && access.Role != "" && access.Role != "open" && filter.Inbox != access.Name {
		return View{}, ErrDenied
	}
	s, err := readBoundSnapshot(store, access)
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

// BoundCatalogViewAs projects only the evidence needed by a catalog query.
// Counts need neither the source string nor placements. Only an open request
// at the current revision can depend on placement in the workspace inbox.
func BoundCatalogViewAs(store *review.Store, op string, access review.Access) (View, error) {
	s, err := readBoundSnapshot(store, access)
	if err != nil {
		return View{}, err
	}
	v := s.header()
	v.Threads = s.project(ThreadFilter{}, func(t *review.Thread) Thread {
		item := Thread{Thread: *t}
		if op == "inbox" && t.Status == "open" {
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
	if a.Op != "reply" || strings.TrimSpace(a.Guard) == "" || strings.TrimSpace(a.Revision) == "" {
		return Result{}, fmt.Errorf("%w: guarded reply requires a revision and discussion guard", ErrInvalid)
	}
	a.replyGuard, a.Guard = a.Guard, ""
	return BoundApplyAs(store, a, access)
}

// BoundApplyAs always targets the initialized review in store. An explicit
// inspection is an additional precondition, including on operations whose
// single-file form does not accept expected_document_id.
func BoundApplyAs(store *review.Store, a Action, access review.Access) (Result, error) {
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
	a.ExpectedDocumentID = nil
	r, err := applyAs(store, a, access)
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
