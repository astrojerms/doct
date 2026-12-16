//go:build darwin || linux

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

func expectParticipants(t *testing.T, got session.PresenceResult, want ...session.Participant) {
	t.Helper()
	if !slices.Equal(got.Participants, want) {
		t.Fatalf("participants: got %+v, want %+v", got.Participants, want)
	}
}

func leaveRequest(t *testing.T, s *site, v session.View, c *http.Cookie, lease string) *http.Request {
	t.Helper()
	body, err := json.Marshal(session.PresenceRequest{Op: "leave", Instance: v.Instance, DocumentID: &v.DocumentID, Lease: lease})
	if err != nil {
		t.Fatal(err)
	}
	return browserPost(s, "/api/presence", string(body), c)
}

func leavePresence(t *testing.T, s *site, v session.View, c *http.Cookie, lease string, status int) {
	t.Helper()
	w := request(t, s, leaveRequest(t, s, v, c, lease), status)
	if status == 200 {
		var ack struct {
			Instance   string  `json:"instance"`
			DocumentID *string `json:"document_id"`
		}
		if strictjson.Decode(w.Body.Bytes(), &ack, nil) != nil || ack.Instance != v.Instance || ack.DocumentID == nil || *ack.DocumentID != v.DocumentID {
			t.Fatal("leave must confirm only this instance and document, not return another list")
		}
	}
}

func TestPresenceExpiryAndRejoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSite(t)
		v := getView(t, s)
		me := session.Participant{Name: "Jo", Self: true}
		another := session.Participant{Name: "Jo"}
		one := enterRoom(t, s, v, "", "Jo", "", 200)
		two := enterRoom(t, s, v, "", "Jo", "", 200)
		if one.Lease == two.Lease || !session.ValidPresenceLease(one.Lease) || !session.ValidPresenceLease(two.Lease) {
			t.Fatal("equal names need independent renewal evidence")
		}
		expectParticipants(t, one, me)
		expectParticipants(t, two, me, another)
		time.Sleep(59 * time.Second)
		resume := enterRoom(t, s, v, "", "", one.Lease, 200)
		expectParticipants(t, resume, me, another)
		if resume.Lease != one.Lease {
			t.Fatal("brief interruption changed the lease")
		}
		time.Sleep(time.Second)
		enterRoom(t, s, v, "", "", two.Lease, 409)
		expectParticipants(t, enterRoom(t, s, v, "", "", one.Lease, 200), me)
		back := enterRoom(t, s, v, "", "Jo", "", 200)
		leavePresence(t, s, v, nil, two.Lease, 409)
		expectParticipants(t, enterRoom(t, s, v, "", "", back.Lease, 200), me, another)
		leavePresence(t, s, v, nil, back.Lease, 200)
		other := enterRoom(t, s, v, "", "Sam", "", 200)
		enterRoom(t, s, v, "", "", back.Lease, 409)
		leavePresence(t, s, v, nil, back.Lease, 409)
		expectParticipants(t, enterRoom(t, s, v, "", "", other.Lease, 200), another, session.Participant{Name: "Sam", Self: true})

		// With no more clients, discard the names even without another read.
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(s.presence.rooms) != 0 {
			t.Fatal("silent room retained expired participation")
		}
		enterRoom(t, s, v, "", "", one.Lease, 409)
	})
}

func TestPresenceExpiresOnEitherClock(t *testing.T) {
	for _, clock := range []string{"wall", "monotonic"} {
		t.Run(clock, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSite(t)
				v := getView(t, s)
				joined := enterRoom(t, s, v, "", "Jo", "", 200)
				room := s.presence.rooms[v.DocumentID]
				now := session.PresenceNow()
				// Suspend can stop monotonic time. A clock correction can
				// instead hold wall time back while monotonic time advances.
				moving := &now.Wall
				if clock == "monotonic" {
					moving = &now.Now
				}
				*moving = moving.Add(session.PresenceTTL - time.Second)
				if left := room.prune(now); left != time.Second {
					t.Fatalf("next expiry in %v, want 1s", left)
				}
				*moving = moving.Add(time.Second)
				room.prune(now)
				other := enterRoom(t, s, v, "", "Sam", "", 200)
				expectParticipants(t, other, session.Participant{Name: "Sam", Self: true})
				enterRoom(t, s, v, "", "", joined.Lease, 409)
			})
		})
	}
}

func TestPresenceCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSite(t)
		v := getView(t, s)
		first := enterRoom(t, s, v, "", "One", "", 200)
		second := enterRoom(t, s, v, "", "Two", "", 200)
		for i := 2; i < session.MaxParticipants; i++ {
			enterRoom(t, s, v, "", "Jo", "", 200)
		}
		enterRoom(t, s, v, "", "Excess", "", 429)
		if getView(t, s).Markdown != source {
			t.Fatal("full presence blocked ordinary reading")
		}
		time.Sleep(59 * time.Second)
		current := enterRoom(t, s, v, "", "", first.Lease, 200)
		if len(current.Participants) != session.MaxParticipants || slices.Contains(current.Participants, session.Participant{Name: "Excess"}) {
			t.Fatal("full list was truncated or replaced a current participant")
		}
		leavePresence(t, s, v, nil, second.Lease, 200)
		enterRoom(t, s, v, "", "New", "", 200)
		enterRoom(t, s, v, "", "Waiting", "", 429)
		time.Sleep(time.Second)
		expectParticipants(t, enterRoom(t, s, v, "", "Waiting", "", 200),
			session.Participant{Name: "New"}, session.Participant{Name: "One"}, session.Participant{Name: "Waiting", Self: true})
	})
}

func TestPresenceStrictRequests(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	joined := enterRoom(t, s, v, "", "Private name", "", 200)
	prefix := fmt.Sprintf(`{"instance":%q,"document_id":"",`, v.Instance)
	join := `"op":"join","name":"Guest"`
	refresh := `"op":"refresh","lease":"` + joined.Lease + `"`
	post := func(body string) *http.Request { return browserPost(s, "/api/presence", body, nil) }
	for _, body := range []string{
		`{"document_id":"",` + join + `}`, fmt.Sprintf(`{"instance":%q,`, v.Instance) + join + `}`,
		prefix + join + `,"document_id":""}`, prefix + join + `,"lease":""}`, prefix + join + `,"expected_actor":{}}`,
		prefix + join + `,"draft":"unsent"}`, prefix + join + `} {}`, prefix + `"op":"list"}`,
		prefix + `"op":"join","name":""}`, prefix + `"op":"join","name":"Jo\nLee"}`,
		prefix + `"op":"join","name":"` + strings.Repeat("é", session.MaxPresenceName/2+1) + `"}`,
		prefix + `"op":"leave"}`, prefix + `"op":"refresh","lease":"short"}`,
		prefix + refresh + `,"name":""}`, prefix + refresh + `,"expected_actor":{}}`,
	} {
		w := request(t, s, post(body), 400)
		if strings.Contains(w.Body.String(), joined.Lease) || strings.Contains(w.Body.String(), "Private name") {
			t.Fatal("invalid request disclosed participation")
		}
	}
	valid := prefix + join + `}`
	request(t, s, post(valid+strings.Repeat(" ", session.MaxPresenceRequest-len(valid)+1)), 413)
	r := post(valid)
	r.Header.Set("Content-Type", "text/plain")
	request(t, s, r, 415)
	expectParticipants(t, enterRoom(t, s, v, "", "", joined.Lease, 200), session.Participant{Name: "Private name", Self: true})
}

func TestPresenceQuietReview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSite(t)
		v := getView(t, s)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := httptest.NewRecorder()
		go s.ServeHTTP(events, httptest.NewRequestWithContext(ctx, "GET", s.origin+"/api/events", nil))
		synctest.Wait()
		initial := events.Body.String()
		document := func() string {
			return request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 200).Body.String()
		}
		before := document()
		name := strings.Repeat("<", session.MaxPresenceName)
		joined := enterRoom(t, s, v, "", name, "", 200)
		enterRoom(t, s, v, "", "", joined.Lease, 200)
		if document() != before {
			t.Fatal("ordinary snapshot disclosed presence")
		}
		leavePresence(t, s, v, nil, joined.Lease, 200)
		time.Sleep(time.Second)
		synctest.Wait()
		if initial == "" || events.Body.String() != initial {
			t.Fatal("presence caused a document notification")
		}
		if _, err := os.Stat(s.path + ".doct.json"); !os.IsNotExist(err) {
			t.Fatalf("presence created a review: %v", err)
		}
		if data, err := os.ReadFile(s.path); err != nil || string(data) != source {
			t.Fatal("presence changed the document")
		}
	})
}

// A renewal after a discussion change may validate that version once. Even
// though workspace requests obtain fresh stores, the next reviewers should
// not pay for decoding every message again.
func TestPresenceRenewalCost(t *testing.T) {
	for _, mode := range []string{"single", "workspace"} {
		t.Run(mode, func(t *testing.T) {
			ws := serveReviews(t, false)
			path := filepath.Join(ws.root, "a/notes.md")
			s, route := ws.site, "/d/A/api/presence"
			if mode == "single" {
				s, route = newHandler(path, s.host), "/api/presence"
			}
			v := session.View{Instance: s.instance, DocumentID: "A"}
			contact := func(body string) *httptest.ResponseRecorder {
				return request(t, s, browserPost(s, route, body, nil), 200)
			}
			var joined session.PresenceResult
			if err := json.Unmarshal(contact(roomBody(t, v, "Jo", "")).Body.Bytes(), &joined); err != nil {
				t.Fatal(err)
			}
			body := roomBody(t, v, "", joined.Lease)
			renew := func() { contact(body) }
			small := testing.AllocsPerRun(3, renew)

			file, err := review.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			for range 64 {
				if err := file.Threads[0].Reply("Lee", strings.Repeat("x", 512)); err != nil {
					t.Fatal(err)
				}
			}
			data, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
				t.Fatal(err)
			}
			large := testing.AllocsPerRun(3, renew) // warm-up includes the changed version
			t.Logf("allocations/renewal: one message %.0f, 65 messages %.0f", small, large)
			if large > small+100 {
				t.Fatal("renewal cost scaled with discussion length")
			}
		})
	}
}

