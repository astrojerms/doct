package server

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/markup"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

//go:embed web/index.html
var index string

//go:embed web/style.css
var style string

//go:embed web/app.js
var script string

//go:embed web/reader.js
var readerScript string

//go:embed web/drafts.js
var draftsScript string

//go:embed web/room.js
var roomScript string

var scripts = map[string]string{
	"/app.js":    script,
	"/reader.js": readerScript,
	"/drafts.js": draftsScript,
	"/room.js":   roomScript,
}

type site struct {
	path     string
	host     string
	origin   string
	instance string
	access   *access
	feed     feed
}

func newHandler(path, host string) *site {
	return &site{
		path:     path,
		host:     host,
		origin:   "http://" + strings.TrimSuffix(host, ":80"),
		instance: rand.Text(),
	}
}

func sameAuthority(got, want string) bool {
	if got == want {
		return true
	}
	// Configured authorities are ASCII with numeric ports. Equal byte length
	// excludes Unicode folds such as K to k. Keep IP literals exact.
	return len(got) == len(want) && !strings.HasPrefix(want, "[") && strings.EqualFold(got, want)
}

// Pin the configured origin even when browser metadata is absent. No
// forwarded headers, other names or other ports can establish trust.
func (s *site) allowed(r *http.Request) bool {
	scheme := "http://"
	if s.access != nil {
		if r.TLS == nil {
			return false
		}
		scheme = "https://"
	}
	if !sameAuthority(r.Host, s.host) && !sameAuthority(r.Host, strings.TrimPrefix(s.origin, scheme)) {
		return false
	}
	if v := r.Header.Values("Origin"); len(v) != 0 && (len(v) != 1 || v[0] != s.origin) {
		return false
	}
	if v := r.Header.Values("Sec-Fetch-Site"); len(v) != 0 && (len(v) != 1 || v[0] != "same-origin" && v[0] != "none") {
		return false
	}
	return true
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if !s.allowed(r) {
		fail(w, http.StatusForbidden, "untrusted host or origin")
		return
	}
	method := http.MethodGet
	switch r.URL.Path {
	case "/api/login", "/api/logout":
		if s.access == nil {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		fallthrough
	case "/api/threads":
		method = http.MethodPost
	}
	if r.Method != method {
		h.Set("Allow", method)
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.access != nil && (r.URL.User != nil || r.URL.RawQuery != "") {
		fail(w, http.StatusBadRequest, "unexpected URL parameters")
		return
	}
	switch r.URL.Path {
	case "/", "/index.html":
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, index)
	case "/style.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, style)
	case "/api/login":
		if r.Header.Get("Origin") != s.origin {
			fail(w, http.StatusForbidden, "expected same-origin login")
			return
		}
		s.login(w, r)
	case "/api/document", "/api/events", "/api/threads", "/api/logout":
		s.api(w, r)
	default:
		if js, ok := scripts[r.URL.Path]; ok {
			h.Set("Content-Type", "text/javascript; charset=utf-8")
			io.WriteString(w, js)
			return
		}
		fail(w, http.StatusNotFound, "not found")
	}
}

func (s *site) api(w http.ResponseWriter, r *http.Request) {
	var p *principal
	if s.access == nil {
		p = &principal{instance: s.instance}
	} else {
		p = s.access.authenticate(r)
		if p == nil {
			unauthorized(w)
			return
		}
		if r.Method == http.MethodPost && p.revoked != nil && r.Header.Get("Origin") != s.origin {
			fail(w, http.StatusForbidden, "expected same-origin request")
			return
		}
	}

	switch r.URL.Path {
	case "/api/logout":
		s.logout(w, r, p)
	case "/api/document":
		v, err := session.LocalViewAs(s.path, p.reviewAccess())
		if err != nil {
			fail(w, http.StatusInternalServerError, "cannot read document or review")
			return
		}
		v.Instance, v.Actor = p.instance, p.actor
		v.HTML = markup.Render(v.Path, []byte(v.Markdown))
		comments := make(map[string]string)
		for i := range v.Threads {
			for _, m := range v.Threads[i].Messages {
				if !m.Deleted {
					comments[m.ID] = markdown.Comment([]byte(m.Body))
				}
			}
		}
		if !p.active() {
			unauthorized(w)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			session.View
			CommentHTML map[string]string `json:"comment_html"`
		}{v, comments})
	case "/api/threads":
		s.apply(w, r, p)
	case "/api/events":
		s.events(w, r, p)
	}
}

const maxRequest = 1 << 20

func readJSON(w http.ResponseWriter, r *http.Request, dst any, check func(string, any) error) bool {
	kind, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" || len(r.Header.Values("Content-Type")) != 1 ||
		(params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
		fail(w, http.StatusUnsupportedMediaType, "expected application/json")
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, http.StatusRequestEntityTooLarge, "request exceeds 1 MiB")
		return false
	}
	if err != nil || strictjson.Decode(data, dst, check) != nil {
		fail(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	return true
}

func (s *site) apply(w http.ResponseWriter, r *http.Request, p *principal) {
	if p.actor != nil && p.actor.Role == "reader" {
		fail(w, http.StatusForbidden, "reader cannot change the review")
		return
	}
	var a session.Action
	// Reject inapplicable keys even when their values are explicitly empty.
	// Decode populates the action before checking fields, in any key order.
	check := func(field string, _ any) error {
		switch field {
		case "expected_document_id":
			if !a.PostsMessage() {
				return session.ErrInvalid
			}
		case "guard":
			if !a.Managed() {
				return session.ErrInvalid
			}
		case "undo":
			if a.Op != "undo" {
				return session.ErrInvalid
			}
		case "author", "quote", "start", "body":
			if a.Managed() && !(field == "body" && a.Op == "edit") {
				return session.ErrInvalid
			}
		}
		return nil
	}
	if !readJSON(w, r, &a, check) {
		return
	}
	// A browser login may have been revoked while reading the request.
	if !p.active() {
		unauthorized(w)
		return
	}
	switch a.Op {
	case "highlight", "comment", "reply", "edit", "delete", "undo":
		// Session derives the contribution author and checks target-specific
		// authority (including ownership and moderation) under the write lock.
	case "init", "resolve", "reopen", "reattach", "unhighlight", "delete-thread":
		if p.actor != nil && p.actor.Role != "editor" {
			fail(w, http.StatusForbidden, "operation requires editor access")
			return
		}
	case "purge":
		fail(w, http.StatusForbidden, "purge requires local file access")
		return
	default:
		fail(w, http.StatusBadRequest, "unknown operation")
		return
	}
	if (a.Instance != "" || p.actor != nil || a.Managed()) && a.Instance != p.instance {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}
	if a.Revision == "" {
		fail(w, http.StatusBadRequest, "revision is required")
		return
	}
	result, err := session.LocalApplyAs(s.path, a, p.reviewAccess())
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, result)
	case errors.Is(err, session.ErrAccess):
		unauthorized(w)
	case errors.Is(err, session.ErrDenied):
		fail(w, http.StatusForbidden, "not permitted to change this discussion")
	case errors.Is(err, session.ErrStale):
		fail(w, http.StatusConflict, "stale revision or discussion: reload the document")
	case errors.Is(err, session.ErrInvalid):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		// Filesystem and sidecar errors may contain local paths.
		fail(w, http.StatusInternalServerError, "cannot update review")
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
