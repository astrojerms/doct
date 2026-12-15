//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

type credentials struct{ reader, commenter, editor string }

func accessFile(t *testing.T) (string, credentials) {
	t.Helper()
	users := credentials{rand.Text() + rand.Text(), rand.Text() + rand.Text(), rand.Text() + rand.Text()}
	data := fmt.Sprintf(`{"users":[{"name":"Ray","role":"reader","token":%q},{"name":"Céline","role":"commenter","token":%q},{"name":"Eve","role":"editor","token":%q}]}`, users.reader, users.commenter, users.editor)
	path := filepath.Join(t.TempDir(), "access.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path, users
}

func TestPrivateAccessFile(t *testing.T) {
	path, users := accessFile(t)
	bad := func(file string) {
		t.Helper()
		_, err := readAccessFor(file, nil)
		if err == nil || strings.Contains(err.Error(), users.reader) {
			t.Fatal("accepted invalid access configuration or printed a token")
		}
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	bad(path + ".link")
	bad(filepath.Dir(path))
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	bad(path)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{`"Ray"`, `" Ray"`}, {`"Ray"`, `"R\nay"`}, {`"Ray"`, `"CÉLINE"`}, {`"Ray"`, `""`},
		{`"reader"`, `"admin"`}, {`"reader"`, `null`}, {users.reader, users.editor},
		{users.reader, users.reader[:31]}, {users.reader, users.reader + " "}, {users.reader, strings.Repeat("a", 1025)},
		{`"role"`, `"role":"editor","role"`}, {`"name"`, `"` + users.reader + `"`},
	} {
		data := strings.Replace(string(valid), pair[0], pair[1], 1)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		bad(path)
	}
	for _, data := range []string{`{"users":[]}`, string(valid) + `{}`, string(valid) + strings.Repeat(" ", maxRequest)} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		bad(path)
	}
}

func sharedSite(t *testing.T) (*site, credentials) {
	t.Helper()
	path, users := accessFile(t)
	a, err := readAccessFor(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := newSite(t)
	if err := s.protect(a, ""); err != nil {
		t.Fatal(err)
	}
	return s, users
}

func bearer(r *http.Request, token string) *http.Request {
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}

func snapshot(t *testing.T, s *site, token string, cookie *http.Cookie) session.View {
	t.Helper()
	r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
	if cookie != nil {
		r.AddCookie(cookie)
	} else {
		bearer(r, token)
	}
	w := request(t, s, r, 200)
	var v session.View
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Instance == "" || v.Actor == nil || v.Markdown != source || (token != "" && strings.Contains(w.Body.String(), token)) {
		t.Fatal("invalid authenticated snapshot")
	}
	return v
}

func TestSharedEndpointsRequireAuthentication(t *testing.T) {
	s, users := sharedSite(t)
	for _, path := range []string{"/api/document", "/api/threads", "/api/events"} {
		makeRequest := func() *http.Request {
			if path == "/api/threads" {
				return post(s, `{}`)
			}
			return httptest.NewRequest("GET", s.origin+path, nil)
		}
		request(t, s, makeRequest(), 401)
		request(t, s, bearer(makeRequest(), rand.Text()+rand.Text()), 401)
		r := bearer(makeRequest(), users.reader)
		r.Header.Add("Authorization", "Bearer "+users.editor)
		request(t, s, r, 401)
		r = bearer(makeRequest(), users.editor)
		r.TLS = nil
		request(t, s, r, 403)
		r = bearer(makeRequest(), users.editor)
		r.Host = "foreign.test"
		r.Header.Set("X-Forwarded-Host", s.host)
		request(t, s, r, 403)
		r = bearer(makeRequest(), users.editor)
		r.Header.Set("Origin", "http://"+s.host)
		request(t, s, r, 403)
		r = makeRequest()
		r.URL.RawQuery = "token=" + users.editor
		request(t, s, r, 400)
	}
}

func TestSharedDNSHost(t *testing.T) {
	s, users := sharedSite(t)
	check := func(host, origin string, status int) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.Host = host
		r.Header.Set("Origin", origin)
		request(t, s, bearer(r, users.reader), status)
	}
	s.host = "desk.example.org:8443"
	s.origin = "https://" + s.host
	for _, host := range []string{
		"Desk.Example.org", "Desk.Example.org:443", "Desk.Example.org:08443",
		"Desk.Example.org.:8443", "Desk.Example.org.other:8443", "DesK.Example.org:8443",
	} {
		check(host, s.origin, 403)
	}
	check("Desk.Example.org:8443", "https://desk.example.org:8444", 403)
	check("Desk.Example.org:8443", "https://other.example.org:8443", 403)
	check("Desk.Example.org:8443", s.origin, 200)

	s.host = "desk.example.org:443"
	s.origin = "https://desk.example.org"
	check("Desk.Example.org", s.origin, 200)
	check("Desk.Example.org:443", s.origin, 200)
	check("Desk.Example.org:8443", s.origin, 403)

	s.host = "[fd00::a]:8443"
	s.origin = "https://" + s.host
	check("[fd00::A]:8443", s.origin, 403)
}

