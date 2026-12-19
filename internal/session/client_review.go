package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

// ErrSubmissionUncertain means publication cannot be ruled out. Keep the
// original request intact; only an explicit, identical retry can reconcile it.
var ErrSubmissionUncertain = errors.New("review submission unconfirmed")

// SubmissionRejectedCode is sent only after checking for an earlier delivery
// under lock and ruling out publication by the current attempt.
const SubmissionRejectedCode = "submission_rejected"

var (
	ErrSubmissionRejected      = errors.New("review submission rejected")
	ErrPresentationUnavailable = errors.New("presentation unavailable")
)

// SubmitReview checks the live recipient and submits only on that connection.
// Keep the cursor floor and reviewed request from before the first attempt.
// After a deliberate resume the caller changes only the listener instance.
// A retry stays uncertain unless the server confirms or rules out delivery.
func SubmitReview(ctx context.Context, target string, req review.Submission, floor int, retry bool) (review.Receipt, error) {
	send, err := PrepareReview(ctx, target, req, floor, retry)
	if err != nil {
		return review.Receipt{}, err
	}
	return send(nil)
}

// PrepareReview checks the exact wire body without contacting the listener.
// A client can checkpoint the intent before invoking send, then use beforePost
// to renew that generation after preflight, immediately before transmission.
// Keep the request unchanged until send returns.
func PrepareReview(ctx context.Context, target string, req review.Submission, floor int, retry bool) (func(beforePost func() error) (review.Receipt, error), error) {
	data, err := encodeReview(ctx, req, floor)
	if err != nil {
		return nil, attemptError(err, retry)
	}
	return func(beforePost func() error) (review.Receipt, error) {
		receipt, err := submitReview(ctx, target, req, data, floor, retry, beforePost)
		return receipt, attemptError(err, retry)
	}, nil
}

func attemptError(err error, retry bool) error {
	if retry && err != nil && !errors.Is(err, ErrSubmissionRejected) && !errors.Is(err, ErrSubmissionUncertain) {
		return errors.Join(err, ErrSubmissionUncertain)
	}
	return err
}

func encodeReview(ctx context.Context, req review.Submission, floor int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if floor < 0 || floor > review.MaxSharedRecords {
		return nil, fmt.Errorf("%w: invalid review cursor", ErrInvalid)
	}
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	// Bound the work of Marshal even for a queue of 100 large selections.
	// Raw text is only a lower bound: JSON escaping and metadata count too.
	const limit = 1 << 20
	size := len(req.Note) + len(req.DocumentID) + len(req.Instance) + len(req.Revision)
	for i := range req.Comments {
		c := &req.Comments[i]
		size += len(c.Body) + len(c.Quote) + len(c.Target.Image.Path)
	}
	for i := range req.Replies {
		r := &req.Replies[i]
		size += len(r.Body) + len(r.ThreadID) + len(r.Guard)
	}
	if size <= limit {
		data, err := json.Marshal(req)
		if err != nil || len(data) <= limit {
			return data, err
		}
	}
	return nil, fmt.Errorf("%w: review exceeds 1 MiB", ErrInvalid)
}

