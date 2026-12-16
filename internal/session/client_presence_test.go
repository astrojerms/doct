package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testLease       = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	presenceBinding = `"instance":"live","document_id":""`
	presenceLeave   = `{` + presenceBinding + `}`
	presenceList    = `{` + presenceBinding + `,"lease":"` + testLease + `","participants":[{"name":"Jo","self":true},{"name":"Jo","self":false}]}`
)

func presenceHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
}

func TestPresenceSendsOnlyExplicitParticipation(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/api/presence" || r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("presence was not a standalone anonymous JSON POST")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		i := calls.Add(1)
		if doc, ok := body["document_id"]; !ok || doc != "" || body["instance"] != "live" || len(body) != 4 || i > 3 || body["op"] != []string{"join", "refresh", "leave"}[i-1] {
			t.Error("missing empty document precondition, extra request data or unexpected replay")
		}
		if i == 1 && body["name"] != "Jo" || i > 1 && body["lease"] != testLease {
			t.Error("wrong participation evidence")
		}
		presenceHeaders(w)
		if i == 3 {
			io.WriteString(w, presenceLeave)
		} else {
			io.WriteString(w, presenceList)
		}
	}))
	defer s.Close()
	v := View{Instance: "live", Markdown: "private", Revision: "before", Path: "notes.md", Presentation: &Presentation{SubmissionKey: "private"}}
	for _, input := range []struct{ op, name, lease string }{
		{"join", "\x1b[1m", ""}, {"join", "Jo\u202e", ""}, {"join", "\u2002Jo", ""}, {"join", strings.Repeat("é", 129), ""},
		{"join", "Jo", testLease}, {"refresh", "Jo", ""}, {"leave", "Jo", strings.ToUpper(testLease)}, {"list", "Jo", testLease},
	} {
		if _, err := Presence(t.Context(), s.URL, v, input.op, input.name, input.lease); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid %s: %v", input.op, err)
		}
	}
	for _, target := range []string{"private.md", "http://review.example:7331", s.URL + "/?name=Jo"} {
		if _, err := Presence(t.Context(), target, v, "join", "Jo", ""); err == nil {
			t.Error("accepted a non-session target")
		}
	}
	var lease string
	for _, op := range []string{"join", "refresh", "leave"} {
		r, err := Presence(t.Context(), s.URL, v, op, "Jo", lease)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if op == "leave" {
			if r.Participants != nil || r.Lease != "" {
				t.Error("left with a list or lease")
			}
		} else if len(r.Participants) != 2 || !r.Participants[0].Self || r.Participants[1].Self || r.Lease != testLease {
			t.Error("open duplicate names or own entry lost")
		}
		v.Revision = "after"
		lease = r.Lease
	}
}

func TestPresenceAuthenticatedIdentityAndPrivacy(t *testing.T) {
	token := rand.Text() + rand.Text()
	var calls atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req PresenceRequest
		if r.Header.Get("Authorization") != "Bearer "+token || json.NewDecoder(r.Body).Decode(&req) != nil ||
			req.Name != "" || req.ExpectedActor == nil || *req.ExpectedActor != (Actor{Name: "Jo", Role: "reader"}) {
			t.Error("missing bearer or login guard, or sent a display preference")
		}
		presenceHeaders(w)
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, strings.Replace(presenceList, `"Jo","self":false`, `"Lee","self":false`, 1))
		case 2:
			io.WriteString(w, presenceList)
		case 3:
			reflected := fmt.Sprintf(`\u%04x%s`, token[0], token[1:])
			io.WriteString(w, strings.Replace(presenceList, `"Jo","self":false`, `"`+reflected+`","self":false`, 1))
		default:
			t.Error("unexpected protected request")
		}
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", token)
	v := View{Instance: "live", Actor: &Actor{Name: "Jo", Role: "reader"}}
	for _, tc := range []struct {
		name string
		want error
	}{
		{"display preference", ErrStale}, {"Jo", nil}, {"Jo", errPresenceResponse}, {"Jo", ErrAccess},
	} {
		r, err := Presence(t.Context(), s.URL, v, "join", tc.name, "")
		if !errors.Is(err, tc.want) || err != nil && (strings.Contains(err.Error(), token) || r.Participants != nil || r.Lease != "") {
			t.Error("failed authenticated list or exposed invalid identity data")
		}
	}
	v.Actor = &Actor{Name: "agent", Role: "reader", Agent: true}
	if _, err := Presence(t.Context(), s.URL, v, "join", "agent", ""); !errors.Is(err, ErrDenied) {
		t.Errorf("agent join: %v", err)
	}
}

