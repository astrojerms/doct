//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func TestAccessChangeRequiresRestart(t *testing.T) {
	for _, change := range []string{"token", "malformed", "mode", "unreadable", "removed", "replace", "link"} {
		t.Run(change, func(t *testing.T) {
			s := newSite(t)
			initial, err := session.LocalApply(s.path, session.Action{Op: "init"})
			if err != nil {
				t.Fatal(err)
			}
			user, bot, rotated := rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text()
			config := fmt.Sprintf(`{"users":[{"name":"Jo","role":"editor","token":%q}],"agents":[{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"commenter"}]}]}`, user, bot, initial.DocumentID)
			startProtected(t, s, config)
			cookie := login(t, s, user, nil)
			v := snapshot(t, s, bot, nil)
			path := s.access.policy.path
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			write := func(path, text string) {
				t.Helper()
				must(os.WriteFile(path, []byte(text), 0600))
				must(os.Chtimes(path, info.ModTime(), info.ModTime()))
			}
			switch change {
			case "token":
				write(path, strings.Replace(config, bot, rotated, 1)) // same inode, size and mtime
			case "malformed":
				write(path, "{")
			case "mode":
				must(os.Chmod(path, 0644))
			case "unreadable":
				must(os.Chmod(path, 0000))
			case "removed":
				must(os.Remove(path))
			case "replace":
				write(path+".new", config)
				must(os.Rename(path+".new", path)) // even if byte-identical
			case "link":
				must(os.Rename(path, path+".old"))
				must(os.Symlink(path+".old", path))
			}
			denied := func() {
				t.Helper()
				for _, token := range []string{bot, user, rotated} {
					r := bearer(httptest.NewRequest("GET", s.origin+"/api/document", nil), token)
					request(t, s, r, http.StatusUnauthorized)
				}
				r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
				r.AddCookie(cookie)
				request(t, s, r, http.StatusUnauthorized)
				w := request(t, s, browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, user), nil), http.StatusUnauthorized)
				if len(w.Result().Cookies()) != 0 {
					t.Fatal("login survived policy revocation")
				}
				applyAs(t, s, bot, v, session.Action{Op: "comment", Quote: "Plan", Body: "revoked"}, http.StatusUnauthorized)
			}
			before := sidecar(t, s)
			if change == "mode" {
				// A new login must detect revocation even with no prior API call.
				request(t, s, browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, user), nil), http.StatusUnauthorized)
			}
			denied()
			switch change {
			case "link":
				must(os.Rename(path+".old", path))
			case "mode", "unreadable":
				must(os.Chmod(path, 0600))
			default:
				write(path, config)
			}
			denied()
			if sidecar(t, s) != before {
				t.Fatal("revoked request mutated the review")
			}
			a, err := readAccessFor(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			restarted := newHandler(s.path, s.host)
			must(restarted.protect(a, initial.DocumentID))
			if snapshot(t, restarted, bot, nil).Instance == v.Instance {
				t.Fatal("restart reused old write authority")
			}
		})
	}
}

func TestBrowserRevokesCookieWhileDocumentMissing(t *testing.T) {
	s, users := sharedSite(t)
	first := login(t, s, users.commenter, nil)
	v := snapshot(t, s, "", first)
	if err := os.Remove(s.path); err != nil {
		t.Fatal(err)
	}
	read := func(c *http.Cookie, status int) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.AddCookie(c)
		request(t, s, r, status)
	}
	read(first, http.StatusInternalServerError)
	logout := fmt.Sprintf(`{"instance":%q}`, v.Instance)
	request(t, s, browserPost(s, "/api/logout", logout, first), http.StatusOK)
	read(first, http.StatusUnauthorized)

	second := login(t, s, users.commenter, nil)
	read(second, http.StatusInternalServerError)
	if err := os.WriteFile(s.path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	read(first, http.StatusUnauthorized)
	if snapshot(t, s, "", second).Instance == v.Instance {
		t.Fatal("recovery revived a revoked browser identity")
	}
}

func TestProtectedPathBinding(t *testing.T) {
	for _, change := range []string{"directory", "missing", "symlink", "credential", "editor-save"} {
		t.Run(change, func(t *testing.T) {
			s := newSite(t)
			initial, err := session.LocalApply(s.path, session.Action{Op: "init"})
			if err != nil {
				t.Fatal(err)
			}
			token, user := rand.Text()+rand.Text(), rand.Text()+rand.Text()
			startProtected(t, s, fmt.Sprintf(`{"users":[{"name":"Jo","role":"editor","token":%q}],"agents":[{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"reader"}]}]}`, user, token, initial.DocumentID))
			cookie := login(t, s, user, nil)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			switch change {
			case "directory":
				dir := filepath.Dir(s.path)
				old := filepath.Join(t.TempDir(), "old")
				must(os.Rename(dir, old))
				must(os.Mkdir(dir, 0700))
				must(os.Rename(filepath.Join(old, filepath.Base(s.path)+".doct.json"), s.path+".doct.json"))
				must(os.WriteFile(s.path, []byte(source), 0600))
			case "missing":
				must(os.Remove(s.path))
			case "symlink":
				must(os.Rename(s.path, s.path+".other"))
				must(os.Symlink(s.path+".other", s.path))
			case "credential":
				must(os.Remove(s.path))
				must(os.Link(s.access.policy.path, s.path))
			case "editor-save":
				must(os.WriteFile(s.path+".tmp", []byte(source), 0600))
				must(os.Rename(s.path+".tmp", s.path))
				snapshot(t, s, token, nil)
				return
			}
			for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
				r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
				if status == http.StatusUnauthorized {
					bearer(r, token)
				} else {
					r.AddCookie(cookie)
				}
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				body := w.Body.String()
				if w.Code != status || strings.Contains(body, token) || strings.Contains(body, user) || strings.Contains(body, "Plan") {
					t.Fatal("protected file redirected or credential disclosed")
				}
			}
			request(t, s, browserPost(s, "/api/logout", `{}`, cookie), http.StatusOK)
		})
	}
}