func submitReview(ctx context.Context, target string, req review.Submission, data []byte, floor int, retry bool, beforePost func() error) (review.Receipt, error) {
	if err := ctx.Err(); err != nil {
		return review.Receipt{}, err
	}
	s, err := remoteFor(target)
	if err != nil || !s.presentationTarget() {
		return review.Receipt{}, fmt.Errorf("%w: expected an open loopback presentation URL", ErrAccess)
	}
	// An isolated pool with exactly one dial permits HTTP/1 keep-alive but
	// cannot reconnect to a replacement listener, even on a silent close.
	closed := errors.New("presentation connection closed before submission")
	var dialed atomic.Bool
	s.reviewTransport = &http.Transport{DialContext: func(_ context.Context, network, addr string) (net.Conn, error) {
		if dialed.Swap(true) {
			return nil, closed
		}
		d := net.Dialer{Timeout: requestTimeout}
		return d.DialContext(ctx, network, addr)
	}}
	defer s.reviewTransport.CloseIdleConnections()
	v, index, err := s.readSnapshot(ctx)
	if err != nil {
		return review.Receipt{}, err
	}
	if v.Presentation == nil || v.Actor != nil || v.Presentation.ReviewID != req.ReviewID ||
		v.DocumentID != req.DocumentID || v.Instance != req.Instance {
		return review.Receipt{}, ErrAccess
	}
	if v.Presentation.Cursor < floor {
		return review.Receipt{}, fmt.Errorf("%w: review history moved backwards", ErrStale)
	}
	// A committed send changes its own reply guards. Reconciliation must
	// use the original evidence even after later edits, withdrawal or finish.
	if !retry {
		if v.Revision != req.Revision || v.Presentation.Finished {
			return review.Receipt{}, fmt.Errorf("Review changed: %w", ErrStale)
		}
		for i := range req.Comments {
			item := &req.Comments[i]
			if item.Start > len(v.Markdown) || !strings.HasPrefix(v.Markdown[item.Start:], item.Quote) {
				return review.Receipt{}, fmt.Errorf("%w: passage changed", ErrStale)
			}
			if item.Answer != nil && v.QuestionInventory().ValidateAnswer(item.Start, item.Quote, item.Answer) != nil {
				return review.Receipt{}, fmt.Errorf("%w: question changed or unavailable", ErrStale)
			}
			if item.Target.IsZero() {
				continue
			}
			if index == nil {
				return review.Receipt{}, ErrStale
			}
			loc := index.Locate(item.Target)
			if loc.State != "attached" || *loc.Start != item.Start || *loc.End != item.Start+len(item.Quote) {
				return review.Receipt{}, fmt.Errorf("%w: artifact selection changed", ErrStale)
			}
		}
		if len(req.Replies) != 0 && !validReplyTargets(&v, req.Replies) {
			return review.Receipt{}, fmt.Errorf("%w: discussion changed; inspect replies again", ErrStale)
		}
	}
	if err := ctx.Err(); err != nil {
		return review.Receipt{}, err
	}
	if beforePost != nil {
		if err := beforePost(); err != nil {
			return review.Receipt{}, err
		}
	}
	postCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := s.send(postCtx, http.MethodPost, "/api/review", "application/json", bytes.NewReader(data))
	if err != nil {
		if errors.Is(err, closed) || errors.Is(err, ErrAccess) {
			return review.Receipt{}, err
		}
		if postCtx.Err() != nil {
			return review.Receipt{}, fmt.Errorf("%w: %w", ErrSubmissionUncertain, postCtx.Err())
		}
		return review.Receipt{}, ErrSubmissionUncertain
	}
	defer resp.Body.Close()
	var receipt review.Receipt
	if resp.StatusCode != http.StatusOK {
		err = submissionError(resp)
	} else if !readSubmissionResponse(resp, &receipt, func(field string, value any) error {
		// An omitted finish flag must not confirm an ordinary send.
		if field == "" && !value.(map[string]bool)["finish"] {
			return ErrSubmissionUncertain
		}
		return nil
	}) || !matchesSubmission(receipt, req, floor) {
		err = fmt.Errorf("%w: invalid review receipt", ErrSubmissionUncertain)
	}
	if !s.currentCredentials() {
		return review.Receipt{}, errors.Join(ErrAccess, ErrSubmissionUncertain)
	}
	if postCtx.Err() != nil {
		return review.Receipt{}, fmt.Errorf("%w: %w", ErrSubmissionUncertain, postCtx.Err())
	}
	if err != nil {
		return review.Receipt{}, err
	}
	return receipt, nil
}

