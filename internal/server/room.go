package server

import (
	"errors"
	"net/http"

	"github.com/astrojerms/doct/internal/review"
)

// A single-file listener can acquire a review ID without restarting. Never
// transfer consent across that boundary, even if the old sidecar returns.
// A delayed snapshot must not evict a newer join: confirm the change under
// the same lock as a presence operation, only when the observed ID differs.
func (b binding) observeReview(id string) {
	s := b.site
	if b.store != nil || !s.presence.mismatch(id) {
		return
	}
	s.roomMu.Lock()
	defer s.roomMu.Unlock()
	if b.user.active() {
		s.observeRoom()
	}
}

// Caller holds roomMu. Only an observed binding, never a request field,
// determines which leases are no longer valid.
func (s *site) observeRoom() (string, error) {
	id, err := review.PresenceID(s.path)
	if err == nil {
		s.presence.retain(id)
	} else if !errors.Is(err, review.ErrBusy) {
		s.presence.invalidate("")
	}
	return id, err
}

// A failed binding ends consent even if the same files are later restored.
// Exclude publication races and failures specific to the caller's login.
func (b binding) lostBinding(err error) {
	if err != nil && !errors.Is(err, review.ErrBusy) && b.user.authorized() {
		b.site.presence.invalidate(b.store.DocumentID())
	}
}

// Reauthorize after decoding the request and after filesystem access. A lost
// login must not revoke other people's participation in the same review.
func (b binding) checkPresence(w http.ResponseWriter, expected string) bool {
	s, p := b.site, b.user
	var id string
	var err error
	if b.store != nil {
		id = b.store.DocumentID()
		err = b.store.CheckPresence(p.authorized)
		b.lostBinding(err)
	} else {
		if !p.active() {
			s.unavailable(w, p, review.ErrDenied)
			return false
		}
		id, err = s.observeRoom()
	}
	if err != nil || !p.active() {
		s.unavailable(w, p, err)
		return false
	}
	if id != expected {
		fail(w, http.StatusConflict, "document changed: reload the document")
		return false
	}
	return true
}