func applyAs(t *testing.T, s *site, token string, v session.View, a session.Action, status int) *session.Thread {
	t.Helper()
	a.Revision, a.Instance = v.Revision, v.Instance
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	r := post(s, string(data))
	if token != "" {
		bearer(r, token)
	}
	w := request(t, s, r, status)
	if status != 200 {
		return nil
	}
	var result session.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Thread
}

func TestRoleAndAuthorEnforcement(t *testing.T) {
	s, users := sharedSite(t)
	reader := snapshot(t, s, users.reader, nil)
	commenter := snapshot(t, s, users.commenter, nil)
	editor := snapshot(t, s, users.editor, nil)
	if reader.Actor.Role != "reader" || commenter.Actor.Role != "commenter" || editor.Actor.Role != "editor" {
		t.Fatal("incorrect role in snapshot")
	}
	apply := func(token string, v session.View, a session.Action, status int) *session.Thread {
		t.Helper()
		return applyAs(t, s, token, v, a, status)
	}
	add := session.Action{Op: "comment", Author: "Eve", Quote: "Plan", Body: "Why?"}
	apply(users.reader, reader, add, 403)
	apply(users.commenter, editor, add, 409)
	apply(users.commenter, session.View{Revision: commenter.Revision}, add, 409)
	for _, op := range []string{"init", "resolve", "reopen", "reattach"} {
		apply(users.commenter, commenter, session.Action{Op: op}, 403)
	}
	apply(users.editor, editor, session.Action{Op: "accept"}, 403)
	if _, err := os.Stat(s.path + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("rejected writes created a sidecar")
	}
	thread := apply(users.commenter, commenter, add, 200)
	if thread.Author != "Céline" || thread.Messages[0].Author != "Céline" {
		t.Fatal("spoofed comment author")
	}
	reply := apply(users.commenter, commenter, session.Action{Op: "reply", ID: thread.ID, Author: "Ray", Body: "Answer"}, 200)
	if reply.Messages[1].Author != "Céline" {
		t.Fatal("spoofed reply author")
	}
	if mark := apply(users.commenter, commenter, session.Action{Op: "highlight", Quote: "Plan"}, 200); mark.Author != "Céline" {
		t.Fatal("missing authenticated highlight author")
	}
	if closed := apply(users.editor, editor, session.Action{Op: "resolve", ID: thread.ID}, 200); closed.Status != "resolved" {
		t.Fatal("editor could not resolve discussion")
	}
}

func browserPost(s *site, path, body string, cookie *http.Cookie) *http.Request {
	r := httptest.NewRequest("POST", s.origin+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", s.origin)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

func login(t *testing.T, s *site, token string, previous *http.Cookie) *http.Cookie {
	t.Helper()
	w := request(t, s, browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, token), previous), 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || strings.Contains(w.Body.String(), token) || strings.Contains(w.Header().Get("Set-Cookie"), token) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invalid login response")
	}
	c := cookies[0]
	if !strings.HasPrefix(c.Name, "__Host-") || c.Path != "/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Domain != "" || c.Value == "" || strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("missing cookie protections")
	}
	return c
}

