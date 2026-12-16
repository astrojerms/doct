package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

// Serialize single-file observations with presence checks. Use the observed
// identity itself: reopening the sidecar could miss a replacement and restore.
func (s *site) observeReview(started time.Time, id string, err error) {
	s.roomMu.Lock()
	defer s.roomMu.Unlock()
	s.presence.observe(started, id, err)
}

// Caller holds roomMu. Only an observed binding, never a request field,
// determines which leases are no longer valid.
func (s *site) observeRoom() (string, error) {
	id, err := s.roomIdentity.PresenceID(s.path)
	s.presence.observe(time.Now(), id, err)
	return id, err
}

// A failed binding ends consent even if the same files are later restored.
// Exclude publication races and failures specific to the caller's login.
func (b binding) lostBinding(started time.Time, err error) {
	if err != nil && !errors.Is(err, review.ErrBusy) && b.user.authorized() {
		b.site.presence.lose(started, b.store.DocumentID())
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
		identity, ok := s.boundRooms.Load(id)
		if !ok {
			identity, _ = s.boundRooms.LoadOrStore(id, &review.PresenceIdentity{})
		}
		started := time.Now()
		err = identity.(*review.PresenceIdentity).CheckPresence(b.store, p.authorized)
		b.lostBinding(started, err)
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
