package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

const (
	cookieName       = "__Host-doct"
	loginLifetime    = 12 * time.Hour
	maxLoginsPerUser = 32
)

// The instance is a public stale-write guard, never a credential. Each user
// and each browser login has a different one, including after a restart.
type principal struct {
	actor    *session.Actor
	key      []byte
	instance string
	expires  time.Time
	revoked  chan struct{}
}

func (p *principal) active() bool {
	if p.revoked == nil {
		return true // local session or bearer credential
	}
	select {
	case <-p.revoked:
		return false
	default:
		return time.Now().Before(p.expires)
	}
}

type access struct {
	users  map[[sha256.Size]byte]*principal
	mu     sync.Mutex
	logins map[string]*principal
}

// Derive once after binding: an ephemeral port is part of the authority.
// A browser login shares its account's ownership key, never its instance.
// Neither the public actor nor anything supplied in a write contains a key.
func (s *site) protect(a *access) {
	s.access = a
	s.origin = "https://" + strings.TrimSuffix(s.host, ":443")
	for credential, user := range a.users {
		mac := hmac.New(sha256.New, credential[:])
		mac.Write([]byte("doct:ownership:v1\x00" + s.origin + "\x00" + user.actor.Name))
		user.key = mac.Sum(nil)
	}
}

func (p *principal) reviewAccess() review.Access {
	if p.actor == nil {
		// Even trusted loopback moderation is not trusted local file access.
		return review.Access{Role: "open"}
	}
	return review.Access{Role: p.actor.Role, Name: p.actor.Name, Key: p.key, Active: p.active}
}

func readAccess(path string) (*access, error) {
	f, err := openPrivate(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRequest+1))
	if err != nil || len(data) > maxRequest {
		return nil, errors.New("cannot read access file (maximum 1 MiB)")
	}
	var config struct {
		Users []struct {
			Name  string `json:"name"`
			Role  string `json:"role"`
			Token string `json:"token"`
		} `json:"users"`
	}
	// Decoding errors may include parts of the secret file.
	if strictjson.Decode(data, &config, nil) != nil || len(config.Users) == 0 {
		return nil, errors.New("invalid access JSON: expected a nonempty users array")
	}
	a := &access{users: make(map[[sha256.Size]byte]*principal, len(config.Users)), logins: make(map[string]*principal)}
	names := make(map[string]bool, len(config.Users))
	for _, u := range config.Users {
		if u.Name == "" || u.Name != strings.TrimSpace(u.Name) || strings.IndexFunc(u.Name, unicode.IsControl) >= 0 {
			return nil, errors.New("expected a nonblank, trimmed access name without control characters")
		}
		if u.Role != "reader" && u.Role != "commenter" && u.Role != "editor" {
			return nil, errors.New("expected access role reader, commenter or editor")
		}
		if !session.ValidToken(u.Token) {
			return nil, errors.New("expected a random access token of 32–1024 visible ASCII bytes")
		}
		key := sha256.Sum256([]byte(u.Token))
		name := strings.Map(foldName, u.Name)
		if a.users[key] != nil || names[name] {
			return nil, errors.New("access names and tokens must be unique")
		}
		names[name] = true
		a.users[key] = &principal{actor: &session.Actor{Name: u.Name, Role: u.Role}, instance: rand.Text()}
	}
	return a, nil
}

// Map each Unicode simple case-folding class to its smallest rune.
func foldName(r rune) rune {
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		if next < r {
			return next
		}
	}
	return r
}

func (a *access) authenticate(r *http.Request) *principal {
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
		return a.users[sha256.Sum256([]byte(token))]
	}
	if len(cookies) != 1 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.logins[cookies[0].Value]
	if p == nil || !p.active() {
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

func (a *access) issue(previous string, user *principal) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	// One credential must not be able to exhaust everyone else's logins.
	if len(a.logins) >= maxLoginsPerUser {
		active := 0
		for id, p := range a.logins {
			if !p.active() {
				a.revokeLocked(id)
			} else if p.actor == user.actor && id != previous {
				active++
			}
		}
		if active >= maxLoginsPerUser {
			return ""
		}
	}
	a.revokeLocked(previous)
	id := rand.Text()
	a.logins[id] = &principal{
		actor: user.actor, key: user.key, instance: rand.Text(),
		expires: time.Now().Add(loginLifetime), revoked: make(chan struct{}),
	}
	return id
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
	user := s.access.users[sha256.Sum256([]byte(credentials.Token))]
	if user == nil {
		unauthorized(w)
		return
	}
	var previous string
	if len(cookies) == 1 {
		previous = cookies[0].Value
	}
	id := s.access.issue(previous, user)
	if id == "" {
		fail(w, http.StatusTooManyRequests, "too many active logins")
		return
	}
	setLogin(w, id)
	writeJSON(w, http.StatusOK, user.actor)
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
	w.Header().Set("WWW-Authenticate", `Bearer realm="doct"`)
	fail(w, http.StatusUnauthorized, "authentication required")
}
