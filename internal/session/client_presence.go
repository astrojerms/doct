package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strings"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

var (
	// ErrPresenceInterrupted permits refreshing a still-current lease, never
	// replaying a join or displaying the last list as current.
	ErrPresenceInterrupted = errors.New("presence temporarily unavailable")
	ErrPresenceFull        = errors.New("presence is full")
	errPresenceResponse    = errors.New("invalid presence response")
)

// Presence makes a single live request under the displayed identity. The
// caller supplies the same displayed name on renewal to verify the reply.
func Presence(ctx context.Context, target string, v View, op, name, lease string) (PresenceResult, error) {
	s, err := remoteFor(target)
	if err != nil {
		return PresenceResult{}, err
	}
	return s.presence(ctx, v, op, name, lease)
}

func (d *RemoteDocument) Presence(ctx context.Context, v View, op, name, lease string) (PresenceResult, error) {
	if v.DocumentID != d.session.documentID || !project.ValidPath(v.Path) {
		return PresenceResult{}, ErrStale
	}
	return d.session.presence(ctx, v, op, name, lease)
}

func (s remoteSession) presence(ctx context.Context, v View, op, name, lease string) (PresenceResult, error) {
	if err := s.checkActor(v.Actor); err != nil {
		return PresenceResult{}, err
	}
	if s.token == "" && !loopbackOrigin(strings.TrimSuffix(s.base, "/d/"+s.documentID)) || v.Actor != nil && v.Actor.Agent {
		return PresenceResult{}, ErrDenied
	}
	if strings.TrimSpace(v.Instance) == "" || v.Actor != nil && v.Actor.Name != name {
		return PresenceResult{}, ErrStale
	}
	if !ValidPresenceName(name) || len(v.Instance)+len(v.DocumentID) > MaxPresenceRequest {
		return PresenceResult{}, ErrInvalid
	}
	req := PresenceRequest{Op: op, Instance: v.Instance, DocumentID: &v.DocumentID, Lease: lease}
	switch op {
	case "join":
		if lease != "" {
			return PresenceResult{}, ErrInvalid
		}
		if v.Actor == nil {
			req.Name = name
		} else {
			req.ExpectedActor = v.Actor
		}
	case "refresh", "leave":
		if !ValidPresenceLease(lease) {
			return PresenceResult{}, ErrInvalid
		}
	default:
		return PresenceResult{}, ErrInvalid
	}
	if s.token != "" && containsCredential(reflect.ValueOf(req), s.token) {
		return PresenceResult{}, ErrInvalid
	}
	data, err := json.Marshal(req)
	if err != nil || len(data) > MaxPresenceRequest {
		return PresenceResult{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := s.send(ctx, http.MethodPost, "/api/presence", "application/json", bytes.NewReader(data))
	if err != nil {
		return PresenceResult{}, presenceFailure(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return PresenceResult{}, presenceStatus(resp.StatusCode)
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || resp.ContentLength > MaxPresenceResponse || !strings.EqualFold(resp.Header.Get("Cache-Control"), "no-store") {
		return PresenceResult{}, errPresenceResponse
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxPresenceResponse+1))
	if err != nil {
		return PresenceResult{}, presenceFailure(ctx, err)
	}
	var result PresenceResult
	if len(body) > MaxPresenceResponse || review.CheckRecordLimit(body, MaxParticipants) != nil ||
		strictjson.Decode(body, &result, req.checkPresenceField) != nil || !req.matches(result, name, s.token != "") {
		return PresenceResult{}, errPresenceResponse
	}
	if err := ctx.Err(); err != nil {
		return PresenceResult{}, err
	}
	if !s.credentialsMatch() || s.token != "" && containsCredential(reflect.ValueOf(result), s.token) {
		return PresenceResult{}, ErrAccess
	}
	return result, nil
}

// Require explicit empty IDs and false self markers too. Even empty lease or
// participant fields are not part of a leave receipt.
func (req PresenceRequest) checkPresenceField(field string, value any) error {
	switch field {
	case "":
		keys := value.(map[string]bool)
		if !keys["document_id"] || req.Op == "leave" && (keys["lease"] || keys["participants"]) {
			return errPresenceResponse
		}
	case "participants":
		if !value.(map[string]bool)["self"] {
			return errPresenceResponse
		}
	}
	return nil
}

func (req PresenceRequest) matches(r PresenceResult, name string, protected bool) bool {
	if r.Instance != req.Instance || r.DocumentID != *req.DocumentID {
		return false
	}
	if req.Op == "leave" {
		return true
	}
	if !ValidPresenceLease(r.Lease) || req.Op == "refresh" && r.Lease != req.Lease {
		return false
	}
	var seen map[string]bool
	if protected {
		seen = make(map[string]bool, len(r.Participants))
	}
	self := false
	for _, p := range r.Participants {
		if !ValidPresenceName(p.Name) || strings.Contains(p.Name, r.Lease) || seen[p.Name] {
			return false
		}
		if protected {
			seen[p.Name] = true
		}
		if p.Self {
			if self || p.Name != name {
				return false
			}
			self = true
		}
	}
	return self
}

// Never propagate server text or a transport error that may echo the lease.
func presenceFailure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, ErrAccess):
		return ErrAccess
	case errors.Is(err, io.EOF), interrupted(err):
		return ErrPresenceInterrupted
	default:
		return errPresenceResponse
	}
}

func presenceStatus(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return ErrAccess
	case http.StatusForbidden:
		return ErrDenied
	case http.StatusNotFound:
		return ErrDocumentUnavailable
	case http.StatusConflict:
		return ErrStale
	case http.StatusTooManyRequests:
		return ErrPresenceFull
	case http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return ErrPresenceInterrupted
	default:
		if status >= 300 && status < 400 {
			return ErrAccess
		}
		return errPresenceResponse
	}
}
