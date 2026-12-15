package e2e

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAccessCredentialScope(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	// Observe requests at both ends. A nonzero CLI exit alone wouldn't tell us
	// whether it had already sent the credential to the wrong service.
	trap := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("client contacted an untrusted destination")
		w.WriteHeader(http.StatusForbidden)
	})
	plain := httptest.NewServer(trap)
	defer plain.Close()
	cert, err := tls.LoadX509KeyPair(s.cert, s.key)
	if err != nil {
		t.Fatal(err)
	}
	var authenticated atomic.Int32
	redirect := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/api/document" || r.Header.Get("Authorization") != "Bearer "+s.reader {
			t.Error("unexpected endpoint or missing bearer header")
		} else {
			authenticated.Add(1)
		}
		http.Redirect(w, r, plain.URL, http.StatusTemporaryRedirect)
	}))
	redirect.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	redirect.StartTLS()
	defer redirect.Close()
	t.Setenv("DOCT_ORIGIN", "https://"+plain.Listener.Addr().String())
	s.cli(t, s.reader, false, "read", plain.URL)
	s.cli(t, s.reader, false, "mcp", plain.URL, "--as", "Lee")
	s.cli(t, s.reader, false, "read", redirect.URL) // correct host, wrong port
	s.cli(t, s.reader, false, "mcp", redirect.URL, "--as", "Lee")
	t.Setenv("DOCT_ORIGIN", "")
	s.cli(t, s.reader, false, "read", redirect.URL)
	t.Setenv("DOCT_ORIGIN", redirect.URL)
	s.cli(t, s.reader, false, "read", redirect.URL)
	s.cli(t, s.reader, false, "mcp", redirect.URL, "--as", "Lee")
	if authenticated.Load() != 2 {
		t.Fatal("expected one authorized request per client to the configured origin only")
	}
}

type accessAPI struct {
	discussionAPI
	t *testing.T
}

func (s *accessSession) api(t *testing.T) accessAPI {
	t.Helper()
	client := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: s.roots}},
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)
	return accessAPI{discussionAPI{base: s.base, client: client, protected: s}, t}
}

func (a accessAPI) newRequest(endpoint, body string) *http.Request {
	a.t.Helper()
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.base+endpoint, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Origin", a.base)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func (a accessAPI) send(req *http.Request, status int) *http.Response {
	a.t.Helper()
	res, err := a.client.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	if res.StatusCode != status {
		res.Body.Close()
		a.t.Fatalf("%s %s: got %s, want %d", req.Method, req.URL.Path, res.Status, status)
	}
	a.protected.noSecrets(a.t, fmt.Sprint(res.Header))
	return res
}

func (a accessAPI) read(res *http.Response) string {
	a.t.Helper()
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	text := string(data)
	a.protected.noSecrets(a.t, text)
	if strings.Contains(text, a.protected.dir) || res.StatusCode >= 400 && strings.Contains(text, "Ship") {
		a.t.Fatal("response disclosed server path or protected source")
	}
	return text
}

type accessEvents struct {
	accessAPI
	*bufio.Scanner
}

func (a accessAPI) subscribe(req *http.Request) accessEvents {
	a.t.Helper()
	stream := a.send(req, 200)
	a.t.Cleanup(func() { stream.Body.Close() })
	contains(a.t, stream.Header.Get("Content-Type"), "text/event-stream")
	events := accessEvents{a, bufio.NewScanner(stream.Body)}
	events.next()
	return events
}

func (e accessEvents) next() {
	e.t.Helper()
	data := false
	for e.Scan() {
		line := e.Text()
		e.protected.noSecrets(e.t, line)
		if line == "" && data {
			return
		}
		data = data || strings.HasPrefix(line, "data:")
	}
	e.t.Fatalf("missing session event: %v", e.Err())
}

// Wait for a clean EOF from the server, not a client-side timeout.
func (e accessEvents) closed() {
	e.t.Helper()
	for e.Scan() {
		e.protected.noSecrets(e.t, e.Text())
		if strings.HasPrefix(e.Text(), "data:") {
			e.t.Fatal("received another event after revocation")
		}
	}
	if err := e.Err(); err != nil {
		e.t.Fatalf("revocation did not close the stream cleanly: %v", err)
	}
}

