package server

import (
	"context"
	"crypto/ecdh"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/markdown"
	registry "github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type presentation struct {
	store      *review.Store
	meta       session.Presentation
	activity   *registry.Activity
	privateKey *ecdh.PrivateKey
}

// https://fetch.spec.whatwg.org/#port-blocking lists the HTTP ports that
// browsers must refuse, even when the TCP listener itself works.
func checkBrowserPort(port int) error {
	switch port {
	case 0, 1, 7, 9, 11, 13, 15, 17, 19, 20, 21, 22, 23, 25, 37, 42, 43, 53,
		69, 77, 79, 87, 95, 101, 102, 103, 104, 109, 110, 111, 113, 115, 117,
		119, 123, 135, 137, 139, 143, 161, 179, 389, 427, 465, 512, 513, 514,
		515, 526, 530, 531, 532, 540, 548, 554, 556, 563, 587, 601, 636, 989,
		990, 993, 995, 1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061,
		6000, 6566, 6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080:
		return fmt.Errorf("unsupported presentation port %d: browsers block HTTP on this port", port)
	}
	return nil
}

// ServePresentation borrows a foreground lease and optional activity monitor.
// Activate only after binding succeeds, and announce that exact snapshot
// before admitting any requests.
func ServePresentation(ctx context.Context, lease *registry.Lease, config PresentationConfig, activity *registry.Activity, ready func(url, revision, instance string) error) error {
	if !review.ValidReviewID(lease.ReviewID) {
		return errors.New("invalid presentation ID")
	}
	host, bind, err := config.endpoint()
	if err != nil {
		return err
	}
	if bind.Port != 0 {
		if err := checkBrowserPort(bind.Port); err != nil {
			return err
		}
	}
	var auth *access
	var secure *tls.Config
	scheme := "http://"
	if config.Protected() {
		auth, err = readPresentationAccess(config.Access, lease.OpenPrivate, host, lease.Title, lease.Author, lease.Path, lease.DocumentID, lease.ReviewID)
		if err != nil {
			return err
		}
		pair, err := config.privateKeyPair(lease.OpenPrivate)
		secure, err = tlsForHost(host, pair, err)
		if err != nil {
			return err
		}
		scheme = "https://"
	}
	ln, err := net.ListenTCP("tcp", bind)
	if err != nil {
		return err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if err := checkBrowserPort(port); err != nil {
		return err
	}
	s := newHandler("", net.JoinHostPort(host, strconv.Itoa(port)))
	s.images = lease.Images
	meta := session.Presentation{ReviewID: lease.ReviewID, Title: lease.Title, Author: lease.Author}
	s.presentation, err = newPresentation(lease.Store, meta)
	if err != nil {
		return err
	}
	if activity != nil {
		if err := activity.Check(); err != nil {
			return err
		}
		s.presentation.activity = activity
	}
	if auth != nil {
		if err := s.protect(auth, lease.DocumentID); err != nil {
			return err
		}
		if !auth.policy.unchanged() {
			return errors.New("access file changed during startup")
		}
	}
	revision, err := lease.Activate(ctx)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Advertise the explicit port even for the scheme's default. Browsers
	// still use the canonical origin without it for same-origin requests.
	if err := ready(scheme+s.host, revision, s.instance); err != nil {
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
	}), secure)
	var watcher sync.WaitGroup
	if activity != nil {
		watcher.Go(func() {
			activity.Watch(ctx, lease, s.instance, func() { s.feed.notify(ctx, false) })
		})
	}
	err = run(ctx, srv, ln, nil)
	cancel()
	watcher.Wait()
	users.Lock()
	users.Unlock()
	return err
}

func (p *presentation) readSubmission(w http.ResponseWriter, r *http.Request, req *review.Submission) bool {
	if types := r.Header.Values("Content-Type"); len(types) != 1 || types[0] != "application/octet-stream" {
		return readJSON(w, r, req, review.CheckSubmissionField)
	}
	wire, ok := readBody(w, r, maxRequest+envelopeOverhead)
	if !ok {
		return false
	}
	data, err := p.openSubmission(wire)
	if err != nil {
		// We cannot check an earlier delivery without the exact operation.
		fail(w, http.StatusConflict, "cannot open submission for this session")
		return false
	}
	return decodeJSON(w, data, req, review.CheckSubmissionField)
}

func (p *principal) permitsSubmission(finish bool) bool {
	return p.actor == nil || !p.actor.Agent && p.actor.Role == "commenter" && (!finish || p.reviewFinish)
}

