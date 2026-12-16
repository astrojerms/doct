//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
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

func roomBody(t *testing.T, v session.View, name, lease string) string {
	t.Helper()
	q := session.PresenceRequest{Op: "join", Instance: v.Instance, DocumentID: &v.DocumentID, Name: name, ExpectedActor: v.Actor}
	if lease != "" {
		q.Op, q.Lease, q.ExpectedActor = "refresh", lease, nil
	}
	body, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func enterRoom(t *testing.T, s *site, v session.View, token, name, lease string, status int) session.PresenceResult {
	t.Helper()
	r := browserPost(s, "/api/presence", roomBody(t, v, name, lease), nil)
	if token != "" {
		bearer(r, token)
	}
	w := request(t, s, r, status)
	var result session.PresenceResult
	if w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("expected an uncached presence response")
	}
	if status == 200 {
		if result.Instance != v.Instance || result.DocumentID != v.DocumentID || result.Lease == "" || len(result.Participants) == 0 {
			t.Fatal("presence not bound to inspected document")
		}
	} else if result.Lease != "" || result.Participants != nil {
		t.Fatal("denial exposed participation")
	}
	return result
}

func TestRoomRoutes(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	for path, media := range map[string]string{"/presence.js": "text/javascript", "/presence.css": "text/css"} {
		w := request(t, s, httptest.NewRequest("GET", s.origin+path, nil), 200)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), media) || w.Body.Len() == 0 {
			t.Fatalf("missing %s", path)
		}
	}
	body := roomBody(t, v, "Untrusted", "")
	post := func() *http.Request { return browserPost(s, "/api/presence", body, nil) }
	request(t, s, httptest.NewRequest("GET", s.origin+"/api/presence", nil), 405)
	request(t, s, browserPost(s, "/api/presence?extra", body, nil), 400)
	request(t, s, browserPost(s, "/api/%70resence", body, nil), 404)
	request(t, s, browserPost(s, "/d/A/api/presence", body, nil), 405)
	request(t, s, httptest.NewRequest("GET", s.origin+"/d/A/api/presence", nil), 404)
	r := post()
	r.Host = "foreign.example"
	request(t, s, r, 403)
	r = post()
	r.Header.Set("Origin", "https://foreign.example")
	request(t, s, r, 403)
	r = post()
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	request(t, s, r, 403)
	joined := enterRoom(t, s, v, "", "First", "", 200)
	if len(joined.Participants) != 1 || joined.Participants[0].Name != "First" {
		t.Fatal("denied caller joined the room")
	}
}

func TestRoomSingleFileTransitions(t *testing.T) {
	s := newSite(t)
	before := getView(t, s)
	first := enterRoom(t, s, before, "", "First", "", 200)
	applyAs(t, s, "", before, session.Action{Op: "comment", Author: "Jo", Quote: "Plan", Body: "Why?"}, 200)
	path := s.path + ".doct.json"
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	// No interim presence request saw the newly initialized review.
	enterRoom(t, s, before, "", "", first.Lease, 409)
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	v := getView(t, s)
	second := enterRoom(t, s, v, "", "Second", "", 200)
	enterRoom(t, s, before, "", "", first.Lease, 409)
	workspacePrivateFile(t, s.path+".new", "# Changed")
	if err := os.Rename(s.path+".new", s.path); err != nil {
		t.Fatal(err)
	}
	enterRoom(t, s, v, "", "", second.Lease, 200)
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if getView(t, s).DocumentID != "" {
		t.Fatal("sidecar removal not observed")
	}
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	enterRoom(t, s, v, "", "", second.Lease, 409)
}

