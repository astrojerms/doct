package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/markup"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/reading"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
	"github.com/astrojerms/doct/internal/technical"
)

//go:embed web/index.html
var index string

//go:embed web/style.css
var style string

//go:embed web/artifacts.css
var artifactStyle string

//go:embed web/presence.css
var presenceStyle string

//go:embed web/presence.js
var presenceScript string

//go:embed web/artifacts.js
var artifactScript string

//go:embed web/app.js
var script string

//go:embed web/reader.js
var readerScript string

//go:embed web/placement.js
var placementScript string

//go:embed web/drafts.js
var draftsScript string

//go:embed web/room.js
var roomScript string

//go:embed web/collaboration.js
var collaborationScript string

//go:embed web/workspace.js
var workspaceScript string

//go:embed web/presentation.js
var presentationScript string

//go:embed web/questions.js
var questionScript string

//go:embed web/recovery.js
var recoveryScript string

//go:embed web/conversation.js
var conversationScript string

//go:embed web/rounds.js
var roundsScript string

//go:embed web/inline.js
var inlineScript string

var workspaceIndex = strings.Replace(index, "<html ", "<html data-workspace ", 1)

var scripts = map[string]string{
	"/app.js":           script,
	"/artifacts.js":     artifactScript,
	"/reader.js":        readerScript,
	"/placement.js":     placementScript,
	"/rich.js":          reading.Script,
	"/drafts.js":        draftsScript,
	"/room.js":          roomScript,
	"/presence.js":      presenceScript,
	"/collaboration.js": collaborationScript,
	"/workspace.js":     workspaceScript,
	"/presentation.js":  presentationScript,
	"/questions.js":     questionScript,
	"/recovery.js":      recoveryScript,
	"/conversation.js":  conversationScript,
	"/rounds.js":        roundsScript,
	"/inline.js":        inlineScript,
}