func (b binding) submit(w http.ResponseWriter, r *http.Request) {
	p := b.user
	if !p.permitsSubmission(false) {
		fail(w, http.StatusForbidden, "not permitted to submit a review")
		return
	}
	var req review.Submission
	if !b.site.presentation.readSubmission(w, r, &req) {
		return
	}
	if !p.permitsSubmission(req.Finish) {
		fail(w, http.StatusForbidden, "not permitted to finish this review")
		return
	}
	if p.actor != nil {
		if req.Author != "" && req.Author != p.actor.Name {
			fail(w, http.StatusForbidden, "review author must match the signed-in reviewer")
			return
		}
		req.Author = p.actor.Name
	}
	if req.Instance == "" || req.ReviewID == "" || req.DocumentID == "" || req.Revision == "" {
		fail(w, http.StatusBadRequest, "review_id, document_id, instance and revision are required")
		return
	}
	if req.Instance != p.instance || req.ReviewID != b.site.presentation.meta.ReviewID || req.DocumentID != b.store.DocumentID() {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}

	// The live instance and review ID above are immutable. Recheck the actual
	// sidecar and authority under lock, even for a replay of a prior receipt.
	check := func(id string) error {
		if !p.active() || !p.permitsSubmission(req.Finish) || id != p.documentID {
			return review.ErrDenied
		}
		return r.Context().Err()
	}
	var receipt review.Receipt
	var checked, replay bool
	store := b.store.WithBindingLoss(b.site.presence.lose)
	err := store.UpdateWithAssets(check, b.site.images, func(doc *review.Source, f *review.File) (bool, error) {
		// The persisted preamble marker carries no heading evidence. Only a
		// new Markdown opener needs an outline.
		markdownSource := markdown.IsDocument(doc.Path)
		var sections []insight.Section
		var scanned bool
		section := func(start int) (string, int) {
			if !markdownSource {
				return "preamble", 0
			}
			if !scanned {
				sections, scanned = insight.Outline(string(doc.Markdown)), true
			}
			i := sort.Search(len(sections), func(i int) bool { return sections[i].Start > start })
			if i == 0 {
				return "preamble", 0
			}
			return sections[i-1].ID, sections[i-1].Start
		}
		var publish bool
		var err error
		receipt, publish, err = f.SubmitAsWithSource(doc, req, section, p.reviewerID)
		// Shape validation precedes reconciliation. Only a valid request
		// under this binding can rule out an earlier identical operation.
		checked = !errors.Is(err, review.ErrInvalidSubmission) || req.Validate() == nil
		replay = err == nil && !publish
		return publish, err
	})
	switch {
	case !p.authorized():
		unauthorized(w)
		return
	case err == nil:
		// Don't turn failure to confirm a committed write into a definitive
		// rejection. A retry must keep the original request and submission ID.
		if err := b.check(); err != nil {
			if !p.authorized() {
				unauthorized(w)
			} else if errors.Is(err, review.ErrBusy) {
				fail(w, http.StatusServiceUnavailable, "document busy")
			} else {
				fail(w, http.StatusInternalServerError, "cannot confirm submission")
			}
			return
		}
		writeJSON(w, http.StatusOK, receipt)
		return
	case replay, errors.Is(err, review.ErrPublicationUncertain):
		// Neither inconsistent delivery evidence nor a failed final recheck
		// can rule out publication of the original operation.
		fail(w, http.StatusInternalServerError, "cannot confirm submission")
		return
	}

	// A retry can unlock its draft only if we checked the exact operation
	// under lock and neither the previous attempt nor this one committed.
	reject := func(status int, message string) {
		if !checked {
			fail(w, status, message)
			return
		}
		writeJSON(w, status, struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}{message, session.SubmissionRejectedCode})
	}
	switch {
	case errors.Is(err, review.ErrDenied), errors.Is(err, os.ErrPermission):
		reject(http.StatusForbidden, "not permitted to submit a review")
	case errors.Is(err, review.ErrInvalidSubmission):
		reject(http.StatusBadRequest, "invalid review or selection")
	case errors.Is(err, review.ErrReviewCapacity):
		reject(http.StatusBadRequest, review.ErrReviewCapacity.Error())
	case errors.Is(err, review.ErrSubmissionConflict), errors.Is(err, review.ErrRevisionChanged):
		reject(http.StatusConflict, "stale revision or discussion, submission conflict or finished review")
	case errors.Is(err, review.ErrBusy), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		reject(http.StatusServiceUnavailable, "document busy")
	case checked:
		reject(http.StatusInternalServerError, "cannot update review")
	default:
		b.writeFailed(w, err)
	}
}