// Index just the requested discussions. Multiple replies to one thread
// must all name its single, visible, pre-submission guard.
func validReplyTargets(v *View, replies []review.DraftReply) bool {
	guards := make(map[string]string, len(replies))
	for i := range replies {
		guards[replies[i].ThreadID] = ""
	}
	for i := range v.Threads {
		t := &v.Threads[i]
		guard, wanted := guards[t.ID]
		if !wanted {
			continue
		}
		if guard != "" || t.Hidden() || t.Status != "open" || len(t.Controls) == 0 ||
			t.Controls[0].ID != t.ID || t.Controls[0].Guard == "" || t.Location.State != "attached" {
			return false
		}
		// readSnapshot already validated attached offsets and typed
		// placements against this listener's inventory and image grants.
		if t.Target.IsZero() && (*t.Location.End > len(v.Markdown) ||
			v.Markdown[*t.Location.Start:*t.Location.End] != t.Anchor.Quote) {
			return false
		}
		guards[t.ID] = t.Controls[0].Guard
	}
	for i := range replies {
		if guards[replies[i].ThreadID] != replies[i].Guard {
			return false
		}
	}
	return true
}

func matchesSubmission(r review.Receipt, req review.Submission, floor int) bool {
	if r.ReviewID != req.ReviewID || r.DocumentID != req.DocumentID || r.Instance != req.Instance ||
		r.Revision != req.Revision || r.SubmissionID != req.SubmissionID || r.Finish != req.Finish ||
		r.Cursor <= floor || r.Cursor > review.MaxSharedRecords || r.ThreadIDs == nil || len(r.ThreadIDs) != len(req.Comments) ||
		len(r.ReplyIDs) != len(req.Replies) || len(req.Replies) == 0 && r.ReplyIDs != nil {
		return false
	}
	// Both lists contain new IDs in the same document namespace. A reply
	// receipt must not substitute the ID of its existing parent thread.
	seen := make(map[string]bool, len(r.ThreadIDs)+2*len(r.ReplyIDs))
	for i := range req.Replies {
		seen[req.Replies[i].ThreadID] = true
	}
	for _, ids := range [][]string{r.ThreadIDs, r.ReplyIDs} {
		for _, id := range ids {
			if !validDisplay(id, 256) || id == r.DocumentID || id == r.ReviewID || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}

func readSubmissionResponse(resp *http.Response, dst any, check func(string, any) error) bool {
	const limit = 64 << 10
	media, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(resp.Header.Values("Content-Type")) != 1 ||
		params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") || resp.ContentLength > limit {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	return err == nil && len(data) <= limit && strictjson.Decode(data, dst, check) == nil
}

func submissionError(resp *http.Response) error {
	// Do not forward arbitrary response text, even on loopback. A server
	// failure can follow publication (for example a lost authorization).
	var err error
	switch resp.StatusCode {
	case http.StatusBadRequest:
		err = fmt.Errorf("%w: check the selection, review text and size", ErrInvalid)
	case http.StatusUnauthorized:
		return fmt.Errorf("HTTP 401: %w", ErrAccess)
	case http.StatusForbidden:
		err = ErrDenied
	case http.StatusNotFound:
		// A missing source can reappear under the original binding.
		return fmt.Errorf("HTTP 404: %w", ErrPresentationUnavailable)
	case http.StatusConflict:
		err = fmt.Errorf("%w or discussion, submission conflict or finished review", ErrStale)
	case http.StatusServiceUnavailable:
		err = errors.New("server busy")
	case http.StatusInternalServerError:
		err = errors.New("write failed")
	default:
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, ErrSubmissionUncertain)
	}
	var problem struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if readSubmissionResponse(resp, &problem, nil) && problem.Code == SubmissionRejectedCode && strings.TrimSpace(problem.Error) != "" {
		return fmt.Errorf("HTTP %d: %w: %w", resp.StatusCode, ErrSubmissionRejected, err)
	}
	if resp.StatusCode == http.StatusConflict {
		return fmt.Errorf("HTTP 409: %w: %w or session changed", ErrAccess, ErrStale)
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("HTTP %d: %w: %w", resp.StatusCode, err, ErrSubmissionUncertain)
	}
	return fmt.Errorf("HTTP %d: %w", resp.StatusCode, err)
}
