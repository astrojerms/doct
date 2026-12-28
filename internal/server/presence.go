package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// The listener owns the roster. Only a checked document can create a room;
// workspace capacity and membership are independent for each approved ID.
type presenceRoster struct {
	mu    sync.Mutex
	rooms map[string]*presenceRoom
}

type presenceRoom struct {
	members map[string]presenceLease // private lease -> one client, not one account
	timer   *time.Timer
}

type presenceLease struct {
	name, instance string
	joined, until  time.Time
	revoked        <-chan struct{}
}

// Even a room with no further requests must forget the display names. One
// timer per room suffices; a read always enforces the exact deadlines itself.
func (r *presenceRoster) newRoom(id string) *presenceRoom {
	if r.rooms == nil {
		r.rooms = make(map[string]*presenceRoom)
	}
	room := &presenceRoom{members: make(map[string]presenceLease)}
	r.rooms[id] = room
	room.timer = time.AfterFunc(session.PresenceTTL, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.rooms[id] != room {
			return
		}
		next := room.prune(session.PresenceNow())
		if next == 0 {
			delete(r.rooms, id)
		} else {
			room.timer.Reset(next)
		}
	})
	return room
}

func (room *presenceRoom) prune(now session.PresenceTime) time.Duration {
	var next time.Duration
	for key, member := range room.members {
		select {
		case <-member.revoked:
			delete(room.members, key)
			continue
		default:
		}
		if left := now.Remaining(member.until); left <= 0 {
			delete(room.members, key)
		} else if next == 0 || left < next {
			next = left
		}
	}
	return next
}

func (r *presenceRoster) drop(id string) {
	r.rooms[id].timer.Stop()
	delete(r.rooms, id)
}

func (r *presenceRoster) invalidate() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key := range r.rooms {
		r.drop(key)
	}
}

// A delayed check may arrive after restoration and another explicit join.
// Retire only leases that preceded the check, even in a reused room. A
// refresh does not confer new consent. Caller holds r.mu.
func (r *presenceRoster) retire(started time.Time, id string, room *presenceRoom) {
	for key, lease := range room.members {
		if !lease.joined.After(started) {
			delete(room.members, key)
		}
	}
	if len(room.members) == 0 {
		r.drop(id)
	}
}

// A workspace or presentation has one fixed binding per configured ID.
func (r *presenceRoster) lose(started time.Time, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if room := r.rooms[id]; room != nil {
		r.retire(started, id, room)
	}
}

// Single-file rooms include the empty ID before initialization. An actual
// read failure is distinct from both a missing sidecar and a busy publication.
// A slow read must not evict a room subsequently joined for a different ID.
func (r *presenceRoster) observe(started time.Time, id string, err error) {
	if errors.Is(err, review.ErrBusy) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, room := range r.rooms {
		if err != nil || key != id {
			r.retire(started, key, room)
		}
	}
}

