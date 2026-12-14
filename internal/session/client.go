package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A redirect could replay a mutation or disclose discussion data to another host.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

const requestTimeout = 15 * time.Second

// Remote distinguishes HTTP(S) targets from file names. Validate the URL before
// making requests, not here: a malformed URL must not fall back to a local write.
func Remote(target string) bool {
	scheme, _, ok := strings.Cut(target, "://")
	return ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

func sessionURL(target string) (string, error) {
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || u.EscapedPath() != "" && u.EscapedPath() != "/" ||
		u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("expected a session root URL such as http://127.0.0.1:7331")
	}
	return u.Scheme + "://" + u.Host, nil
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
		return localView(target, filter)
	}
	base, err := sessionURL(target)
	if err != nil {
		return View{}, err
	}
	var view View
	if err := requestJSON(ctx, base+"/api/document", nil, &view); err != nil {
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
	base, err := sessionURL(target)
	if err != nil {
		return Result{}, err
	}
	if a.Revision == "" {
		// Skip decoding rendered HTML and discussions just to obtain a guard.
		var guard struct {
			Revision string `json:"revision"`
		}
		if err := requestJSON(ctx, base+"/api/document", nil, &guard); err != nil {
			return Result{}, err
		}
		if guard.Revision == "" {
			return Result{}, errors.New("missing session revision")
		}
		a.Revision = guard.Revision
	}
	var result Result
	if err := requestJSON(ctx, base+"/api/threads", &a, &result); err != nil {
		return Result{}, err
	}
	if result.Revision == "" || result.DocumentID == "" || (result.Thread == nil) != (a.Op == "init") {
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

func requestJSON(ctx context.Context, endpoint string, action *Action, out any) error {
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
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if action != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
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

func responseError(resp *http.Response) error {
	var problem struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&problem); err != nil || problem.Error == "" {
		problem.Error = resp.Status
	}
	if resp.StatusCode == http.StatusConflict {
		if problem.Error == ErrStale.Error() {
			return ErrStale
		}
		return fmt.Errorf("%w: %s", ErrStale, strings.TrimPrefix(problem.Error, ErrStale.Error()+": "))
	}
	return errors.New(problem.Error)
}