func TestRoomIdleSingleFileWatch(t *testing.T) {
	for _, change := range []string{"replacement", "first init", "missing", "invalid", "invalid baseline", "same review"} {
		t.Run(change, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSite(t)
				path := s.path + ".doct.json"
				if change != "first init" {
					if _, err := session.LocalApply(s.path, session.Action{Op: "init"}); err != nil {
						t.Fatal(err)
					}
				}
				v := getView(t, s)
				joined := enterRoom(t, s, v, "", "Jo", "", 200)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				stream := httptest.NewRequestWithContext(ctx, "GET", s.origin+"/api/events", nil)
				w := &workspaceStreamRecorder{ResponseRecorder: httptest.NewRecorder()}
				expectEvent := func() {
					t.Helper()
					synctest.Wait()
					if event, flushed := w.takeEvents(); !flushed || event != "data: changed\n\n" {
						t.Fatalf("expected one flushed invalidation without participation details, got %q", event)
					}
				}
				if change != "invalid baseline" {
					go s.ServeHTTP(w, stream)
					expectEvent()
				}

				if change != "first init" && change != "same review" {
					if err := os.Rename(path, path+".saved"); err != nil {
						t.Fatal(err)
					}
				}
				switch change {
				case "replacement", "first init":
					if _, err := session.LocalApply(s.path, session.Action{Op: "init"}); err != nil {
						t.Fatal(err)
					}
				case "invalid", "invalid baseline":
					workspacePrivateFile(t, path, "{")
				case "same review":
					if _, err := session.LocalApply(s.path, session.Action{Op: "comment", Author: "Lee", Quote: "Plan", Body: "Why?"}); err != nil {
						t.Fatal(err)
					}
				}
				if change == "invalid baseline" {
					go s.ServeHTTP(w, stream)
				} else {
					time.Sleep(500 * time.Millisecond)
				}
				expectEvent()
				// Restore before the next poll. No snapshot or presence request
				// besides the watch has observed the intervening review.
				want := 409
				switch change {
				case "first init":
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				case "same review":
					want = 200
				default:
					if err := os.Rename(path+".saved", path); err != nil {
						t.Fatal(err)
					}
				}
				enterRoom(t, s, v, "", "", joined.Lease, want)
			})
		})
	}
}

func TestRoomHumanAccess(t *testing.T) {
	s, users := sharedSite(t)
	reader := snapshot(t, s, users.reader, nil)
	first := enterRoom(t, s, reader, users.reader, "", "", 200)
	applyAs(t, s, users.reader, reader, session.Action{Op: "comment", Quote: "Plan", Body: "No"}, 403)
	cookie := login(t, s, users.editor, nil)
	v := snapshot(t, s, "", cookie)
	post := func() *http.Request { return browserPost(s, "/api/presence", roomBody(t, v, "", ""), cookie) }
	r := post()
	r.Header.Del("Origin")
	request(t, s, r, 403)
	r = post()
	r.TLS = nil
	request(t, s, r, 403)
	request(t, s, bearer(post(), users.reader), 401)
	request(t, s, post(), 200)
	request(t, s, browserPost(s, "/api/logout", fmt.Sprintf(`{"instance":%q}`, v.Instance), cookie), 200)
	remaining := enterRoom(t, s, reader, users.reader, "", first.Lease, 200)
	if len(remaining.Participants) != 1 || remaining.Participants[0].Name != reader.Actor.Name {
		t.Fatal("logged-out browser still present")
	}
	path := s.access.policy.path
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	enterRoom(t, s, reader, users.reader, "", first.Lease, 401)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	enterRoom(t, s, reader, users.reader, "", first.Lease, 401)
}

