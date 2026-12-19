package workspace

import (
	"context"
	"errors"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Document is immutable. The client has no selected-document state.
type Document struct {
	client *Client
	id     string
	store  *review.Store
	remote *session.RemoteDocument
}

func (c *Client) Bind(id string) (*Document, error) {
	if !c.permits(id) {
		return nil, catalog.ErrUnavailable
	}
	d := &Document{client: c, id: id}
	var err error
	if c.Remote() {
		d.remote, err = c.remote.Bind(id)
		if errors.Is(err, session.ErrDocumentUnavailable) {
			return nil, catalog.ErrUnavailable
		}
	} else {
		d.store, err = c.project.Store(id)
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Document) DocumentID() string { return d.id }
func (d *Document) Remote() bool       { return d.remote != nil }

func (d *Document) access(ctx context.Context) review.Access {
	a := d.client.launch
	a.DocumentID = d.id
	a.Active = func() bool { return ctx.Err() == nil }
	return a
}

func (d *Document) Read(ctx context.Context) (session.View, error) {
	return d.ReadThreads(ctx, session.ThreadFilter{})
}

// ReadThreads projects only the selected local threads. For a remote view,
// verify the complete response before narrowing it.
func (d *Document) ReadThreads(ctx context.Context, filter session.ThreadFilter) (session.View, error) {
	c := d.client
	if err := c.active(ctx); err != nil {
		return session.View{}, err
	}
	if !d.Remote() {
		v, err := session.BoundThreadsAs(d.store, filter, d.access(ctx))
		if errors.Is(err, review.ErrBusy) {
			return session.View{}, session.ErrSnapshotInterrupted
		}
		return v, err
	}
	v, err := d.remote.Read(ctx)
	var actor session.Actor
	if err == nil {
		actor, err = c.identity(v.Actor, false)
	}
	if err := c.checkLive(ctx, err, v.Instance, &actor); err != nil {
		return session.View{}, err
	}
	if filter.Inbox != "" && v.Actor != nil && filter.Inbox != v.Actor.Name {
		return session.View{}, session.ErrDenied
	}
	v.FilterThreads(filter)
	return v, nil
}

// Apply uses the caller's displayed view, or a zero View for a noninteractive
// operation. Never turn conflicting or incomplete evidence into a fresh read.
func (d *Document) Apply(ctx context.Context, v session.View, a session.Action) (session.Result, error) {
	c := d.client
	if err := c.active(ctx); err != nil {
		return session.Result{}, err
	}
	if a.Op == "init" || a.Op == "purge" || !session.Allowed(c.launch, a.Op) {
		return session.Result{}, session.ErrDenied
	}
	if a.ExpectedDocumentID != nil && *a.ExpectedDocumentID != d.id {
		return session.Result{}, session.ErrStale
	}
	if !a.Target.IsZero() {
		// The selected workspace ID is itself the review precondition.
		// Never acquire a typed selection's guards from a new read.
		if a.Target.Kind == "region" {
			return session.Result{}, session.ErrDenied
		}
		a.ExpectedDocumentID = &d.id
		if a.Revision == "" {
			a.Revision = v.Revision
		}
		if d.Remote() && a.Instance == "" {
			a.Instance = v.Instance
			if c.launch.Agent && v.DocumentID == "" {
				// A remote MCP launch pins the listener before serving tools.
				c.mu.Lock()
				a.Instance = c.instance
				c.mu.Unlock()
			}
		}
		if a.Revision == "" || d.Remote() && a.Instance == "" {
			return session.Result{}, session.ErrInvalid
		}
	}
	if v.DocumentID == "" {
		if v.Path != "" || v.Instance != "" || v.Revision != "" || v.Actor != nil || v.Threads != nil || v.Trash != nil ||
			v.Markdown != "" || v.HTML != "" || v.Artifacts != nil || v.QuestionScan != "" || v.Questions != nil {
			return session.Result{}, session.ErrStale
		}
		if d.Remote() {
			var err error
			v, err = d.Read(ctx)
			if err != nil {
				return session.Result{}, err
			}
		}
	} else if v.DocumentID != d.id || v.Revision == "" || a.Revision != "" && a.Revision != v.Revision {
		return session.Result{}, session.ErrStale
	}
	if !d.Remote() {
		if v.Instance != "" || a.Instance != "" || v.DocumentID != "" && v.Path != d.store.Path() {
			return session.Result{}, session.ErrStale
		}
		if a.Revision == "" {
			a.Revision = v.Revision
		}
		return session.BoundApplyAs(d.store, a, d.access(ctx))
	}
	// Only a response can establish the login. A view supplied by a caller
	// cannot switch it or override the launch ceiling on an agent grant.
	var actor session.Actor
	if v.Actor != nil {
		actor = *v.Actor
		v.Actor = &actor
	}
	identity, err := c.identity(v.Actor, false)
	if err != nil {
		return session.Result{}, err
	}
	if !c.inspected(v.Instance, identity) {
		return session.Result{}, session.ErrStale
	}
	r, err := d.remote.Apply(ctx, v, a)
	if err := c.checkLive(ctx, err, r.Instance, &identity); err != nil {
		return session.Result{}, err
	}
	return r, nil
}

func (c *Client) inspected(instance string, identity session.Actor) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.revoked && c.actorPinned && c.instance == instance && c.actor == identity
}

// Presence never opens a local store, consults the catalog or reads source.
// Use only a previously inspected live login and this exact document.
func (d *Document) Presence(ctx context.Context, v session.View, op, name, lease string) (session.PresenceResult, error) {
	c := d.client
	if !d.Remote() || c.launch.Agent || v.Actor != nil && v.Actor.Agent {
		return session.PresenceResult{}, session.ErrDenied
	}
	if err := c.active(ctx); err != nil {
		return session.PresenceResult{}, err
	}
	identity, err := c.identity(v.Actor, false)
	if err != nil {
		return session.PresenceResult{}, err
	}
	if !c.inspected(v.Instance, identity) {
		return session.PresenceResult{}, session.ErrStale
	}
	result, err := d.remote.Presence(ctx, v, op, name, lease)
	if err := c.checkLive(ctx, err, result.Instance, &identity); err != nil {
		return session.PresenceResult{}, err
	}
	return result, nil
}

// ErrDisconnected marks a temporary gap; reconnects stay on the same binding.
var ErrDisconnected = errors.New("workspace disconnected")

// Watch delivers fresh snapshots synchronously, including on reconnect. A
// lost grant or changed identity ends the watch instead of starting over.
func (d *Document) Watch(ctx context.Context, changed func(session.View, error)) error {
	c := d.client
	if err := c.active(ctx); err != nil {
		return err
	}
	if !d.Remote() {
		return session.WatchBoundViews(ctx, d.store, d.access(ctx), func(v session.View, err error) {
			if errors.Is(err, session.ErrSnapshotInterrupted) {
				err = ErrDisconnected
			}
			changed(v, err)
		})
	}
	err := d.remote.Watch(ctx, func(instance string) error {
		if err := c.checkLive(ctx, nil, instance, nil); err != nil {
			return err
		}
		v, err := d.Read(ctx)
		if err != nil {
			return err
		}
		changed(v, nil)
		return nil
	}, func() { changed(session.View{}, ErrDisconnected) })
	return c.checkLive(ctx, err, "", nil)
}
