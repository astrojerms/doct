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
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

//go:embed web/index.html
var index string

//go:embed web/style.css
var style string

//go:embed web/app.js
var script string

type site struct {
	path     string
	host     string
	origin   string
	instance string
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

// Pin the actual listener even for requests without browser metadata (e.g.
// CLI clients). A name resolving to this address isn't a trusted Host.
func (s *site) allowed(r *http.Request) bool {
	if r.Host != s.host && "http://"+r.Host != s.origin {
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
	if r.URL.Path == "/api/threads" {
		method = http.MethodPost
	}
	if r.Method != method {
		h.Set("Allow", method)
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch r.URL.Path {
	case "/", "/index.html":
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, index)
	case "/app.js":
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, script)
	case "/style.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, style)
	case "/api/document":
		v, err := session.LocalView(s.path)
		if err != nil {
			fail(w, http.StatusInternalServerError, "cannot read document or review")
			return
		}
		v.Instance = s.instance
		v.HTML = markdown.Render([]byte(v.Markdown))
		writeJSON(w, http.StatusOK, v)
	case "/api/threads":
		s.apply(w, r)
	case "/api/events":
		s.events(w, r)
	default:
		fail(w, http.StatusNotFound, "not found")
	}
}

const maxRequest = 1 << 20

func (s *site) apply(w http.ResponseWriter, r *http.Request) {
	kind, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" || len(r.Header.Values("Content-Type")) != 1 ||
		(params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
		fail(w, http.StatusUnsupportedMediaType, "expected application/json")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, http.StatusRequestEntityTooLarge, "request exceeds 1 MiB")
		return
	}
	var a session.Action
	if err != nil || strictjson.Decode(data, &a, nil) != nil {
		fail(w, http.StatusBadRequest, "invalid JSON action")
		return
	}
	if a.Instance != "" && a.Instance != s.instance {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}
	if a.Revision == "" {
		fail(w, http.StatusBadRequest, "revision is required")
		return
	}
	result, err := session.LocalApply(s.path, a)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, result)
	case errors.Is(err, session.ErrStale):
		fail(w, http.StatusConflict, "stale revision: reload the document")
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