func TestAccessHTTPAndLogout(t *testing.T) {
	s := newAccess(t)
	s.start(t, "127.0.0.1")
	api := s.api(t)
	request, send, read := api.newRequest, api.send, api.read
	for _, endpoint := range []string{"/api/document", "/api/events"} {
		read(send(request(endpoint, ""), 401))
	}
	foreign := "https://127.0.0.1:1"
	req := request("/api/document", "")
	req.Host = "127.0.0.1:1"
	req.Header.Set("Authorization", "Bearer "+s.reader)
	read(send(req, 403))
	login := fmt.Sprintf(`{"token":%q}`, s.commenter)
	req = request("/api/login", login)
	req.Header.Set("Origin", foreign)
	read(send(req, 403))
	res := send(request("/api/login", login), 200)
	type actor struct{ Name, Role string }
	who := decode[actor](t, read(res))
	cookies := res.Cookies()
	if who != (actor{"Mina", "commenter"}) || len(cookies) != 1 {
		t.Fatal("expected the commenter identity and one session cookie")
	}
	cookie := cookies[0]
	if cookie.Value == "" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie must be secure, HttpOnly, host-only and SameSite=Strict")
	}
	browser := func(endpoint, body string) *http.Request {
		req := request(endpoint, body)
		req.AddCookie(cookie)
		return req
	}
	snapshot := send(browser("/api/document", ""), 200)
	contains(t, snapshot.Header.Get("Cache-Control"), "no-store")
	view := decode[struct {
		Actor                              actor
		Path, Markdown, Instance, Revision string
	}](t, read(snapshot))
	if view.Actor != who || view.Path != filepath.Base(path) || view.Markdown != s.source || view.Instance == "" || view.Revision == "" {
		t.Fatal("unexpected authenticated snapshot")
	}
	post := fmt.Sprintf(`{"op":"comment","author":"Sam","quote":"Ship","body":"Ready?","revision":%q,"instance":%q}`, view.Revision, view.Instance)
	read(send(request("/api/threads", post), 401))
	req = browser("/api/threads", post)
	req.Header.Del("Origin")
	read(send(req, 403))
	// A credential change at the same server must invalidate the old guard.
	req = request("/api/threads", post)
	req.Header.Set("Authorization", "Bearer "+s.editor)
	read(send(req, 409))
	s.check(t, false)

	events := api.subscribe(browser("/api/events", ""))
	created := decode[response](t, read(send(browser("/api/threads", post), 200))).Thread
	events.next()
	if created.Author != who.Name || len(created.Messages) != 1 || created.Messages[0].Author != who.Name {
		t.Fatal("server trusted forged author")
	}
	resolve := fmt.Sprintf(`{"op":"resolve","id":%q,"revision":%q,"instance":%q}`, created.ID, view.Revision, view.Instance)
	before := s.contents(t, path+".doct.json")
	read(send(browser("/api/threads", resolve), 403))
	req = browser("/api/logout", "{}")
	req.Header.Set("Origin", foreign)
	read(send(req, 403))
	read(send(browser("/api/logout", "{}"), 200))
	// Do not close the client or drop the cookie: revocation must end the
	// active stream and make replay of the original cookie ineffective.
	events.closed()
	read(send(browser("/api/events", ""), 401))
	read(send(browser("/api/document", ""), 401))
	read(send(browser("/api/threads", post), 401))
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("unauthorized writes modified the review")
	}

	// Editor access is to the discussion, not to local source edits.
	p := decode[proposal](t, s.ok(t, "suggest", path, created.ID, "--with", "Hold", "--json"))
	before = s.contents(t, path+".doct.json")
	editor := api.snapshot(t, s.editor)
	api.request(t, s.editor, collaborationAction(t, editor, "accept", p.Suggestion.ID), 403)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("editor changed a suggestion remotely")
	}
	s.check(t, true)
}
