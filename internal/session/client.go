package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/question"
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

// ReadWithAssets binds local placement to the granted snapshots.
func ReadWithAssets(ctx context.Context, target string, images asset.Set) (View, error) {
	return ReadThreadsWithAssets(ctx, target, ThreadFilter{}, images)
}

// ReadThreads selects local threads before placement. A server supplies a
// complete snapshot, so validate that snapshot before filtering it.
func ReadThreads(ctx context.Context, target string, filter ThreadFilter) (View, error) {
	return ReadThreadsWithAssets(ctx, target, filter, nil)
}

// ReadThreadsWithAssets never mixes client-side grants with a listener's view.
func ReadThreadsWithAssets(ctx context.Context, target string, filter ThreadFilter, images asset.Set) (View, error) {
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	if !Remote(target) {
		return LocalThreadsWithAssets(target, filter, review.Access{}, images)
	}
	if len(images) != 0 {
		return View{}, fmt.Errorf("%w: local image grants are not allowed for URLs", ErrInvalid)
	}
	s, err := remoteFor(target)
	if err != nil {
		return View{}, err
	}
	view, err := s.readView(ctx)
	if err != nil {
		return View{}, err
	}
	view.FilterThreads(filter)
	return view, nil
}

// FilterThreads narrows a fresh snapshot in place, after validation.
func (v *View) FilterThreads(filter ThreadFilter) {
	if filter.SourceOnly {
		v.Threads, v.Trash = []Thread{}, nil
		return
	}
	if filter != (ThreadFilter{}) {
		v.Threads = slices.DeleteFunc(v.Threads, func(t Thread) bool {
			return !filter.matches(&t.Thread)
		})
	}
}

func (s remoteSession) readView(ctx context.Context) (View, error) {
	view, _, err := s.readSnapshot(ctx)
	return view, err
}

type snapshotResponse struct {
	view          View
	technical     bool
	htmlArtifacts bool
}

func (s remoteSession) readSnapshot(ctx context.Context) (View, *artifact.Index, error) {
	var response snapshotResponse
	if err := s.requestJSON(ctx, "/api/document", nil, &response); err != nil {
		return View{}, nil, err
	}
	view := response.view
	if view.Presentation != nil && !s.presentationTarget() {
		return View{}, nil, ErrAccess
	}
	if s.workspace && (view.DocumentID != s.documentID || view.Instance == "" || len(view.Markdown) > review.MaxSharedBytes) {
		return View{}, nil, ErrAccess
	}
	if err := s.checkActor(view.Actor); err != nil {
		return View{}, nil, err
	}
	if view.Actor != nil && (view.Instance == "" || view.Actor.Agent && !review.ValidHandle(view.DocumentID)) {
		return View{}, nil, fmt.Errorf("%w: incomplete authenticated session", ErrAccess)
	}
	if view.Revision == "" || view.Threads == nil {
		return View{}, nil, errors.New("incomplete session document")
	}
	index, err := s.checkProjection(&view, response.technical, response.htmlArtifacts)
	if err != nil {
		return View{}, nil, err
	}
	return view, index, nil
}

