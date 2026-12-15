package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

// ErrSubmissionUncertain means publication cannot be ruled out. Keep the
// original request intact; only an explicit, identical retry can reconcile it.
var ErrSubmissionUncertain = errors.New("review submission unconfirmed")

// SubmissionConflictMessage distinguishes a checked conflict from a different
// server or presentation answering a retry at the same address.
const SubmissionConflictMessage = "stale revision, submission conflict or finished review"

// SubmitReview makes one exchange, never fetching or replacing a precondition.
// A failure without ErrSubmissionUncertain rules out publication by this
// attempt only; it is not an acknowledgement of any earlier attempt.
func SubmitReview(ctx context.Context, target string, req review.Submission) (review.Receipt, error) {
	if err := ctx.Err(); err != nil {
		return review.Receipt{}, err
	}
	s, err := remoteFor(target)
	if err != nil || !s.presentationTarget() {
		return review.Receipt{}, fmt.Errorf("%w: expected an open loopback presentation URL", ErrAccess)
	}
	if err := req.Validate(); err != nil {
		return review.Receipt{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	data, err := json.Marshal(req)
	if err != nil {
		return review.Receipt{}, err
	}
	if len(data) > 1<<20 {
		return review.Receipt{}, fmt.Errorf("%w: review exceeds 1 MiB", ErrInvalid)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := s.send(ctx, http.MethodPost, "/api/review", "application/json", bytes.NewReader(data))
	if err != nil {
		if ctx.Err() != nil {
			return review.Receipt{}, fmt.Errorf("%w: %w", ErrSubmissionUncertain, ctx.Err())
		}
		return review.Receipt{}, ErrSubmissionUncertain
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return review.Receipt{}, submissionError(resp)
	}
	var receipt review.Receipt
	if !readSubmissionResponse(resp, &receipt, func(field string, value any) error {
		// An omitted finish flag must not confirm an ordinary send.
		if field == "" && !value.(map[string]bool)["finish"] {
			return ErrSubmissionUncertain
		}
		return nil
	}) || !matchesSubmission(receipt, req) {
		return review.Receipt{}, fmt.Errorf("%w: invalid review receipt", ErrSubmissionUncertain)
	}
	return receipt, nil
}

func matchesSubmission(r review.Receipt, req review.Submission) bool {
	if r.ReviewID != req.ReviewID || r.DocumentID != req.DocumentID || r.Instance != req.Instance ||
		r.Revision != req.Revision || r.SubmissionID != req.SubmissionID || r.Finish != req.Finish ||
		r.Cursor < 1 || r.Cursor > review.MaxSharedRecords || r.ThreadIDs == nil || len(r.ThreadIDs) != len(req.Comments) {
		return false
	}
	seen := make(map[string]bool, len(r.ThreadIDs))
	for _, id := range r.ThreadIDs {
		if !validDisplay(id, 256) || id == r.DocumentID || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func readSubmissionResponse(resp *http.Response, dst any, check func(string, any) error) bool {
	const limit = 64 << 10
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || resp.ContentLength > limit {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	return err == nil && len(data) <= limit && strictjson.Decode(data, dst, check) == nil
}

func submissionError(resp *http.Response) error {
	// Do not forward arbitrary response text, even on loopback. A server
	// failure can follow publication (for example a lost authorization).
	switch resp.StatusCode {
	case http.StatusBadRequest:
		return fmt.Errorf("HTTP 400: %w: check the selection, review text and size", ErrInvalid)
	case http.StatusUnauthorized:
		return fmt.Errorf("HTTP 401: %w", ErrAccess)
	case http.StatusForbidden:
		return fmt.Errorf("HTTP 403: %w", ErrDenied)
	case http.StatusNotFound:
		return fmt.Errorf("HTTP 404: %w: presentation unavailable", ErrAccess)
	case http.StatusConflict:
		var problem struct {
			Error string `json:"error"`
		}
		if readSubmissionResponse(resp, &problem, nil) && problem.Error == SubmissionConflictMessage {
			return fmt.Errorf("HTTP 409: %w, submission conflict or finished review", ErrStale)
		}
		return fmt.Errorf("HTTP 409: %w: %w or session changed", ErrAccess, ErrStale)
	case http.StatusServiceUnavailable:
		return fmt.Errorf("HTTP 503: server busy: %w", ErrSubmissionUncertain)
	case http.StatusInternalServerError:
		return fmt.Errorf("HTTP 500: write failed: %w", ErrSubmissionUncertain)
	default:
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, ErrSubmissionUncertain)
	}
}
