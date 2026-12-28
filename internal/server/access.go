package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const (
	cookieName       = "__Host-doct"
	reviewerIDHeader = "Doct-Reviewer-ID"
	listenerHeader   = "Doct-Listener"
	loginOrderHeader = "Doct-Login-Order"
	loginLifetime    = 12 * time.Hour
	maxLoginsPerUser = 32
)

// The instance is a public stale-write guard, never a credential. Each user
// and each browser login has a different one, including after a restart.
type principal struct {
	access       *access
	actor        *session.Actor
	key          []byte
	documentID   string
	grants       map[string]string // immutable document ID -> role before selection
	instance     string
	reviewerID   string // protected presentation account, stable across logins
	loginOrder   string // only on issued protected presentation cookies
	reviewFinish bool
	expires      time.Time
	revoked      chan struct{}
}

// Data operations, including the final check under a write lock, require
// both a current credential and a safe document at the selected path.
func (p *principal) active() bool {
	if !p.authorized() {
		return false
	}
	return p.actor == nil || p.access.project != nil || p.access.presentation || p.access.documentAvailable()
}

// Even a quiet event stream can detect loss between presence renewals.
func (a *access) documentAvailable() bool {
	started := time.Now()
	if a.document.available() {
		return true
	}
	if a.presence != nil {
		a.presence.observe(started, "", session.ErrAccess)
	}
	return false
}

// A missing document must not prevent a browser from revoking its cookie.
func (p *principal) authorized() bool {
	if p.actor == nil {
		return true // open loopback
	}
	a := p.access
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.policyActiveLocked() && p.live()
}

func (p *principal) live() bool {
	if p.revoked == nil {
		return true // bearer credential
	}
	select {
	case <-p.revoked:
		return false
	default:
		return time.Now().Before(p.expires)
	}
}

type access struct {
	principals   map[[sha256.Size]byte]*principal
	project      *project.Project
	presentation bool
	document     servedDocument
	policy       policyFile
	presence     *presenceRoster

	mu         sync.Mutex
	logins     map[string]*principal
	loginOrder uint64
	revoked    bool
}

// Invalidation is permanent. In particular, replacing a changed policy with
// its old contents cannot re-enable a token, login or in-flight request.
func (a *access) policyActiveLocked() bool {
	if a.revoked {
		return false
	}
	if a.project != nil && a.project.Check() != nil || !a.policy.unchanged() {
		a.revoked = true
		if a.presence != nil {
			a.presence.invalidate()
		}
		for id := range a.logins {
			a.revokeLocked(id)
		}
		return false
	}
	return true
}

// Derive once after binding: an ephemeral port is part of the authority.
// A browser login shares its account's ownership key, never its instance.
// Neither the public actor nor anything supplied in a write contains a key.
func (s *site) protect(a *access, documentID string) error {
	if a.project != s.project || a.presentation != (s.presentation != nil) {
		return errors.New("access policy belongs to a different review scope")
	}
	// Workspace and presentation stores already pin the source and reject
	// access to registered credentials at the filesystem boundary.
	if s.project == nil && !a.presentation {
		if err := a.document.bind(s.path); err != nil {
			return err
		}
	}
	s.access = a
	a.presence = &s.presence
	s.origin = "https://" + strings.TrimSuffix(s.host, ":443")
	for credential, user := range a.principals {
		if user.actor.Agent {
			if s.project == nil {
				// A single-file server pins one grant at startup. A later
				// initialization or replacement cannot activate another.
				if role, ok := user.grants[documentID]; ok {
					user.documentID, user.actor.Role = documentID, role
				} else {
					delete(a.principals, credential)
				}
				user.grants = nil
			}
			continue // agents never acquire ownership keys for moderation
		}
		mac := hmac.New(sha256.New, credential[:])
		mac.Write([]byte("doct:ownership:v1\x00" + s.origin + "\x00" + user.actor.Name))
		user.key = mac.Sum(nil)
		if a.presentation {
			user.grants = map[string]string{documentID: user.actor.Role}
			reviewer := hmac.New(sha256.New, user.key)
			reviewer.Write([]byte("doct:presentation-reviewer:v1\x00" + s.presentation.meta.ReviewID))
			user.reviewerID = hex.EncodeToString(reviewer.Sum(nil))
		}
	}
	return nil
}

// Filter project metadata without opening any candidate or consulting a path.
func (p *principal) permitsDocument(id string) bool {
	return p.actor == nil || p.grants[id] != ""
}

// Each request binds a fresh principal. The credential and login retain their
// original scope, and revoking either also revokes every outstanding binding.
func (p *principal) forDocument(id string) *principal {
	if p.documentID != "" || !p.permitsDocument(id) || !p.authorized() {
		return nil
	}
	bound := *p
	bound.documentID, bound.grants = id, nil
	if p.actor != nil && p.actor.Agent {
		actor := *p.actor
		actor.Role = p.grants[id]
		bound.actor = &actor
	}
	return &bound
}

