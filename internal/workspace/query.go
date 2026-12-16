package workspace

import (
	"context"
	"errors"
	"slices"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Query applies the launch scope at the source, never by discarding rows from
// a broader response. An explicit query scope may only narrow that launch.
func (c *Client) Query(ctx context.Context, q catalog.Query) (catalog.Result, error) {
	if err := c.active(ctx); err != nil {
		return catalog.Result{}, err
	}
	if c.Remote() {
		return c.remoteQuery(ctx, q)
	}
	if err := c.project.Check(); err != nil {
		return catalog.Result{}, err
	}
	docs := c.project.Documents()
	if c.allow != nil {
		docs = slices.DeleteFunc(docs, func(doc project.Document) bool { return !c.permits(doc.DocumentID) })
	}
	read := func(ctx context.Context, id string) (session.View, error) {
		doc, err := c.Bind(id)
		if err != nil {
			return session.View{}, err
		}
		return session.BoundCatalogViewAs(doc.store, q.Op, doc.access(ctx))
	}
	result, err := catalog.Run(ctx, q, docs, c.launch.Name, read)
	if err != nil && !errors.Is(err, review.ErrBusy) {
		return catalog.Result{}, err
	}
	if err := c.project.Check(); err != nil {
		return catalog.Result{}, err
	}
	if err != nil {
		return catalog.Result{}, session.ErrSnapshotInterrupted
	}
	if c.launch.Role != "" {
		result.Actor = &session.Actor{Name: c.launch.Name, Role: c.launch.Role, SourceWrite: c.launch.SourceWrite}
	}
	return result, nil
}

func (c *Client) remoteQuery(ctx context.Context, q catalog.Query) (catalog.Result, error) {
	// An empty slice would become an omitted field on the wire. Reject it
	// before encoding, including for an otherwise unrestricted human query.
	if err := q.Validate(); err != nil {
		return catalog.Result{}, err
	}
	if q.Allow == nil {
		q.Allow = c.allow
	} else {
		for _, id := range q.Allow {
			if !c.permits(id) {
				return catalog.Result{}, session.ErrDenied
			}
		}
	}
	var body any
	if q.Op != "list" || q.Allow != nil {
		body = &q
	}
	var result catalog.Result
	var actor session.Actor
	err := c.remote.Query(ctx, body, &result)
	if err == nil {
		actor, err = c.identity(result.Actor, true)
	}
	if err == nil {
		err = c.validateRows(q, &result, actor)
	}
	if err := c.checkLive(ctx, err, result.Instance, &actor); err != nil {
		return catalog.Result{}, err
	}
	return result, nil
}

// Check the scope again on receipt, including IDs embedded in links. Reject
// the whole page if the origin returned data for a different principal or
// selection: even pagination and counts would no longer be trustworthy.
func (c *Client) validateRows(q catalog.Query, r *catalog.Result, actor session.Actor) error {
	if r.Documents == nil || r.Matches == nil || len(r.Documents) > project.MaxDocuments || len(r.Matches) > catalog.PageSize ||
		q.Op == "list" && (len(r.Matches) != 0 || r.HasMore) || q.Op != "list" && len(r.Documents) != 0 ||
		q.Op == "inbox" && q.As != "" && r.Actor != nil && actor.Name != q.As {
		return session.ErrAccess
	}
	valid := func(id, path, revision string) bool {
		return project.ValidID(id) && project.ValidPath(path) && revision != "" && (q.Allow == nil || slices.Contains(q.Allow, id))
	}
	seen := make(map[string]bool, len(r.Documents))
	for i := range r.Documents {
		e := &r.Documents[i]
		if !valid(e.DocumentID, e.Path, e.Revision) || seen[e.DocumentID] || e.Open < 0 || e.Threads < e.Open ||
			e.Threads > review.MaxSharedRecords || i > 0 && e.Path <= r.Documents[i-1].Path {
			return session.ErrAccess
		}
		seen[e.DocumentID] = true
		if identity, err := c.identity(e.Actor, false); err != nil || identity != actor {
			return session.ErrAccess
		}
	}
	for i := range r.Matches {
		m := &r.Matches[i]
		if !valid(m.DocumentID, m.Path, m.Revision) || len(m.Snippet) > catalog.MaxSnippetBytes ||
			m.Kind == "document" || q.Op == "inbox" && m.Kind != "thread" {
			return session.ErrAccess
		}
		target := catalog.Target{Kind: m.Kind, DocumentID: m.DocumentID, ThreadID: m.ThreadID, MessageID: m.MessageID, Start: m.Start, End: m.End}
		if m.Kind == "passage" {
			if !m.Target.IsZero() {
				return session.ErrAccess
			}
			target.Revision = m.Revision
		}
		if parsed, err := catalog.Parse(m.Fragment); err != nil || parsed != target {
			return session.ErrAccess
		}
	}
	return nil
}