func (a Action) remoteGuards() error {
	if !a.Target.IsZero() && strings.TrimSpace(a.Instance) == "" {
		return fmt.Errorf("%w: remote artifact comment requires an explicit instance", ErrInvalid)
	}
	if a.Op == "accept" && (strings.TrimSpace(a.Revision) == "" || strings.TrimSpace(a.Guard) == "") {
		return fmt.Errorf("%w: remote acceptance requires an explicit revision and discussion guard", ErrInvalid)
	}
	if err := a.checkGuards(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// Bind supplies missing preconditions from one authorized remote snapshot.
// Never infer an acceptance guard or the revision a respondent reviewed.
func (a *Action) Bind(v View) error {
	if err := a.remoteGuards(); err != nil {
		return err
	}
	if !a.Target.IsZero() && (a.Revision != v.Revision || a.Instance != v.Instance || *a.ExpectedDocumentID != v.DocumentID) {
		return ErrStale
	}
	if v.Revision == "" || v.Instance == "" || a.Collaboration() && v.DocumentID == "" {
		return errors.New("incomplete session preconditions")
	}
	if a.Collaboration() && a.Guard == "" {
		for i := range v.Threads {
			t := &v.Threads[i]
			if !a.targets(t) {
				continue
			}
			if len(t.Controls) == 0 || t.Controls[0].ID != t.ID || t.Controls[0].Guard == "" {
				return errors.New("missing session discussion guard")
			}
			a.Guard = t.Controls[0].Guard
			break
		}
		if a.Guard == "" {
			return fmt.Errorf("%w: discussion target not found", ErrInvalid)
		}
	}
	if a.ExpectedDocumentID == nil && (a.Collaboration() || a.PostsMessage()) {
		id := v.DocumentID
		a.ExpectedDocumentID = &id
	}
	if a.Revision == "" {
		a.Revision = v.Revision
	}
	if a.Instance == "" {
		a.Instance = v.Instance
	}
	return nil
}

// Decisions and answers name a child, but guard its entire discussion.
func (a Action) targets(t *Thread) bool {
	switch a.Op {
	case "complete", "approve":
		for i := range t.Messages {
			if t.Messages[i].ID == a.ID && t.Messages[i].Request != nil {
				return true
			}
		}
	case "edit", "delete", "undo":
		if a.Op == "undo" && a.ID == t.ID {
			return true
		}
		for i := range t.Messages {
			if t.Messages[i].ID == a.ID {
				return true
			}
		}
	case "accept", "reject":
		for i := range t.Suggestions {
			if t.Suggestions[i].ID == a.ID {
				return true
			}
		}
	default:
		return t.ID == a.ID
	}
	return false
}

// Apply submits a single change. Remote writes require a revision, so fetch one
// if needed, but never refresh an explicit guard or retry a failed write.
func Apply(ctx context.Context, target string, a Action) (Result, error) {
	return ApplyWithAssets(ctx, target, a, nil)
}

// ApplyWithAssets uses the same launch grants as an interactive local view.
func ApplyWithAssets(ctx context.Context, target string, a Action, images asset.Set) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if !Remote(target) {
		return LocalApplyWithAssets(target, a, review.Access{}, images)
	}
	if len(images) != 0 {
		return Result{}, fmt.Errorf("%w: local image grants are not allowed for URLs", ErrInvalid)
	}
	if a.Op == "purge" {
		return Result{}, ErrDenied
	}
	if err := a.remoteGuards(); err != nil {
		return Result{}, err
	}
	s, err := remoteFor(target)
	if err != nil {
		return Result{}, err
	}
	if s.token == "" && a.Op == "accept" {
		return Result{}, ErrDenied
	}
	needInstance := a.Instance == "" && (s.token != "" || a.Managed() || a.Collaboration())
	// Numeric loopback URLs can serve presentations, which require a
	// live instance even with an explicit revision. They never allow init.
	checkPresentation := a.Instance == "" && a.Op != "init" && s.presentationTarget()
	if a.Collaboration() && a.Guard == "" {
		view, err := s.readView(ctx)
		if err != nil {
			return Result{}, err
		}
		if err := a.Bind(view); err != nil {
			return Result{}, err
		}
	} else if a.Revision == "" || needInstance || checkPresentation || a.Collaboration() && a.ExpectedDocumentID == nil ||
		s.token != "" && a.Op == "address" && a.Author != "" {
		// Skip decoding rendered HTML and discussions just to obtain guards.
		var guard documentGuard
		if err := s.requestJSON(ctx, "/api/document", nil, &guard); err != nil {
			return Result{}, err
		}
		if err := s.checkActor(guard.Actor); err != nil {
			return Result{}, err
		}
		if err := a.checkAddressAuthor(guard.Actor); err != nil {
			return Result{}, err
		}
		if guard.Presentation != nil {
			if !s.presentationTarget() {
				return Result{}, ErrAccess
			}
			needInstance = a.Instance == ""
			if a.PostsMessage() && a.ExpectedDocumentID == nil {
				a.ExpectedDocumentID = &guard.DocumentID
			}
		}
		if guard.Revision == "" || needInstance && guard.Instance == "" {
			return Result{}, errors.New("missing session preconditions")
		}
		if a.Collaboration() && a.ExpectedDocumentID == nil {
			if guard.DocumentID == "" {
				return Result{}, errors.New("missing review identity")
			}
			a.ExpectedDocumentID = &guard.DocumentID
		}
		if a.Revision == "" {
			a.Revision = guard.Revision
		}
		if needInstance {
			a.Instance = guard.Instance
		}
	}
	return s.submit(ctx, &a)
}

func (a *Action) checkAddressAuthor(actor *Actor) error {
	if a.Op == "address" && actor != nil && a.Author != "" && a.Author != actor.Name {
		return fmt.Errorf("%w: address --author does not match the authenticated name", ErrDenied)
	}
	return nil
}

func (s remoteSession) submit(ctx context.Context, a *Action) (Result, error) {
	if s.token != "" {
		a.Author = "" // Only the server can attribute an authenticated action.
	}
	var body any = a
	if s.workspace {
		body = &struct {
			*Action
			DocumentID string `json:"document_id"`
		}{a, s.documentID}
	}
	var result Result
	if err := s.requestJSON(ctx, "/api/threads", body, &result); err != nil {
		return Result{}, err
	}
	if s.workspace && (result.DocumentID != s.documentID || result.Instance != a.Instance ||
		a.Op != "accept" && result.Revision != a.Revision) {
		return Result{}, ErrAccess
	}
	noThread := a.Op == "init" || a.Op == "delete-thread"
	if result.Revision == "" || result.DocumentID == "" || (result.Thread == nil) != noThread {
		return Result{}, errors.New("incomplete session result")
	}
	if a.ExpectedDocumentID != nil && *a.ExpectedDocumentID != "" && result.DocumentID != *a.ExpectedDocumentID {
		return Result{}, fmt.Errorf("%w: unexpected session document", ErrAccess)
	}
	if t := result.Thread; t != nil {
		if err := t.checkAnswer(result.Revision, nil, question.Inventory{}); err != nil {
			return Result{}, err
		}
		if t.AnswerSelection != nil && !a.matchesAnswerThread(&result) {
			return Result{}, ErrAccess
		}
		if err := s.checkLocation(t); err != nil {
			return Result{}, err
		}
		if err := t.checkEvidence(result.Revision, nil); err != nil {
			return Result{}, err
		}
		if err := s.checkTargetResult(a, &result); err != nil {
			return Result{}, err
		}
	}
	return result, nil
}

func (s remoteSession) checkLocation(t *Thread) error {
	l := t.Location
	if t.Target.IsZero() && (t.CurrentQuote != "" || l.Reason != "") {
		return ErrAccess
	}
	if l.State == "attached" && (l.Start == nil || l.End == nil || *l.Start < 0 || *l.End <= *l.Start) {
		if s.workspace {
			return errors.New("invalid workspace thread location")
		}
		return fmt.Errorf("invalid attached location for thread %q", t.ID)
	}
	return nil
}

// ErrSnapshotInterrupted marks a temporary failure reading a workspace view,
// not a lost binding, invalid response or uncertain mutation.
var ErrSnapshotInterrupted = errors.New("workspace refresh interrupted")

func interrupted(err error) bool {
	// HTTP handshake and header timeouts implement net.Error without
	// necessarily wrapping a socket operation or a context deadline.
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network) && network.Timeout() {
		return true
	}
	var dns *net.DNSError
	var addr *net.AddrError
	if errors.As(err, &dns) && dns.IsNotFound || errors.As(err, &addr) {
		return false
	}
	// TLS alerts can also be OpErrors, but don't identify a socket network.
	var op *net.OpError
	return errors.As(err, &op) && op.Net != ""
}

