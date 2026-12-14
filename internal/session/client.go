package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

const requestTimeout = 15 * time.Second

// Remote distinguishes HTTP(S) targets from file names. Validate the URL before
// making requests, not here: a malformed URL must not fall back to a local write.
func Remote(target string) bool {
	scheme, _, ok := strings.Cut(target, "://")
	return ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

// Read returns the Markdown and current placement of every review thread.
func Read(ctx context.Context, target string) (View, error) {
	return ReadThreads(ctx, target, ThreadFilter{})
}

// ReadThreads selects local threads before placement. A server supplies a
// complete snapshot, so validate that snapshot before filtering it.
func ReadThreads(ctx context.Context, target string, filter ThreadFilter) (View, error) {
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	if !Remote(target) {
		return LocalThreadsAs(target, filter, review.Access{})
	}
	s, err := remoteFor(target)
	if err != nil {
		return View{}, err
	}
	var view View
	if err := s.requestJSON(ctx, "/api/document", nil, &view); err != nil {
		return View{}, err
	}
	if err := s.checkActor(view.Actor); err != nil {
		return View{}, err
	}
	if view.Revision == "" || view.Threads == nil {
		return View{}, errors.New("incomplete session document")
	}
	for i := range view.Threads {
		if err := checkLocation(&view.Threads[i]); err != nil {
			return View{}, err
		}
	}
	if filter != (ThreadFilter{}) {
		view.Threads = slices.DeleteFunc(view.Threads, func(t Thread) bool {
			return !filter.matches(&t.Thread)
		})
	}
	return view, nil
}

// Apply submits a single change. Remote writes require a revision, so fetch one
// if needed, but never refresh an explicit guard or retry a failed write.
func Apply(ctx context.Context, target string, a Action) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if !Remote(target) {
		return LocalApply(target, a)
	}
	if a.Op == "purge" {
		return Result{}, ErrDenied
	}
	if err := a.checkManagement(); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	s, err := remoteFor(target)
	if err != nil {
		return Result{}, err
	}
	if s.token != "" {
		a.Author = "" // Only the server can attribute an authenticated action.
	}
	needInstance := a.Instance == "" && (s.token != "" || a.Managed())
	if a.Revision == "" || needInstance {
		// Skip decoding rendered HTML and discussions just to obtain guards.
		var guard struct {
			Revision string `json:"revision"`
			Instance string `json:"instance"`
			Actor    *Actor `json:"actor"`
		}
		if err := s.requestJSON(ctx, "/api/document", nil, &guard); err != nil {
			return Result{}, err
		}
		if err := s.checkActor(guard.Actor); err != nil {
			return Result{}, err
		}
		if guard.Revision == "" {
			return Result{}, errors.New("missing session revision")
		}
		if a.Revision == "" {
			a.Revision = guard.Revision
		}
		if needInstance {
			if guard.Instance == "" {
				return Result{}, errors.New("missing session instance")
			}
			a.Instance = guard.Instance
		}
	}
	var result Result
	if err := s.requestJSON(ctx, "/api/threads", &a, &result); err != nil {
		return Result{}, err
	}
	noThread := a.Op == "init" || a.Op == "delete-thread"
	if result.Revision == "" || result.DocumentID == "" || (result.Thread == nil) != noThread {
		return Result{}, errors.New("incomplete session result")
	}
	if result.Thread != nil {
		if err := checkLocation(result.Thread); err != nil {
			return Result{}, err
		}
	}
	return result, nil
}

func checkLocation(t *Thread) error {
	l := t.Location
	if l.State == "attached" && (l.Start == nil || l.End == nil || *l.Start < 0 || *l.End <= *l.Start) {
		return fmt.Errorf("invalid attached location for thread %q", t.ID)
	}
	return nil
}

func (s remoteSession) requestJSON(ctx context.Context, path string, action *Action, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	method := http.MethodGet
	var body io.Reader
	if action != nil {
		data, err := json.Marshal(action)
		if err != nil {
			return err
		}
		method, body = http.MethodPost, bytes.NewReader(data)
	}
	resp, err := s.send(ctx, method, path, "application/json", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden && action != nil && action.Managed() {
		// A moderation denial does not revoke access to the document.
		return ErrDenied
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s.responseError(resp)
	}
	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("invalid session response: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected data after session response")
	}
	return nil
}

func (s remoteSession) responseError(resp *http.Response) error {
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("%w: session redirects are not allowed", ErrAccess)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: authentication required; check DOCT_ORIGIN and DOCT_TOKEN", ErrAccess)
	case resp.StatusCode == http.StatusForbidden && s.token != "":
		return fmt.Errorf("%w: forbidden for this role", ErrAccess)
	}
	var problem struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&problem); err != nil ||
		problem.Error == "" || s.token != "" && strings.Contains(problem.Error, s.token) {
		problem.Error = fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	if resp.StatusCode == http.StatusConflict {
		if problem.Error == ErrStale.Error() {
			return ErrStale
		}
		return fmt.Errorf("%w: %s", ErrStale, strings.TrimPrefix(problem.Error, ErrStale.Error()+": "))
	}
	return errors.New(problem.Error)
}