type site struct {
	path         string
	host         string
	origin       string
	instance     string
	access       *access
	project      *project.Project
	presentation *presentation
	images       asset.Set
	feed         feed
	feeds        sync.Map   // configured workspace document ID -> *feed
	roomMu       sync.Mutex // single-file ID observation through roster update
	roomIdentity review.PresenceIdentity
	boundRooms   sync.Map // configured document ID -> *review.PresenceIdentity
	presence     presenceRoster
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
	const policy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"
	h.Set("Content-Security-Policy", policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if !s.allowed(r) {
		fail(w, http.StatusForbidden, "untrusted host or origin")
		return
	}
	if (s.access != nil || s.project != nil || s.presentation != nil || r.URL.Path == "/api/presence") &&
		(r.URL.User != nil || r.URL.ForceQuery || r.URL.RawQuery != "") {
		fail(w, http.StatusBadRequest, "unexpected URL parameters")
		return
	}
	route, id := r.URL.Path, ""
	if route == "/api/presence" && (r.URL.RawPath != "" || r.URL.Opaque != "") {
		fail(w, http.StatusNotFound, "not found")
		return
	}
	if s.project != nil {
		route, id = workspaceRoute(r.URL)
		if route == "" {
			fail(w, http.StatusNotFound, "not found")
			return
		}
	}
	method := http.MethodGet
	switch route {
	case "/api/workspace":
		if s.project == nil {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			h.Set("Allow", "GET, POST")
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		method = r.Method
	case "/api/review":
		if s.presentation == nil {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		method = http.MethodPost
	case "/api/login", "/api/logout":
		if s.access == nil {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		fallthrough
	case "/api/threads", "/api/presence":
		method = http.MethodPost
	}
	if r.Method != method {
		h.Set("Allow", method)
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch route {
	case "/", "/index.html":
		shell := index
		if s.project != nil {
			shell = workspaceIndex
		}
		// The shell can switch documents or reconnect with different grants
		// without a new navigation. All image previews use generated data URLs.
		h.Set("Content-Security-Policy", policy+"; img-src data:")
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, shell)
	case "/style.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, style)
	case "/artifacts.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, artifactStyle)
	case "/presence.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, presenceStyle)
	case "/rich.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, reading.Style)
	case "/api/login":
		if r.Header.Get("Origin") != s.origin {
			fail(w, http.StatusForbidden, "expected same-origin login")
			return
		}
		s.login(w, r)
	case "/api/workspace", "/api/document", "/api/events", "/api/threads", "/api/review", "/api/logout", "/api/presence":
		s.api(w, r, route, id)
	default:
		if js, ok := scripts[route]; ok {
			h.Set("Content-Type", "text/javascript; charset=utf-8")
			io.WriteString(w, js)
			return
		}
		fail(w, http.StatusNotFound, "not found")
	}
}

// A binding belongs to one request. An authenticated principal may be
// shared by many requests, but never has a mutable current document.
type binding struct {
	site  *site
	user  *principal
	store *review.Store // workspace or presentation
}

func (s *site) api(w http.ResponseWriter, r *http.Request, route, id string) {
	var p *principal
	if s.access == nil {
		p = &principal{instance: s.instance}
	} else {
		p = s.access.authenticate(r)
		if p == nil {
			unauthorized(w)
			return
		}
		if r.Method == http.MethodPost && (s.access.presentation || p.revoked != nil) && r.Header.Get("Origin") != s.origin {
			fail(w, http.StatusForbidden, "expected same-origin request")
			return
		}
	}

	switch route {
	case "/api/logout":
		s.logout(w, r, p)
		return
	case "/api/workspace":
		s.catalog(w, r, p)
		return
	}

	b := binding{site: s, user: p}
	if s.project != nil {
		var err error
		b, err = s.bindWorkspace(p, id)
		if err != nil {
			s.unavailable(w, p, err)
			return
		}
	} else if s.presentation != nil {
		b.store = s.presentation.store
		b.user = p.forDocument(b.store.DocumentID())
		if b.user == nil {
			s.unavailable(w, p, session.ErrAccess)
			return
		}
		if r.Method == http.MethodPost {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			b.store = b.store.WithLockContext(ctx)
		}
	} else if s.access != nil && !s.access.documentAvailable() {
		if route == "/api/presence" {
			s.unavailable(w, p, session.ErrAccess)
			return
		}
		b.denyDocument(w, session.ErrAccess)
		return
	}
	b.serve(w, r, route)
}

func supportsQuestions(r *http.Request) bool {
	versions := r.Header.Values("Doct-Questions")
	return len(versions) == 1 && versions[0] == "1"
}

func supportsHTMLArtifacts(r *http.Request) bool {
	versions := r.Header.Values(session.HTMLArtifactsHeader)
	return len(versions) == 1 && versions[0] == "1"
}

func (b binding) serve(w http.ResponseWriter, r *http.Request, route string) {
	switch route {
	case "/api/document":
		// A tab can learn that its browser cookie changed even when the
		// presentation source is missing. Never project this on source reads.
		if r.Header.Get("Doct-View") != "source" {
			b.site.browserIdentity(w, b.user)
		}
		started := time.Now()
		var v session.View
		var err error
		access := b.user.reviewAccess()
		access.RequireHTMLArtifactFree = !supportsHTMLArtifacts(r)
		if b.site.presentation != nil {
			v, err = session.PresentedViewWithAssets(b.store, access, b.site.presentation.meta, b.site.images)
		} else if b.store != nil {
			v, err = session.BoundViewAs(b.store, access)
		} else {
			access.Observe = b.site.observeReview
			v, err = session.LocalViewWithAssets(b.site.path, access, b.site.images)
		}
		if err != nil {
			if b.store != nil {
				b.lostBinding(started, err)
			}
			if b.store != nil || errors.Is(err, session.ErrAccess) {
				b.denyDocument(w, err)
			} else {
				fail(w, http.StatusInternalServerError, "cannot read document or review")
			}
			return
		}
		v.Instance, v.Actor = b.user.instance, b.user.actor
		sourceView := r.Header.Get("Doct-View") == "source"
		if !access.RequireHTMLArtifactFree {
			w.Header().Set(session.HTMLArtifactsHeader, "1")
		} else {
			for i := range v.Threads {
				if artifact.IsHTML(v.Threads[i].Target.Artifact.Kind) {
					if err := b.checkDelivery(); err != nil {
						b.denyDocument(w, err)
					} else if sourceView {
						fail(w, http.StatusBadRequest, "Doct-HTML-Artifacts: 1 is required to view HTML artifact discussions; upgrade your client.")
					} else {
						fail(w, http.StatusBadRequest, "Copy any private drafts, then reload the page to view HTML artifact discussions.")
					}
					return
				}
			}
			if !markdown.IsDocument(v.Path) {
				v.Artifacts = nil
			}
		}
		if sourceView {
			// Older source readers reject unknown fields, even on an empty
			// review. Only a single supported version opts into the new field.
			if versions := r.Header.Values("Doct-Work"); len(versions) == 1 && versions[0] == "1" {
				v.Work = session.Work(v)
			}
			if v.Presentation != nil {
				if b.user.reviewerID != "" {
					// Standard authorized source reads, without exposing a
					// protected presentation as a terminal batch endpoint.
					v.Presentation = nil
					w = snapshotWriter{w, r.Context(), b}
				} else {
					v.Presentation.SubmissionKey = ""
					b.site.presentation.activity.Project(v.Presentation)
				}
			}
			b.respondSource(w, r, &v)
			return
		}
		// An older tab can reconnect here after an upgrade. It would show
		// only the editable explanation, even if it contradicts the answer.
		if !supportsQuestions(r) && hasVisibleAnswer(&v) {
			if err := b.checkDelivery(); err != nil {
				b.denyDocument(w, err)
				return
			}
			fail(w, http.StatusBadRequest, "Copy any private drafts, then reload the page to view design answers.")
			return
		}
		v.Work = session.Work(v)
		var article string
		if b.site.project == nil {
			article = articleKey(&v)
		}
		if keys := r.Header.Values("Doct-Article"); article == "" || len(keys) != 1 || keys[0] != article {
			v.HTML = markup.Rich(v.Path, []byte(v.Markdown), b.site.images)
		}
		// The header routes an open review only. No caller can change a
		// protected principal's notifications by supplying another name.
		var name string
		if v.Actor != nil {
			name = v.Actor.Name
		} else if values := r.Header.Values("Doct-Reviewer"); len(values) == 1 {
			name = values[0]
		}
		ids := []string{}
		comments := make(map[string]string)
		handle := review.ValidHandle(name)
		for i := range v.Threads {
			t := &v.Threads[i]
			if handle && t.InInbox(name) {
				ids = append(ids, t.ID)
			}
			for j := range t.Messages {
				m := &t.Messages[j]
				if !m.Deleted {
					comments[m.ID] = markdown.Comment([]byte(m.Body))
				}
			}
		}
		var headings *[]insight.Heading
		if markdown.IsDocument(v.Path) {
			index := revision.HeadingIndex(v.Markdown)
			headings = &index
		}
		doc := struct {
			session.View
			Headings      *[]insight.Heading            `json:"headings,omitempty"`
			CommentHTML   map[string]string             `json:"comment_html"`
			Summary       []session.ReviewSummary       `json:"summary"`
			Notifications []session.ThreadNotifications `json:"notifications"`
			Inbox         []string                      `json:"inbox"`
		}{v, headings, comments, session.Summary(v), session.Notifications(v, name), ids}
		if v.Presentation != nil {
			if b.user.reviewerID != "" {
				v.Presentation.ReviewerID = b.user.reviewerID
				v.Presentation.CanFinish = &b.user.reviewFinish
			}
			b.site.presentation.activity.Project(v.Presentation)
		}
		b.respondWithArticle(snapshotWriter{w, r.Context(), b}, doc, article)
	case "/api/presence":
		if b.user.actor != nil && b.user.actor.Agent {
			if err := b.checkDelivery(); err != nil {
				b.denyDocument(w, err)
				return
			}
			fail(w, http.StatusForbidden, "presence is for human reviewers only")
			return
		}
		b.presence(w, r)
	case "/api/review":
		b.submit(w, r)
	case "/api/threads":
		b.apply(w, r)
	case "/api/events":
		b.events(w, r)
	}
}

// Only the article can be reused. Image grants are fixed for the lifetime
// of an instance, while discussion and permissions are read on every request.
func articleKey(v *session.View) string {
	sum := sha256.New()
	_ = json.NewEncoder(sum).Encode([4]string{v.Instance, v.DocumentID, v.Path, v.Revision})
	return hex.EncodeToString(sum.Sum(nil))
}

// Rendering, publishing an edit, or waiting on a slow subscriber may have
// outlived the checked read. Verify the actual review and the session again.
func (b binding) check() error {
	var err error
	if b.store != nil {
		started := time.Now()
		err = b.store.Check(b.user.authorized)
		b.lostBinding(started, err)
	}
	if !b.user.active() {
		return session.ErrAccess
	}
	return err
}

// During a long delivery a scoped credential can lose the review even if
// the source path and access file are unchanged. Bound stores check their
// own IDs in check; a single-file agent needs the live sidecar ID too.
func (b binding) checkDelivery() error {
	if b.store == nil && b.user.documentID != "" {
		started := time.Now()
		file, err := review.Load(b.site.path)
		b.site.observeReview(started, file.DocumentID, err)
		if err != nil || file.DocumentID != b.user.documentID {
			return session.ErrAccess
		}
	}
	return b.check()
}

// Only browser snapshots can contain the large inline article. Slice the
// JSON encoder's buffer directly; don't marshal another copy of the images.
type snapshotWriter struct {
	http.ResponseWriter
	ctx context.Context
	b   binding
}

func (w snapshotWriter) Write(data []byte) (int, error) {
	const chunk = 64 << 10
	if len(data) <= chunk {
		return w.ResponseWriter.Write(data)
	}
	ctrl := http.NewResponseController(w.ResponseWriter)
	limit := time.Now().Add(5 * time.Minute)
	var recheck time.Time
	for sent := 0; sent < len(data); {
		// Reopening a review can be expensive. Check at the same cadence
		// as event subscriptions and again before completing the body.
		end := min(sent+chunk, len(data))
		if w.ctx.Err() != nil || !w.b.user.live() {
			panic(http.ErrAbortHandler)
		}
		if !time.Now().Before(recheck) || end == len(data) {
			if w.b.checkDelivery() != nil {
				// Returning normally would finish a truncated chunked response.
				panic(http.ErrAbortHandler)
			}
			recheck = time.Now().Add(500 * time.Millisecond)
		}
		now := time.Now()
		if !now.Before(limit) {
			panic(http.ErrAbortHandler)
		}
		deadline := now.Add(writeTimeout)
		if deadline.After(limit) {
			deadline = limit
		}
		if err := ctrl.SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			panic(http.ErrAbortHandler)
		}
		n, err := w.ResponseWriter.Write(data[sent:end])
		if err != nil || n != end-sent {
			panic(http.ErrAbortHandler)
		}
		sent = end
	}
	return len(data), nil
}

func hasVisibleAnswer(v *session.View) bool {
	for i := range v.Threads {
		if v.Threads[i].AnswerSelection != nil {
			return true
		}
	}
	return false
}

func (b binding) respondSource(w http.ResponseWriter, r *http.Request, v *session.View) {
	if err := b.checkDelivery(); err != nil {
		b.denyDocument(w, err)
		return
	}
	if versions := r.Header.Values(session.TechnicalArtifactsHeader); len(versions) == 1 && versions[0] == "1" {
		w.Header().Set(session.TechnicalArtifactsHeader, "1")
	} else {
		for i := range v.Threads {
			if technical.Member(v.Threads[i].Target.Kind) {
				fail(w, http.StatusBadRequest, "Doct-Technical-Artifacts: 1 is required to view technical artifact discussions; upgrade your client.")
				return
			}
		}
		v.Artifacts = artifact.LegacyEntries(v.Artifacts)
	}
	if supportsQuestions(r) {
		writeProjection(w, v)
	} else {
		writeProjection(w, sourceWithoutQuestions(v))
	}
}

// v0.20 decodes ordinary text reviews permissively unless an artifact
// inventory is present. An explicit empty inventory makes it reject unknown
// answer evidence instead of displaying just the editable explanation.
func sourceWithoutQuestions(v *session.View) any {
	v.QuestionScan, v.Questions = "", nil
	if len(v.Artifacts) != 0 || !hasVisibleAnswer(v) {
		return v
	}
	return struct {
		*session.View
		Artifacts []artifact.Entry `json:"artifacts"`
	}{v, []artifact.Entry{}}
}

func (b binding) respond(w http.ResponseWriter, value any) {
	b.respondWithArticle(w, value, "")
}

func (b binding) respondWithArticle(w http.ResponseWriter, value any, article string) {
	if err := b.checkDelivery(); err != nil {
		b.denyDocument(w, err)
		return
	}
	if article != "" {
		w.Header().Set("Doct-Article", article)
	}
	writeProjection(w, value)
}

func writeProjection(w http.ResponseWriter, value any) {
	// These snapshots and receipts are standalone JSON, never embedded
	// in HTML. Escaping &, < and > would multiply every copy of opaque
	// IDs in controls, evidence links and work by up to six.
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(value)
}

// A missing or unsafe source is not evidence that the browser's login
// expired. Let people retry or sign out, without disclosing the path.
// For an agent the bound document is part of the grant itself.
func (b binding) denyDocument(w http.ResponseWriter, err error) {
	p := b.user
	if b.site.presentation != nil && (errors.Is(err, review.ErrDenied) || errors.Is(err, os.ErrPermission)) {
		if !p.authorized() {
			unauthorized(w)
			return
		}
		fail(w, http.StatusForbidden, "not permitted to access this review")
		return
	}
	if b.store != nil {
		b.site.unavailable(w, p, err)
		return
	}
	if p.actor != nil && !p.actor.Agent && p.authorized() {
		fail(w, http.StatusInternalServerError, "cannot read document or review")
		return
	}
	unauthorized(w)
}

const maxRequest = 1 << 20

func readJSON(w http.ResponseWriter, r *http.Request, dst any, check func(string, any) error) bool {
	return readJSONLimit(w, r, dst, check, maxRequest)
}

func readJSONLimit(w http.ResponseWriter, r *http.Request, dst any, check func(string, any) error, limit int64) bool {
	kind, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" || len(r.Header.Values("Content-Type")) != 1 ||
		(params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
		fail(w, http.StatusUnsupportedMediaType, "expected application/json")
		return false
	}
	data, ok := readBody(w, r, limit)
	return ok && decodeJSON(w, data, dst, check)
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		message := "request exceeds 1 MiB"
		if limit < maxRequest {
			message = "request exceeds size limit"
		}
		fail(w, http.StatusRequestEntityTooLarge, message)
		return nil, false
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON request")
		return nil, false
	}
	return data, true
}

func decodeJSON(w http.ResponseWriter, data []byte, dst any, check func(string, any) error) bool {
	if strictjson.Decode(data, dst, check) != nil {
		fail(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	return true
}

func (b binding) apply(w http.ResponseWriter, r *http.Request) {
	p := b.user
	if b.site.presentation != nil && b.site.access != nil {
		fail(w, http.StatusForbidden, "protected presentation feedback must be submitted as a review")
		return
	}
	if p.actor != nil && p.actor.Role == "reader" {
		fail(w, http.StatusForbidden, "reader cannot change the review")
		return
	}
	var a struct {
		session.Action
		DocumentID string `json:"document_id"`
	}
	// Reject inapplicable keys even when their values are explicitly empty.
	// Decode populates the action before checking fields, in any key order.
	check := func(field string, _ any) error {
		var valid bool
		switch field {
		case "document_id":
			valid = b.site.project != nil
		case "expected_document_id":
			valid = a.PostsMessage() || a.Collaboration()
		case "guard":
			valid = a.Managed() || a.Collaboration() || a.Op == "reattach" && strings.TrimSpace(a.Guard) != ""
		case "undo":
			valid = a.Op == "undo"
		case "assignee":
			valid = a.Op == "assign" || a.Op == "request"
		case "replacement":
			valid = a.Op == "suggest"
		case "author", "body":
			valid = a.PostsMessage() || a.Op == "request" || a.Op == "complete" || a.Op == "approve" || a.Op == "address" ||
				field == "author" && (a.Op == "highlight" || a.Op == "suggest") || field == "body" && a.Op == "edit"
		case "target":
			valid = a.Op == "comment"
		case "id":
			valid = a.Target.IsZero()
		case "message_id", "end":
			valid = a.Op == "address"
		case "suggestion_id":
			valid = a.Op == "address" && strings.TrimSpace(a.SuggestionID) != ""
		case "start":
			valid = a.Target.IsZero() && (a.Op == "comment" || a.Op == "highlight" || a.Op == "reattach" || a.Op == "address")
		case "quote":
			valid = a.Target.IsZero() && (a.Op == "comment" || a.Op == "highlight" || a.Op == "reattach")
		default:
			return nil
		}
		if !valid {
			return session.ErrInvalid
		}
		return nil
	}
	if !readJSON(w, r, &a, check) {
		return
	}
	// A login can change while reading the request. The bound store checks
	// the project and actual review, including under the write lock.
	if !p.active() {
		b.denyDocument(w, session.ErrAccess)
		return
	}
	access := p.reviewAccess()
	if !session.Allowed(access, a.Op) || b.store != nil && a.Op == "init" {
		// Even direct file access cannot perform an unknown operation.
		if !session.Allowed(review.Access{}, a.Op) {
			fail(w, http.StatusBadRequest, "unknown operation")
			return
		}
		fail(w, http.StatusForbidden, "not permitted to change this discussion")
		return
	}
	if !a.Target.IsZero() && (a.ExpectedDocumentID == nil || a.Instance == "") {
		fail(w, http.StatusBadRequest, "expected_document_id and instance are required")
		return
	}
	if b.site.presentation != nil && a.Instance == "" {
		fail(w, http.StatusBadRequest, "instance is required")
		return
	}
	if b.site.project != nil {
		if a.DocumentID == "" || a.Instance == "" {
			fail(w, http.StatusBadRequest, "document_id and instance are required")
			return
		}
		if a.DocumentID != b.store.DocumentID() {
			fail(w, http.StatusConflict, "document changed: reload the document")
			return
		}
	}
	if (a.Instance != "" || p.actor != nil || a.Managed() || a.Collaboration()) && a.Instance != p.instance {
		fail(w, http.StatusConflict, "session changed: reload the document")
		return
	}
	if a.Revision == "" {
		fail(w, http.StatusBadRequest, "revision is required")
		return
	}
	if a.Collaboration() && (a.ExpectedDocumentID == nil || strings.TrimSpace(a.Guard) == "" || strings.TrimSpace(a.ID) == "") {
		fail(w, http.StatusBadRequest, "expected_document_id, guard and id are required")
		return
	}
	// Session checks the current grant, review ID and target under the
	// write lock. Recheck revocation before returning a discussion.
	a.RequireAnswerFree = !supportsQuestions(r)
	access.RequireHTMLArtifactFree = !supportsHTMLArtifacts(r)
	var result session.Result
	var err error
	if b.store != nil {
		store := b.store.WithBindingLoss(b.site.presence.lose)
		result, err = session.BoundApplyWithAssets(store, a.Action, access, b.site.images)
	} else {
		access.Observe = b.site.observeReview
		result, err = session.LocalApplyWithAssets(b.site.path, a.Action, access, b.site.images)
	}
	if b.store != nil || !a.Target.IsZero() || a.Op == "address" || result.Thread != nil && result.Thread.AnswerSelection != nil {
		result.Instance = p.instance
	}
	switch {
	case err == nil:
		b.respond(w, result)
	case errors.Is(err, session.ErrAccess) || !p.active():
		b.denyDocument(w, err)
	case errors.Is(err, session.ErrDenied):
		fail(w, http.StatusForbidden, "not permitted to change this discussion")
	case errors.Is(err, review.ErrAnswerThread):
		fail(w, http.StatusBadRequest, "Doct-Questions: 1 is required for answer discussions")
	case errors.Is(err, review.ErrHTMLArtifact):
		fail(w, http.StatusBadRequest, "Doct-HTML-Artifacts: 1 is required for HTML artifact discussions")
	case errors.Is(err, session.ErrStale):
		fail(w, http.StatusConflict, "stale revision or discussion: reload the document")
	case errors.Is(err, session.ErrInvalid):
		if b.store != nil {
			fail(w, http.StatusBadRequest, "invalid review action")
		} else {
			fail(w, http.StatusBadRequest, err.Error())
		}
	default:
		b.writeFailed(w, err)
	}
}

func (b binding) writeFailed(w http.ResponseWriter, err error) {
	if b.store != nil {
		if b.site.presentation != nil && (errors.Is(err, review.ErrBusy) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
			fail(w, http.StatusServiceUnavailable, "document busy")
			return
		}
		// A write can fail even when the review is still readable.
		// Recheck both files (including source validity) without retrying the write.
		check := func(id string) error {
			if id != b.user.documentID || !b.user.authorized() {
				return session.ErrAccess
			}
			return nil
		}
		started := time.Now()
		if _, _, err := b.store.Read(check); err != nil || !b.user.active() {
			b.lostBinding(started, err)
			b.denyDocument(w, err)
			return
		}
	}
	// Filesystem and sidecar errors may contain local paths.
	fail(w, http.StatusInternalServerError, "cannot update review")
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