func TestRoomSingleFileAgent(t *testing.T) {
	s := newSite(t)
	v, err := session.LocalApply(s.path, session.Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	bot := rand.Text() + rand.Text()
	startProtected(t, s, fmt.Sprintf(`{"agents":[{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"reader"}]}]}`, bot, v.DocumentID))
	agent := snapshot(t, s, bot, nil)
	enterRoom(t, s, agent, bot, "", "", 403)
	if err := os.Remove(s.path + ".doct.json"); err != nil {
		t.Fatal(err)
	}
	enterRoom(t, s, agent, bot, "", "", 401)
}

func TestRoomSingleFileAgentObservation(t *testing.T) {
	for _, route := range []string{"/api/document", "/api/presence"} {
		t.Run(route, func(t *testing.T) {
			s := newSite(t)
			init, err := session.LocalApply(s.path, session.Action{Op: "init"})
			if err != nil {
				t.Fatal(err)
			}
			human, bot := rand.Text()+rand.Text(), rand.Text()+rand.Text()
			startProtected(t, s, fmt.Sprintf(`{"users":[{"name":"Jo","token":%q,"role":"reader"}],"agents":[{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"reader"}]}]}`, human, bot, init.DocumentID))
			v := snapshot(t, s, human, nil)
			first := enterRoom(t, s, v, human, "", "", 200)
			agent := snapshot(t, s, bot, nil)
			denied := func() {
				if route == "/api/document" {
					request(t, s, bearer(httptest.NewRequest("GET", s.origin+route, nil), bot), 401)
				} else {
					enterRoom(t, s, agent, bot, "", "", 401)
				}
			}
			path := s.path + ".doct.json"
			original := sidecar(t, s)
			replace := func() { workspacePrivateFile(t, path, `{"version":1,"document_id":"Replacement","threads":[]}`) }
			replace()
			denied()
			workspacePrivateFile(t, path, original)
			enterRoom(t, s, v, human, "", first.Lease, 409)

			// That agent's old grant is not evidence of loss by the new review.
			replace()
			next := snapshot(t, s, human, nil)
			current := enterRoom(t, s, next, human, "", "", 200)
			denied()
			enterRoom(t, s, next, human, "", current.Lease, 200)
		})
	}
}

func TestRoomWorkspaceScope(t *testing.T) {
	s := serveReviews(t, false)
	var a, b session.View
	s.call(t, "/d/A/api/document", "", "", 200, &a)
	s.call(t, "/d/B/api/document", "", "", 200, &b)
	join := roomBody(t, a, "OnlyA", "")
	for _, path := range []string{"/api/presence", "/d/%41/api/presence", "/d/A/api/%70resence", "/d/a/api/presence", "/d/../A/api/presence"} {
		s.call(t, path, "", join, 404, nil)
	}
	const routeA, routeB = "/d/A/api/presence", "/d/B/api/presence"
	var first, other session.PresenceResult
	s.call(t, routeA, "", join, 200, &first)
	s.call(t, routeB, "", join, 409, nil)
	s.call(t, routeB, "", roomBody(t, b, "", first.Lease), 409, nil)
	s.call(t, routeB, "", roomBody(t, b, "OnlyB", ""), 200, &other)
	if len(other.Participants) != 1 || other.Participants[0].Name != "OnlyB" {
		t.Fatal("matching Markdown shared a roster")
	}
	path := filepath.Join(s.root, "a/notes.md.doct.json")
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	workspacePrivateFile(t, path, `{"version":1,"document_id":"Replacement","threads":[]}`)
	refresh := roomBody(t, a, "", first.Lease)
	s.call(t, routeA, "", refresh, 404, nil)
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	s.call(t, routeA, "", refresh, 409, nil)
	s.call(t, routeB, "", roomBody(t, b, "", other.Lease), 200, nil)
	s.call(t, routeA, "", join, 200, &first)
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	s.call(t, "/d/A/api/document", "", "", 404, nil)
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	s.call(t, routeA, "", roomBody(t, a, "", first.Lease), 409, nil)
}

func TestRoomWorkspaceCatalogLoss(t *testing.T) {
	for _, change := range []string{"replacement", "missing", "invalid"} {
		t.Run(change, func(t *testing.T) {
			s := serveReviews(t, false)
			join := func(id string) string {
				t.Helper()
				var v session.View
				var joined session.PresenceResult
				s.call(t, "/d/"+id+"/api/document", "", "", 200, &v)
				s.call(t, "/d/"+id+"/api/presence", "", roomBody(t, v, "Jo", ""), 200, &joined)
				return roomBody(t, v, "", joined.Lease)
			}
			refreshA, refreshB := join("A"), join("B")
			path := filepath.Join(s.root, "a/notes.md.doct.json")
			if err := os.Rename(path, path+".saved"); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "replacement":
				workspacePrivateFile(t, path, `{"version":1,"document_id":"B","threads":[]}`)
			case "invalid":
				workspacePrivateFile(t, path, "{")
			}
			tree := s.call(t, "/api/workspace", "", "", 200, nil)
			if strings.Contains(tree, "a/notes.md") || !strings.Contains(tree, "b/notes.md") {
				t.Fatal("catalog did not isolate the lost binding")
			}
			if err := os.Rename(path+".saved", path); err != nil {
				t.Fatal(err)
			}
			s.call(t, "/d/B/api/presence", "", refreshB, 200, nil)
			s.call(t, "/d/A/api/presence", "", refreshA, 409, nil)
		})
	}
}