func (r *presenceRoster) contact(p *principal, q session.PresenceRequest) (session.PresenceResult, int) {
	var result session.PresenceResult
	// Serialize with logout, login replacement and policy invalidation. No
	// file access, JSON encoding or network I/O under either mutex.
	if p.access != nil {
		p.access.mu.Lock()
		defer p.access.mu.Unlock()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.access != nil && (p.access.revoked || !p.live()) {
		return result, http.StatusUnauthorized
	}
	id := *q.DocumentID
	sample := session.PresenceNow()
	now := sample.Now
	joined := now
	room := r.rooms[id]
	if room != nil {
		room.prune(sample)
	}
	result.Instance, result.DocumentID = p.instance, id
	if q.Op == "join" {
		if room == nil {
			room = r.newRoom(id)
		} else if len(room.members) >= session.MaxParticipants {
			return result, http.StatusTooManyRequests
		}
		var secret [32]byte
		rand.Read(secret[:])
		result.Lease = hex.EncodeToString(secret[:])
	} else {
		if room == nil || room.members[q.Lease].instance != p.instance {
			return result, http.StatusConflict
		}
		if q.Op == "leave" {
			delete(room.members, q.Lease)
			if len(room.members) == 0 {
				r.drop(id)
			}
			return result, http.StatusOK
		}
		result.Lease = q.Lease
		member := room.members[q.Lease]
		q.Name, joined = member.name, member.joined
	}
	until := now.Add(session.PresenceTTL)
	if p.revoked != nil && p.expires.Before(until) {
		// Cap by remaining login lifetime without moving the lease's wall
		// deadline after a clock change.
		until = now.Add(p.expires.Sub(now))
	}
	room.members[result.Lease] = presenceLease{name: q.Name, instance: p.instance, joined: joined, until: until, revoked: p.revoked}
	result.Participants = make([]session.Participant, 0, len(room.members))
	for key, member := range room.members {
		result.Participants = append(result.Participants, session.Participant{Name: member.name, Self: key == result.Lease})
	}
	return result, http.StatusOK
}

func (b binding) presence(w http.ResponseWriter, r *http.Request) {
	var q session.PresenceRequest
	p := b.user
	check := func(field string, value any) error {
		if field != "" {
			return nil
		}
		// Check key presence, not just values: an empty name or lease on
		// the wrong operation is not a valid request either.
		keys := value.(map[string]bool)
		if q.DocumentID == nil || q.Instance == "" {
			return session.ErrInvalid
		}
		switch q.Op {
		case "join":
			if keys["lease"] || keys["name"] != (p.actor == nil) || keys["expected_actor"] != (p.actor != nil) {
				return session.ErrInvalid
			}
		case "refresh", "leave":
			if keys["name"] || keys["expected_actor"] || !session.ValidPresenceLease(q.Lease) {
				return session.ErrInvalid
			}
		default:
			return session.ErrInvalid
		}
		return nil
	}
	if !readJSONLimit(w, r, &q, check, session.MaxPresenceRequest) {
		return
	}
	if q.Instance != p.instance || q.ExpectedActor != nil && *q.ExpectedActor != *p.actor {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}
	if q.Op == "join" {
		if p.actor != nil {
			q.Name = p.actor.Name
		}
		if !session.ValidPresenceName(q.Name) {
			fail(w, http.StatusBadRequest, "invalid presence name")
			return
		}
	}
	// A renewal can discover a missing presentation before a document read.
	// Identify the validated browser login even if the binding check fails.
	if q.Op != "leave" && r.Header.Get("Doct-View") != "source" {
		b.site.browserIdentity(w, p)
	}
	// Single-file identity can change during the listener's lifetime. Keep
	// the observation and roster update together, never a slow request body.
	if b.store == nil {
		b.site.roomMu.Lock()
	}
	ok := b.checkPresence(w, *q.DocumentID)
	var result session.PresenceResult
	var status int
	if ok {
		result, status = b.site.presence.contact(p, q)
	}
	if b.store == nil {
		b.site.roomMu.Unlock()
	}
	if !ok {
		return
	}
	switch status {
	case http.StatusUnauthorized:
		unauthorized(w)
	case http.StatusConflict:
		fail(w, status, "participation ended: join again")
	case http.StatusTooManyRequests:
		fail(w, status, "presence full: try joining again later")
	case http.StatusOK:
		// Stable name order reveals no join times. Put self first among
		// duplicates so collapsing unique protected accounts preserves it.
		slices.SortFunc(result.Participants, func(a, b session.Participant) int {
			if a.Name != b.Name || a.Self == b.Self {
				return strings.Compare(a.Name, b.Name)
			}
			if a.Self {
				return -1
			}
			return 1
		})
		if p.actor != nil {
			result.Participants = slices.CompactFunc(result.Participants, func(a, b session.Participant) bool {
				return a.Name == b.Name
			})
		}
		writeJSON(w, status, result)
	}
}
