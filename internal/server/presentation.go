package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type presentation struct {
	store *review.Store
	meta  session.Presentation
}

// ServePresentation borrows one leased store for the lifetime of a foreground
// loopback server. Activate it after binding but before admitting any requests.
func ServePresentation(ctx context.Context, store *review.Store, meta session.Presentation, addr string, ready func(url, revision string) error) error {
	if !review.ValidReviewID(meta.ReviewID) {
		return errors.New("invalid presentation ID")
	}
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	host, bind, err := endpoint(addr, false)
	if err != nil {
		return err
	}
	ln, err := net.ListenTCP("tcp", bind)
	if err != nil {
		return err
	}
	defer ln.Close()
	doc, _, err := store.Read(nil)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s := newHandler("", net.JoinHostPort(host, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)))
	s.presentation = &presentation{store, meta}
	// Advertise the explicit port even for :80. Browsers still use the
	// canonical origin without the default port for same-origin requests.
	if err := ready("http://"+s.host, doc.Revision()); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil // The host may have replayed a previously recorded finish.
	}

	// Closing connections on a shutdown timeout doesn't join their handlers.
	// Cancel outstanding lock waits and exclude late dispatches before the
	// caller can release the lease, even on an unexpected Serve failure.
	ctx, cancel := context.WithCancel(ctx)
	var users sync.RWMutex
	srv := httpServer(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		users.RLock()
		defer users.RUnlock()
		if ctx.Err() != nil {
			panic(http.ErrAbortHandler)
		}
		s.ServeHTTP(w, r)
	}), nil)
	err = run(ctx, srv, ln, nil)
	cancel()
	users.Lock()
	users.Unlock()
	return err
}

func (b binding) submit(w http.ResponseWriter, r *http.Request) {
	var req review.Submission
	checkFields := func(field string, value any) error {
		// Start zero is a valid selection, but must be explicitly supplied.
		if field == "comments" && !value.(map[string]bool)["start"] {
			return review.ErrInvalidSubmission
		}
		return nil
	}
	if !readJSON(w, r, &req, checkFields) {
		return
	}
	if req.Instance == "" || req.ReviewID == "" || req.DocumentID == "" || req.Revision == "" {
		fail(w, http.StatusBadRequest, "review_id, document_id, instance and revision are required")
		return
	}
	if req.Instance != b.user.instance || req.ReviewID != b.site.presentation.meta.ReviewID || req.DocumentID != b.store.DocumentID() {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}

	// The live instance and review ID above are immutable. Recheck the actual
	// sidecar and authority under lock, even for a replay of a prior receipt.
	check := func(id string) error {
		if !b.user.active() || id != b.user.documentID {
			return review.ErrDenied
		}
		return r.Context().Err()
	}
	var receipt review.Receipt
	var publish bool
	err := b.store.UpdateChecked(check, func(doc document.Snapshot, f *review.File) (bool, error) {
		// No outline work for a replay, finish, note alone or rejected batch.
		var sections []insight.Section
		section := func(start int) (string, int) {
			if sections == nil {
				sections = insight.Outline(string(doc.Markdown))
			}
			i := sort.Search(len(sections), func(i int) bool { return sections[i].Start > start })
			if i == 0 {
				return "preamble", 0
			}
			return sections[i-1].ID, sections[i-1].Start
		}
		var err error
		receipt, publish, err = f.Submit(doc, req, section)
		return publish, err
	})
	switch {
	case err == nil:
		// Don't turn failure to confirm a committed write into a definitive
		// rejection. A retry must keep the original request and submission ID.
		if err := b.check(); err != nil {
			if errors.Is(err, review.ErrBusy) {
				fail(w, http.StatusServiceUnavailable, "document busy")
			} else {
				fail(w, http.StatusInternalServerError, "cannot confirm submission")
			}
			return
		}
		writeJSON(w, http.StatusOK, receipt)
	case errors.Is(err, review.ErrInvalidSubmission):
		fail(w, http.StatusBadRequest, "invalid review or selection")
	case errors.Is(err, review.ErrReviewCapacity):
		fail(w, http.StatusBadRequest, review.ErrReviewCapacity.Error())
	case errors.Is(err, review.ErrSubmissionConflict), publish && errors.Is(err, review.ErrRevisionChanged):
		fail(w, http.StatusConflict, session.SubmissionConflictMessage)
	case errors.Is(err, review.ErrDenied), receipt.SubmissionID == "" && errors.Is(err, os.ErrPermission):
		fail(w, http.StatusForbidden, "not permitted to submit a review")
	case receipt.SubmissionID != "":
		// A directory sync or final identity check can fail after rename.
		// A failed check on a replay must not repudiate the prior receipt.
		fail(w, http.StatusInternalServerError, "cannot confirm submission")
	default:
		b.writeFailed(w, err)
	}
}