// Distinguish an interrupted HTTP body from an incomplete JSON value in
// a successfully delivered response. Both can give Decode unexpected EOF.
type snapshotBody struct{ io.Reader }

func (b snapshotBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err != nil && interrupted(err) {
		return n, ErrSnapshotInterrupted
	}
	return n, err
}

// Bound the negotiated workspace snapshot before decoding. Raw source can
// expand sixfold (C0 controls). In the sidecar those controls are already
// escaped; without HTML escaping only U+2028 and U+2029 can double in size.
// An address ID appears at most seven times: message, control, state key,
// two reverse links, verification item and pending proposal's reverse link.
// Other IDs, including each stored reference to a target, occur less often.
//
// Allow 1 KiB per record for guards, locations and work structure, plus
// one escaped 512-byte preview per artifact thread (requires a message).
// Inventory entries have bounded keys and captions or 128-rune labels.
// Allow 2 MiB for 128 KiB of question quotes and their parsed fields,
// including JSON escaping, option structures and inventory metadata.
// The envelope covers the path, actor, instance and document metadata.
const workspaceDocumentLimit int64 = (6+7*2)*review.MaxSharedBytes +
	(1024+6*512/2)*review.MaxSharedRecords +
	2048*(artifact.MaxArtifacts+artifact.MaxElements) + 2<<20 + 32<<10