func TestPresenceProtectedClients(t *testing.T) {
	s, users := sharedSite(t)
	c := login(t, s, users.commenter, nil)
	v := snapshot(t, s, "", c)
	observer := snapshot(t, s, users.reader, nil)
	terminal := snapshot(t, s, users.commenter, nil)
	join := roomBody(t, v, "", "")
	request(t, s, browserPost(s, "/api/presence", roomBody(t, v, "Impostor", ""), c), 400)
	changed := v
	changed.Actor = observer.Actor
	request(t, s, browserPost(s, "/api/presence", roomBody(t, changed, "", ""), c), 409)
	tab := func() string {
		t.Helper()
		w := request(t, s, browserPost(s, "/api/presence", join, c), 200)
		var result session.PresenceResult
		if strictjson.Decode(w.Body.Bytes(), &result, nil) != nil || !session.ValidPresenceLease(result.Lease) {
			t.Fatal("unexpected private data or invalid lease in protected reply")
		}
		expectParticipants(t, result, session.Participant{Name: v.Actor.Name, Self: true})
		return result.Lease
	}
	first, second := tab(), tab()
	if first == second {
		t.Fatal("tabs sharing one login received the same lease")
	}
	// Even a different valid login for the same account cannot use this lease.
	enterRoom(t, s, terminal, users.commenter, "", first, 409)
	peer := enterRoom(t, s, terminal, users.commenter, "", "", 200)
	expectParticipants(t, peer, session.Participant{Name: v.Actor.Name, Self: true})
	watch := enterRoom(t, s, observer, users.reader, "", "", 200)
	me := session.Participant{Name: observer.Actor.Name, Self: true}
	other := session.Participant{Name: v.Actor.Name}
	expectParticipants(t, watch, other, me)
	leavePresence(t, s, v, c, first, 200)
	leavePresence(t, s, v, c, second, 200)
	expectParticipants(t, enterRoom(t, s, observer, users.reader, "", watch.Lease, 200), other, me)
	request(t, s, bearer(leaveRequest(t, s, terminal, nil, peer.Lease), users.commenter), 200)
	expectParticipants(t, enterRoom(t, s, observer, users.reader, "", watch.Lease, 200), me)
}

func TestPresenceRevokedDuringRefresh(t *testing.T) {
	for _, reason := range []string{"logout", "replacement", "expiry"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, users := sharedSite(t)
				c := login(t, s, users.commenter, nil)
				if reason == "expiry" {
					s.access.logins[c.Value].expires = time.Now().Add(time.Second)
				}
				v := snapshot(t, s, "", c)
				other := snapshot(t, s, users.reader, nil)
				joined := request(t, s, browserPost(s, "/api/presence", roomBody(t, v, "", ""), c), 200)
				var result session.PresenceResult
				if err := json.Unmarshal(joined.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				watch := enterRoom(t, s, other, users.reader, "", "", 200)
				refresh := roomBody(t, v, "", result.Lease)
				r := browserPost(s, "/api/presence", "", c)
				reader, writer := io.Pipe()
				r.Body = reader
				w := httptest.NewRecorder()
				go func() {
					defer reader.Close()
					s.ServeHTTP(w, r)
				}()
				synctest.Wait() // authenticated, but still reading the request
				switch reason {
				case "logout":
					request(t, s, browserPost(s, "/api/logout", `{}`, c), 200)
				case "replacement":
					next := login(t, s, users.commenter, c)
					newView := snapshot(t, s, "", next)
					request(t, s, browserPost(s, "/api/presence", roomBody(t, newView, "", result.Lease), next), 409)
				case "expiry":
					time.Sleep(time.Second)
				}
				expectParticipants(t, enterRoom(t, s, other, users.reader, "", watch.Lease, 200), session.Participant{Name: other.Actor.Name, Self: true})
				if _, err := io.WriteString(writer, refresh); err != nil {
					t.Fatal(err)
				}
				writer.Close()
				synctest.Wait()
				if w.Code != 401 || strings.Contains(w.Body.String(), other.Actor.Name) || strings.Contains(w.Body.String(), result.Lease) {
					t.Fatalf("in-flight renewal survived session loss: HTTP %d", w.Code)
				}
			})
		})
	}
}