func (p *principal) reviewAccess() review.Access {
	if p.actor == nil {
		// Even trusted loopback moderation is not trusted local file access.
		return review.Access{Role: "open", DocumentID: p.documentID, Active: p.active}
	}
	return review.Access{
		Role: p.actor.Role, Name: p.actor.Name, Key: p.key, Active: p.active,
		Agent: p.actor.Agent, SourceWrite: p.actor.SourceWrite, DocumentID: p.documentID,
	}
}

func (a *access) authenticate(r *http.Request) *principal {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.policyActiveLocked() {
		return nil
	}
	cookies := r.CookiesNamed(cookieName)
	if h := r.Header.Values("Authorization"); len(h) != 0 {
		// Never fall back to a browser session on an invalid bearer request.
		if len(h) != 1 || len(cookies) != 0 {
			return nil
		}
		scheme, token, ok := strings.Cut(h[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || !session.ValidToken(token) {
			return nil
		}
		return a.principals[sha256.Sum256([]byte(token))]
	}
	if len(cookies) != 1 {
		return nil
	}
	p := a.logins[cookies[0].Value]
	if p == nil || !p.live() {
		return nil
	}
	return p
}

func (a *access) revokeLocked(id string) {
	if p := a.logins[id]; p != nil {
		close(p.revoked)
		delete(a.logins, id)
	}
}

func (a *access) issue(previous, token string) (string, *principal) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.policyActiveLocked() {
		return "", nil
	}
	user := a.principals[sha256.Sum256([]byte(token))]
	if user == nil || user.actor.Agent {
		return "", nil
	}
	// One credential must not be able to exhaust everyone else's logins.
	if len(a.logins) >= maxLoginsPerUser {
		active := 0
		for id, p := range a.logins {
			if !p.live() {
				a.revokeLocked(id)
			} else if p.actor == user.actor && id != previous {
				active++
			}
		}
		if active >= maxLoginsPerUser {
			return "", user
		}
	}
	a.revokeLocked(previous)
	id := rand.Text()
	login := &principal{
		access: a, actor: user.actor, key: user.key, grants: user.grants, instance: rand.Text(),
		reviewerID: user.reviewerID, reviewFinish: user.reviewFinish,
		expires: time.Now().Add(loginLifetime), revoked: make(chan struct{}),
	}
	if a.presentation {
		a.loginOrder++
		login.loginOrder = strconv.FormatUint(a.loginOrder, 10)
	}
	a.logins[id] = login
	return id, login
}

func (s *site) browserIdentity(w http.ResponseWriter, login *principal) {
	if login.loginOrder == "" {
		return
	}
	h := w.Header()
	h.Set(reviewerIDHeader, login.reviewerID)
	h.Set(listenerHeader, s.instance)
	h.Set(loginOrderHeader, login.loginOrder)
}

func setLogin(w http.ResponseWriter, id string) {
	c := &http.Cookie{Name: cookieName, Path: "/", Value: id, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if id == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (s *site) login(w http.ResponseWriter, r *http.Request) {
	cookies := r.CookiesNamed(cookieName)
	if len(cookies) > 1 || len(r.Header.Values("Authorization")) != 0 {
		fail(w, http.StatusBadRequest, "ambiguous login credentials")
		return
	}
	var credentials struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &credentials, nil) {
		return
	}
	var previous string
	if len(cookies) == 1 {
		previous = cookies[0].Value
	}
	id, login := s.access.issue(previous, credentials.Token)
	if login == nil {
		unauthorized(w)
		return
	}
	if id == "" {
		fail(w, http.StatusTooManyRequests, "too many active logins")
		return
	}
	setLogin(w, id)
	// The cookie can take effect even if the actor body or first document
	// never arrives. This is the same public binding as in the rendered view.
	s.browserIdentity(w, login)
	writeJSON(w, http.StatusOK, login.actor)
}

func (s *site) logout(w http.ResponseWriter, r *http.Request, p *principal) {
	var guard struct {
		Instance string `json:"instance"`
	}
	if !readJSON(w, r, &guard, nil) {
		return
	}
	if guard.Instance != "" && guard.Instance != p.instance {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		unauthorized(w)
		return
	}
	s.access.mu.Lock()
	s.access.revokeLocked(cookie.Value)
	s.access.mu.Unlock()
	setLogin(w, "")
	writeJSON(w, http.StatusOK, struct{}{})
}

func unauthorized(w http.ResponseWriter) {
	// The session may have expired during a document read.
	w.Header().Del(reviewerIDHeader)
	w.Header().Del(listenerHeader)
	w.Header().Del(loginOrderHeader)
	w.Header().Set("WWW-Authenticate", `Bearer realm="doct"`)
	fail(w, http.StatusUnauthorized, "authentication required")
}