func (s remoteSession) requestJSON(ctx context.Context, path string, input, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	method := http.MethodGet
	var body io.Reader
	if input != nil {
		if s.token != "" && containsCredential(reflect.ValueOf(input), s.token) {
			return fmt.Errorf("%w: request contains a credential", ErrInvalid)
		}
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		if s.workspace && len(data) > 1<<20 {
			return fmt.Errorf("%w: request exceeds 1 MiB", ErrInvalid)
		}
		method, body = http.MethodPost, bytes.NewReader(data)
	}
	// Catalog queries are read-only even when posted with a filter. A
	// threads response, including a timeout after commit, is never a read.
	snapshot := s.workspace && (path == "/api/workspace" || method == http.MethodGet && path == "/api/document")
	resp, err := s.send(ctx, method, path, "application/json", body)
	if err != nil {
		if snapshot && (errors.Is(err, io.EOF) || interrupted(err)) {
			return ErrSnapshotInterrupted
		}
		return err
	}
	defer resp.Body.Close()
	if snapshot {
		switch resp.StatusCode {
		case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
			http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return ErrSnapshotInterrupted
		}
	}
	action, _ := input.(*Action)
	if resp.StatusCode == http.StatusForbidden && action != nil && (action.Managed() || action.Collaboration()) {
		// A discussion denial does not revoke access to the document.
		return ErrDenied
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s.responseError(resp)
	}
	var reader io.Reader = resp.Body
	if snapshot {
		reader = snapshotBody{reader}
	}
	var technical bool
	if path == "/api/document" {
		if versions := resp.Header.Values(TechnicalArtifactsHeader); len(versions) != 0 {
			if len(versions) != 1 || versions[0] != "1" {
				return fmt.Errorf("%w: invalid technical artifact response version", ErrAccess)
			}
			technical = true
		}
		var htmlArtifacts bool
		if versions := resp.Header.Values(HTMLArtifactsHeader); len(versions) != 0 {
			if len(versions) != 1 || versions[0] != "1" {
				return fmt.Errorf("%w: invalid HTML artifact response version", ErrAccess)
			}
			htmlArtifacts = true
		}
		if snapshot, ok := out.(*snapshotResponse); ok {
			snapshot.technical = technical
			snapshot.htmlArtifacts = htmlArtifacts
			out = &snapshot.view
		}
	}
	dst := out
	var limited io.LimitedReader
	if path == "/api/document" {
		dst = &openDocument{out: out, technical: technical}
	} else if path == "/api/threads" {
		dst = &actionResponse{out.(*Result)}
	}
	if s.workspace {
		limit := int64(320 << 20) // Mutation receipts have neither source nor work.
		catalog := path == "/api/workspace"
		switch path {
		case "/api/document":
			limit = workspaceDocumentLimit
		case "/api/workspace":
			limit = 16 << 20
		}
		if resp.ContentLength > limit {
			return errors.New("workspace response too large")
		}
		limited = io.LimitedReader{R: reader, N: limit + 1}
		reader = &limited
		dst = &workspaceResponse{out: out, catalog: catalog, legacySource: path == "/api/document" && !technical}
	}
	dec := json.NewDecoder(reader)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, ErrSnapshotInterrupted) {
			return ErrSnapshotInterrupted
		}
		// Decoding errors (notably timestamps) can include response data.
		return errors.New("invalid session response")
	}
	if _, err := dec.Token(); err != io.EOF || s.workspace && limited.N == 0 {
		if errors.Is(err, ErrSnapshotInterrupted) {
			return ErrSnapshotInterrupted
		}
		return errors.New("unexpected data after session response")
	}
	if err := ctx.Err(); err != nil {
		if snapshot && errors.Is(err, context.DeadlineExceeded) {
			return ErrSnapshotInterrupted
		}
		return err
	}
	if !s.currentCredentials() {
		return ErrAccess
	}
	if s.token != "" && containsCredential(reflect.ValueOf(out), s.token) {
		return fmt.Errorf("%w: unsafe session response", ErrAccess)
	}
	return nil
}