func TestBrowserLoginQuotaIsPerUser(t *testing.T) {
	s, users := sharedSite(t)
	var last *http.Cookie
	for range maxLoginsPerUser {
		last = login(t, s, users.reader, nil)
	}
	other := login(t, s, users.editor, nil)
	request(t, s, browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, users.reader), other), 429)
	login(t, s, users.reader, last)
	if v := snapshot(t, s, "", other); v.Actor.Role != "editor" {
		t.Fatal("another user's login disrupted the editor")
	}
}

func TestBrowserIdentityRotation(t *testing.T) {
	s, users := sharedSite(t)
	for _, origin := range []string{"", "null", "https://foreign.test"} {
		r := browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, users.commenter), nil)
		r.Header.Set("Origin", origin)
		request(t, s, r, 403)
	}
	request(t, s, browserPost(s, "/api/login", `{"token":"short"}`, nil), 401)
	request(t, s, browserPost(s, "/api/login", `{"token":"first","token":"second"}`, nil), 400)
	first := login(t, s, users.commenter, nil)
	old := snapshot(t, s, "", first)
	for _, path := range []string{"/api/threads", "/api/logout"} {
		r := browserPost(s, path, `{}`, first)
		r.Header.Del("Origin")
		request(t, s, r, 403)
		r = browserPost(s, path, `{}`, first)
		r.Header.Set("Content-Type", "text/plain")
		request(t, s, r, 415)
	}
	second := login(t, s, users.editor, first)
	current := snapshot(t, s, "", second)
	if old.Instance == current.Instance || current.Actor.Name != "Eve" || old.Actor.Name != "Céline" {
		t.Fatal("reused browser identity after replacement login")
	}
	checkRevoked := func(c *http.Cookie) {
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.AddCookie(c)
		request(t, s, r, 401)
	}
	checkRevoked(first)
	data := fmt.Sprintf(`{"op":"comment","quote":"Plan","body":"old draft","revision":%q,"instance":%q}`, old.Revision, old.Instance)
	request(t, s, browserPost(s, "/api/threads", data, second), 409)
	request(t, s, browserPost(s, "/api/logout", fmt.Sprintf(`{"instance":%q}`, old.Instance), second), 409)
	request(t, s, bearer(browserPost(s, "/api/threads", data, second), users.commenter), 401)
	if _, err := os.Stat(s.path + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("draft posted as another user")
	}
	w := request(t, s, browserPost(s, "/api/logout", `{}`, second), 200)
	if cookies := w.Result().Cookies(); len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatal("logout failed to clear cookie")
	}
	checkRevoked(second)
}

func TestRevokeActiveBrowserRequests(t *testing.T) {
	for _, reason := range []string{"logout", "replacement", "expiry"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, users := sharedSite(t)
				c := login(t, s, users.commenter, nil)
				v := snapshot(t, s, "", c)
				r := httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/api/events", nil)
				r.AddCookie(c)
				p := s.access.authenticate(r)
				// Keep expiry inside a single watch interval under virtual time.
				if reason == "expiry" {
					p.expires = time.Now().Add(time.Second)
				}
				w := httptest.NewRecorder()
				done := make(chan struct{})
				go func() { defer close(done); s.ServeHTTP(w, r) }()
				post := browserPost(s, "/api/threads", "", c)
				body, writer := io.Pipe()
				defer body.Close()
				post.Body = body
				result := httptest.NewRecorder()
				go s.ServeHTTP(result, post)
				synctest.Wait()
				if !strings.Contains(w.Body.String(), "data:") {
					t.Fatal("no initial event")
				}
				switch reason {
				case "logout":
					request(t, s, browserPost(s, "/api/logout", `{}`, c), 200)
				case "replacement":
					login(t, s, users.editor, c)
				case "expiry":
					time.Sleep(time.Second)
				}
				fmt.Fprintf(writer, `{"op":"highlight","quote":"Plan","revision":%q,"instance":%q}`, v.Revision, v.Instance)
				writer.Close()
				synctest.Wait()
				select {
				case <-done:
				default:
					t.Fatal("revoked event stream remained open")
				}
				if result.Code != 401 {
					t.Fatalf("revoked slow write: %d", result.Code)
				}
				request(t, s, r, 401)
			})
		})
	}
}