func TestRoomWorkspaceBusy(t *testing.T) {
	s := serveReviews(t, true)
	var v session.View
	var joined session.PresenceResult
	s.call(t, "/d/A/api/document", s.human, "", 200, &v)
	s.call(t, "/d/A/api/presence", s.human, roomBody(t, v, "", ""), 200, &joined)
	busy := false
	b := contendedBinding(t, s, v, func() bool { return busy })
	busy = true
	w := httptest.NewRecorder()
	b.serve(w, httptest.NewRequest("GET", s.origin+"/d/A/api/document", nil), "/api/document")
	if w.Code != 503 {
		t.Fatalf("expected a busy review, got HTTP %d", w.Code)
	}
	s.call(t, "/d/A/api/presence", s.human, roomBody(t, v, "", joined.Lease), 200, nil)
}

func TestRoomWorkspaceGrants(t *testing.T) {
	s := serveReviews(t, true)
	var human, agent session.View
	s.call(t, "/d/A/api/document", s.human, "", 200, &human)
	s.call(t, "/d/A/api/document", s.agent, "", 200, &agent)
	const path = "/d/A/api/presence"
	join := roomBody(t, human, "", "")
	s.call(t, path, s.human, join, 200, nil)
	s.call(t, path, s.agent, roomBody(t, agent, "", ""), 403, nil)
	if s.call(t, "/d/B/api/presence", s.human, join, 404, nil) != s.call(t, "/d/Unknown/api/presence", s.human, join, 404, nil) {
		t.Fatal("presence disclosed an inaccessible document")
	}
}

func TestRoomIdleRevocation(t *testing.T) {
	t.Run("protected single file", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, users := sharedSite(t)
			v := snapshot(t, s, users.reader, nil)
			joined := enterRoom(t, s, v, users.reader, "", "", 200)
			stream := httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/api/events", nil)
			closed := eventClosure(t, s, bearer(stream, users.reader))
			if err := os.Rename(s.path, s.path+".saved"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
			closed()
			if err := os.Rename(s.path+".saved", s.path); err != nil {
				t.Fatal(err)
			}
			enterRoom(t, s, v, users.reader, "", joined.Lease, 409)
		})
	})
	for _, loss := range []string{"review", "policy"} {
		t.Run(loss, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := serveReviews(t, true)
				var v session.View
				var joined session.PresenceResult
				const path = "/d/A/api/presence"
				s.call(t, "/d/A/api/document", s.human, "", 200, &v)
				s.call(t, path, s.human, roomBody(t, v, "", ""), 200, &joined)
				stream := httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/d/A/api/events", nil)
				closed := eventClosure(t, s.site, bearer(stream, s.human))
				file, status := filepath.Join(s.root, "a/notes.md.doct.json"), 409
				if loss == "policy" {
					file, status = s.access.policy.path, 401
				}
				if err := os.Rename(file, file+".saved"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Second)
				closed()
				if err := os.Rename(file+".saved", file); err != nil {
					t.Fatal(err)
				}
				s.call(t, path, s.human, roomBody(t, v, "", joined.Lease), status, nil)
			})
		})
	}
}

func TestRoomPresentationBinding(t *testing.T) {
	s := presentationSite(t, nil)
	v := getView(t, s)
	initial := sidecar(t, s)
	joined := enterRoom(t, s, v, "", "Reviewer", "", 200)
	if len(joined.Participants) != 1 || joined.Participants[0].Name != "Reviewer" {
		t.Fatal("presenter joined implicitly")
	}
	restarted := newHandler(s.path, s.host)
	restarted.presentation = s.presentation
	enterRoom(t, restarted, v, "", "", joined.Lease, 409)
	after := getView(t, restarted)
	if after.Presentation.Cursor != v.Presentation.Cursor || after.Presentation.Finished || sidecar(t, s) != initial {
		t.Fatal("presence altered delivery state")
	}
	enterRoom(t, restarted, after, "", "", joined.Lease, 409)
}