// Inspect the decoded strings, not the wire bytes: the peer can JSON-escape
// any part of a reflected bearer token. Session records are typed trees of
// structs, slices, evidence maps and pointers; skip private time.Location state.
func containsCredential(v reflect.Value, token string) bool {
	switch v.Kind() {
	case reflect.String:
		return strings.Contains(v.String(), token)
	case reflect.Pointer, reflect.Interface:
		return containsCredential(v.Elem(), token)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanInterface() && containsCredential(f, token) {
				return true
			}
		}
	case reflect.Map:
		for iter := v.MapRange(); iter.Next(); {
			if containsCredential(iter.Key(), token) || containsCredential(iter.Value(), token) {
				return true
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			if containsCredential(v.Index(i), token) {
				return true
			}
		}
	}
	return false
}

// Keep the listener's diagnostic for ordinary URL clients while letting a
// client with a known presentation distinguish a lost binding from a gap.
type unavailableDocument string

func (e unavailableDocument) Error() string { return string(e) }
func (unavailableDocument) Unwrap() error   { return ErrDocumentUnavailable }

func (s remoteSession) responseError(resp *http.Response) error {
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("%w: session redirects are not allowed", ErrAccess)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: authentication required; check DOCT_ORIGIN and DOCT_TOKEN", ErrAccess)
	case s.workspace && resp.StatusCode == http.StatusForbidden:
		return ErrDenied
	case s.workspace && resp.StatusCode == http.StatusNotFound:
		return ErrDocumentUnavailable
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
	// A forbidden write alone doesn't imply loss of read access.
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden && resp.Request.Method == http.MethodGet {
		return unavailableDocument(problem.Error)
	}
	if resp.StatusCode == http.StatusConflict {
		if problem.Error == ErrStale.Error() {
			return ErrStale
		}
		return fmt.Errorf("%w: %s", ErrStale, strings.TrimPrefix(problem.Error, ErrStale.Error()+": "))
	}
	return errors.New(problem.Error)
}
