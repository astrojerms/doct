package session

import (
	"context"
	"errors"
	"strings"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

// ErrDocumentUnavailable does not invalidate access to other documents.
var ErrDocumentUnavailable = errors.New("workspace document unavailable")

// WorkspaceRemote pins a session root and its credentials. A document binding
// is a separate value: neither a query nor a switch can retarget another call.
type WorkspaceRemote struct{ session remoteSession }

type RemoteDocument struct{ session remoteSession }

func ConnectWorkspace(target string) (*WorkspaceRemote, error) {
	s, err := remoteFor(target)
	if err != nil {
		return nil, err
	}
	s.workspace = true
	return &WorkspaceRemote{session: s}, nil
}

func (w *WorkspaceRemote) Protected() bool { return w.session.token != "" }

// Query exchanges typed catalog records at the workspace endpoint only. The
// catalog depends on session for its projected views, not vice versa.
func (w *WorkspaceRemote) Query(ctx context.Context, query, result any) error {
	return w.session.requestJSON(ctx, "/api/workspace", query, result)
}

func (w *WorkspaceRemote) Bind(id string) (*RemoteDocument, error) {
	s := w.session
	if !project.ValidID(id) || s.token != "" && strings.Contains(id, s.token) {
		return nil, ErrDocumentUnavailable
	}
	s.documentID = id
	s.base += "/d/" + id
	return &RemoteDocument{session: s}, nil
}

func (d *RemoteDocument) Read(ctx context.Context) (View, error) {
	v, err := d.session.readView(ctx)
	if err != nil {
		return View{}, err
	}
	if !project.ValidPath(v.Path) {
		return View{}, ErrAccess
	}
	return v, nil
}

// Apply sends one action bound to the displayed view. The workspace identity
// applies to every operation, independently of legacy expected_document_id.
func (d *RemoteDocument) Apply(ctx context.Context, v View, a Action) (Result, error) {
	s := d.session
	if v.DocumentID != s.documentID || !project.ValidPath(v.Path) ||
		a.ExpectedDocumentID != nil && *a.ExpectedDocumentID != s.documentID ||
		a.Instance != "" && a.Instance != v.Instance || a.Revision != "" && a.Revision != v.Revision {
		return Result{}, ErrStale
	}
	if err := s.checkActor(v.Actor); err != nil {
		return Result{}, err
	}
	if a.Op == "init" || a.Op == "purge" || !v.Actor.Allowed(a.Op) || v.Actor == nil && a.Op == "accept" {
		return Result{}, ErrDenied
	}
	if err := a.checkAddressAuthor(v.Actor); err != nil {
		return Result{}, err
	}
	if !a.Target.IsZero() {
		if a.Target.Kind == "region" {
			return Result{}, ErrDenied
		}
		a.ExpectedDocumentID = &s.documentID
	}
	if err := a.Bind(v); err != nil {
		return Result{}, err
	}
	result, err := s.submit(ctx, &a)
	if err != nil {
		return Result{}, err
	}
	if result.Path != v.Path {
		return Result{}, ErrAccess
	}
	return result, nil
}

// Watch delivers only complete invalidations for this exact ID. The client
// compares the event instance with its pinned workspace and the fresh view.
func (d *RemoteDocument) Watch(ctx context.Context, changed func(string) error, disconnected func()) error {
	return d.session.watch(ctx, changed, disconnected)
}

// Decode directly from the decoder's bounded buffer. A byte limit alone can
// still let millions of empty JSON objects allocate full Thread values.
// Strict decoding also rejects conflicting duplicate identity fields.
type workspaceResponse struct {
	out          any
	catalog      bool
	legacySource bool
}

func (r workspaceResponse) UnmarshalJSON(data []byte) error {
	if !r.catalog {
		check := checkProjectionField
		if r.legacySource {
			check = checkLegacyProjectionField
		}
		return projectionSchema(true).Decode(data, r.out, check)
	}
	// 200 inbox rows with up to three reasons each.
	const records = 1024
	if len(data) >= 2*records {
		if err := review.CheckRecordLimit(data, records); err != nil {
			return err
		}
	}
	return strictjson.Decode(data, r.out, checkProjectionField)
}

func (s remoteSession) eventInstance(data string) (string, error) {
	var event struct {
		DocumentID string `json:"document_id"`
		Instance   string `json:"instance"`
	}
	if strictjson.Decode([]byte(data), &event, nil) != nil || event.DocumentID != s.documentID || event.Instance == "" ||
		s.token != "" && strings.Contains(event.Instance, s.token) || !s.currentCredentials() {
		return "", ErrAccess
	}
	return event.Instance, nil
}