func TestPresenceRejectsMalformedAndMisdirectedResponses(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	bad := []string{
		strings.Replace(presenceList, `,"document_id":""`, "", 1),
		strings.Replace(presenceList, `"document_id":""`, `"document_id":"other"`, 1),
		strings.Replace(presenceList, `"live"`, `"other"`, 1),
		strings.Replace(presenceList, `"live"`, `"other","instance":"live"`, 1),
		strings.Replace(presenceList, `"Jo"`, `"Lee"`, 1),
		strings.Replace(presenceList, `"Jo"`, `"Jo","role":"reader"`, 1),
		strings.Replace(presenceList, `"name"`, `"Name"`, 1),
		strings.Replace(presenceList, `,"self":false`, "", 1),
		strings.Replace(presenceList, `false`, `null`, 1),
		strings.Replace(presenceList, `false`, `true`, 1),
		strings.Replace(presenceList, `true`, `false`, 1),
		strings.Replace(presenceList, testLease, strings.Repeat("b", 64), 1),
		strings.Replace(presenceList, `]}`, strings.Repeat(`,{"name":"Jo","self":false}`, MaxParticipants-1)+`]}`, 1),
		presenceList + `{}`, presenceList + strings.Repeat(" ", MaxPresenceResponse),
	}
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presenceHeaders(w)
		i := int(n.Add(1)) - 1
		switch i {
		case len(bad):
			w.Header().Del("Cache-Control")
		case len(bad) + 1:
			w.Header().Set("Content-Type", "text/plain")
		case len(bad) + 2: // Leave must not return participation evidence.
		default:
			w.(http.Flusher).Flush() // No declared size, including for the oversized list.
			io.WriteString(w, bad[i])
			return
		}
		io.WriteString(w, presenceList)
	}))
	defer s.Close()
	for i := range len(bad) + 3 {
		op := "refresh"
		if i == len(bad)+2 {
			op = "leave"
		}
		r, err := Presence(t.Context(), s.URL, View{Instance: "live"}, op, "Jo", testLease)
		if !errors.Is(err, errPresenceResponse) || r.Lease != "" || r.Participants != nil {
			t.Errorf("case %d accepted invalid %s response", i, op)
		}
	}
}

func TestPresenceInterruptionsAndRedirects(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for status, want := range map[int]error{307: ErrAccess, 401: ErrAccess, 403: ErrDenied, 404: ErrDocumentUnavailable, 409: ErrStale, 429: ErrPresenceFull, 503: ErrPresenceInterrupted, 200: ErrPresenceInterrupted} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var count atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				presenceHeaders(w)
				w.Header().Set("Location", "/other")
				w.Header().Set("Content-Length", "9000")
				w.WriteHeader(status)
				io.WriteString(w, `{"error":"`+testLease+`"}`)
			}))
			defer s.Close()
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := Presence(ctx, s.URL, View{Instance: "live"}, "refresh", "Jo", testLease); !errors.Is(err, context.Canceled) {
				t.Errorf("canceled request: %v", err)
			}
			_, err := Presence(t.Context(), s.URL, View{Instance: "live"}, "refresh", "Jo", testLease)
			if !errors.Is(err, want) || strings.Contains(err.Error(), testLease) || count.Load() != 1 {
				t.Error("wrong status, reflected private evidence or replayed request")
			}
		})
	}
}
