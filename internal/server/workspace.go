package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Never clean, redirect or unescape a selector into an accepted spelling.
// Only document operations may have a prefix, and must have one.
func workspaceRoute(u *url.URL) (route, id string) {
	if u.RawPath != "" || u.Opaque != "" {
		return "", ""
	}
	rest, scoped := strings.CutPrefix(u.Path, "/d/")
	if !scoped {
		switch u.Path {
		case "/api/document", "/api/threads", "/api/events", "/api/presence":
			return "", ""
		}
		return u.Path, ""
	}
	id, operation, ok := strings.Cut(rest, "/")
	if ok && project.ValidID(id) {
		switch operation {
		case "api/document", "api/threads", "api/events", "api/presence":
			return rest[len(id):], id
		}
	}
	return "", ""
}

// Both direct requests and aggregate reads must narrow authority before
// even binding the directories that hold the source and review.
func (s *site) bindWorkspace(p *principal, id string) (binding, error) {
	user := p.forDocument(id)
	if user == nil {
		return binding{}, session.ErrAccess
	}
	started := time.Now()
	store, err := s.project.Store(id)
	if err != nil {
		if !errors.Is(err, review.ErrBusy) {
			s.presence.lose(started, id)
		}
		return binding{}, err
	}
	return binding{site: s, user: user, store: store}, nil
}

// Neither missing nor ungranted IDs reveal existence. A live login can
// still read other documents, or sign out, even if this review is lost.
func (s *site) unavailable(w http.ResponseWriter, p *principal, err error) {
	switch {
	case !p.authorized():
		unauthorized(w)
	case errors.Is(err, review.ErrBusy):
		fail(w, http.StatusServiceUnavailable, "document busy")
	default:
		fail(w, http.StatusNotFound, "document unavailable")
	}
}

// Protected credentials include a check of the project and private files.
// Anonymous loopback still needs the project check, even for an empty tree.
func (s *site) workspaceActive(w http.ResponseWriter, p *principal) bool {
	if !p.authorized() {
		unauthorized(w)
		return false
	}
	if s.access == nil && s.project.Check() != nil {
		fail(w, http.StatusServiceUnavailable, "workspace unavailable")
		return false
	}
	return true
}

func (s *site) catalog(w http.ResponseWriter, r *http.Request, p *principal) {
	var q catalog.Query
	if r.Method == http.MethodGet {
		q.Op = "list"
	} else {
		// Run validates values. Also reject inapplicable fields explicitly
		// set to their zero values, rather than silently widening a query.
		check := func(key string, _ any) error {
			switch key {
			case "offset":
				if q.Op == "list" {
					return catalog.ErrInvalidQuery
				}
			case "query", "author", "assignee", "status":
				if q.Op != "search" {
					return catalog.ErrInvalidQuery
				}
			case "as":
				if q.Op != "inbox" {
					return catalog.ErrInvalidQuery
				}
			}
			return nil
		}
		if !readJSON(w, r, &q, check) {
			return
		}
	}
	if !s.workspaceActive(w, p) {
		return
	}
	var actor string
	if p.actor != nil {
		actor = p.actor.Name
	}
	// Documents supplies only included metadata. Run further intersects
	// the caller's allow list before invoking read for any selected ID.
	docs := slices.DeleteFunc(s.project.Documents(), func(doc project.Document) bool {
		return !p.permitsDocument(doc.DocumentID)
	})
	read := func(_ context.Context, id string) (session.View, error) {
		b, err := s.bindWorkspace(p, id)
		if err != nil {
			return session.View{}, err
		}
		started := time.Now()
		v, err := session.BoundCatalogViewAs(b.store, q.Op, b.user.reviewAccess())
		b.lostBinding(started, err)
		return v, err
	}
	result, err := catalog.Run(r.Context(), q, docs, actor, read)
	if r.Context().Err() != nil || !s.workspaceActive(w, p) {
		return
	}
	if errors.Is(err, review.ErrBusy) {
		fail(w, http.StatusServiceUnavailable, "workspace busy")
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid workspace query")
		return
	}
	result.Instance, result.Actor = p.instance, p.actor
	writeJSON(w, http.StatusOK, result)
}
