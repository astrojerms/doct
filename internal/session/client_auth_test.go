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
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredentialOriginMatch(t *testing.T) {
	token := rand.Text() + rand.Text()
	t.Setenv("DOCT_TOKEN", token)
	const target = "https://review.example:8443"
	for _, origin := range []string{
		"", "http://review.example:8443", "https://review.example", "https://review.example:8444",
		target + "/path", target + "?", target + "#", target + "/%2f", "https://review.example.:8443",
		"https://review.example:8443@localhost", "https://" + token + "@review.example:8443",
		"https://review.example.other:8443", "https://notreview.example:8443",
	} {
		t.Setenv("DOCT_ORIGIN", origin)
		if _, err := remoteFor(target); !errors.Is(err, ErrAccess) || strings.Contains(err.Error(), token) {
			t.Fatal("mismatched or malformed credential origin was not safely rejected")
		}
	}
	for _, invalid := range []string{
		"http://localhost", "https://localhost:", "https://localhost:0", "https://localhost:4430/extra",
		"https://localhost:0443", "https://localhost:65536", "https://localhost?token=x", "https://localhost#",
		"https://user@localhost", "https://[::1%25lo]", "https://[example]", "https://::1", "https://127.1",
		"https://bad-.example", "https://bad..example", "https://.example", "https://né.example",
	} {
		t.Setenv("DOCT_ORIGIN", invalid)
		if _, err := remoteFor(invalid); err == nil {
			t.Errorf("accepted malformed HTTPS origin %q", invalid)
		}
	}
	secretHost := "https://" + token + ".example"
	for _, pair := range [][2]string{{secretHost, strings.ToLower(secretHost)}, {strings.ToLower(secretHost), secretHost}} {
		t.Setenv("DOCT_ORIGIN", pair[0])
		if _, err := remoteFor(pair[1]); !errors.Is(err, ErrAccess) || strings.Contains(err.Error(), token) {
			t.Fatal("a secret used as a hostname could reach DNS or output")
		}
	}
	t.Setenv("DOCT_ORIGIN", "https://review.example")
	if _, err := remoteFor("https://review.example:443"); err == nil {
		t.Fatal("explicit port was not bound to the configured authority")
	}
	for _, origin := range []string{target, "https://localhost", "https://[::1]:8443", "https://127.0.0.1"} {
		t.Setenv("DOCT_ORIGIN", strings.ToUpper(origin)+"/")
		if _, err := remoteFor(origin); err != nil {
			t.Errorf("equivalent HTTPS root %q: %v", origin, err)
		}
	}
}

func TestBadCredentialsNeverReachServerOrAffectFiles(t *testing.T) {
	var requests atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	plain := httptest.NewServer(handler)
	defer plain.Close()
	secure := trustedServer(t, handler)
	token := rand.Text() + rand.Text()
	for _, tc := range []struct{ target, origin, token string }{
		{plain.URL, plain.URL, token}, {plain.URL, secure.URL, token},
		{secure.URL, "https://localhost", token}, {secure.URL, "", token}, {secure.URL, secure.URL, ""},
		{secure.URL, secure.URL, token[:31]}, {secure.URL, secure.URL, token + "\r\nX-Test: bad"},
		{secure.URL, secure.URL, token + " "}, {secure.URL, secure.URL, token + "é"},
		{secure.URL, secure.URL, strings.Repeat("a", 1025)},
	} {
		t.Setenv("DOCT_ORIGIN", tc.origin)
		t.Setenv("DOCT_TOKEN", tc.token)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		_, readErr := Read(ctx, tc.target)
		_, writeErr := Apply(ctx, tc.target, Action{Op: "init", Revision: "r", Instance: "i"})
		watchErr := Watch(ctx, tc.target, func() { t.Error("unexpected notification") })
		cancel()
		for _, err := range []error{readErr, writeErr, watchErr} {
			if !errors.Is(err, ErrAccess) || tc.token != "" && strings.Contains(err.Error(), tc.token) {
				t.Fatal("invalid credentials were not safely rejected")
			}
		}
	}
	if requests.Load() != 0 {
		t.Fatal("a configuration error allowed a request to leave the client")
	}
	path := filepath.Join(t.TempDir(), "local.md")
	if err := os.WriteFile(path, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Apply(t.Context(), path, Action{Op: "highlight", Quote: "local", Author: "Local"})
	if err != nil || result.Thread.Author != "Local" {
		t.Fatalf("file review must not depend on session credentials: %v", err)
	}
}

// Only trust this loopback server, without modifying the process's root pool.
func trustedServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	previous := sharedTransport
	sharedTransport = s.Client().Transport.(*http.Transport)
	t.Cleanup(func() {
		sharedTransport = previous
		s.Close()
	})
	return s
}

func TestAuthenticatedOperations(t *testing.T) {
	token := rand.Text() + rand.Text()
	var reads, posts, events atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Header.Get("Authorization") != "Bearer "+token || r.URL.RawQuery != "" {
			t.Error("expected TLS and exactly the configured bearer credential in a header")
		}
		switch r.URL.Path {
		case "/api/document":
			reads.Add(1)
			if r.Header.Get("Doct-View") != "source" {
				t.Error("protected client requested browser markup and images")
			}
			// Older single-document servers still include HTML.
			fmt.Fprint(w, `{"instance":"server","revision":"current","actor":{"name":"Alice","role":"editor"},"threads":[],"html":"<p>preview</p>"}`)
		case "/api/threads":
			posts.Add(1)
			data, err := io.ReadAll(r.Body)
			var a Action
			if err != nil || json.Unmarshal(data, &a) != nil || a.Instance != "server" || a.Author != "" ||
				strings.Contains(string(data), token) || strings.Contains(string(data), "Fake") {
				t.Error("missing instance guard or credential/author leaked into action")
			}
			if a.Revision == "selected" {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"error":"stale revision: changed to current"}`)
				return
			}
			if a.Revision != "current" {
				t.Error("missing fetched revision")
			}
			fmt.Fprint(w, `{"revision":"current","document_id":"d","thread":{"id":"t","author":"Alice"}}`)
		case "/api/events":
			events.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: connected\n\n")
		default:
			t.Error("unexpected session endpoint")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Setenv("DOCT_ORIGIN", s.URL+"/")
	t.Setenv("DOCT_TOKEN", token)
	view, err := Read(t.Context(), s.URL)
	if err != nil || view.Actor == nil || *view.Actor != (Actor{Name: "Alice", Role: "editor"}) {
		t.Fatalf("wrong verified actor: %v", err)
	}
	a := Action{Op: "comment", Quote: "passage", Body: "hello", Author: "Fake", Revision: "selected"}
	if _, err := Apply(t.Context(), s.URL, a); !errors.Is(err, ErrStale) || !strings.Contains(err.Error(), "current") {
		t.Fatalf("explicit revision was not preserved: %v", err)
	}
	a.Revision = ""
	if result, err := Apply(t.Context(), s.URL, a); err != nil || result.Thread.Author != "Alice" {
		t.Fatalf("unguarded write did not use authenticated actor: %v", err)
	}
	a.Revision, a.Instance = view.Revision, view.Instance
	if _, err := Apply(t.Context(), s.URL, a); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := Watch(ctx, s.URL, cancel); !errors.Is(err, context.Canceled) {
		t.Fatalf("stream did not deliver authenticated event: %v", err)
	}
	if reads.Load() != 3 || posts.Load() != 3 || events.Load() != 1 {
		t.Errorf("unexpected guard refresh or replay: reads %d, writes %d, streams %d", reads.Load(), posts.Load(), events.Load())
	}
}

func TestProtectedAddressChecksAuthorBeforePosting(t *testing.T) {
	var posts atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, `{"instance":"live","document_id":"A","path":"x.md","revision":"r","actor":{"name":"sam","role":"commenter","agent":true},"threads":[]}`)
			return
		}
		posts.Add(1)
		var a Action
		if json.NewDecoder(r.Body).Decode(&a) != nil || a.Author != "" || a.Instance != "live" {
			t.Error("address sent a display author or lost the authenticated instance")
		}
		w.WriteHeader(http.StatusConflict)
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	ctx := t.Context()
	w, err := ConnectWorkspace(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := w.Bind("A")
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, apply := range []func(Action) (Result, error){
		func(a Action) (Result, error) { return Apply(ctx, s.URL, a) },
		func(a Action) (Result, error) { return doc.Apply(ctx, v, a) },
	} {
		posts.Store(0)
		a := Action{Op: "address", ID: "t", MessageID: "m", Revision: "r", Guard: "g", Body: "checked", Author: "Sam"}
		if _, err := apply(a); !errors.Is(err, ErrDenied) || posts.Load() != 0 {
			t.Errorf("author mismatch: %v, %d posts", err, posts.Load())
		}
		a.Author = "sam"
		if _, err := apply(a); !errors.Is(err, ErrStale) || posts.Load() != 1 {
			t.Errorf("matched author: %v, %d posts", err, posts.Load())
		}
	}
}

func TestSharedSessionRefusesUntrustedCertificate(t *testing.T) {
	var requests atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer s.Close()
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	if _, err := Read(t.Context(), s.URL); !errors.Is(err, ErrAccess) || !strings.Contains(err.Error(), "certificate") || requests.Load() != 0 {
		t.Fatalf("expected certificate rejection before authentication: %v", err)
	}
}

func TestSharedSessionNoRedirectOrCredentialEcho(t *testing.T) {
	token := rand.Text() + rand.Text()
	var status, forwarded atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			forwarded.Add(1)
		}
		w.Header().Set("Location", "/other")
		w.WriteHeader(int(status.Load()))
		json.NewEncoder(w).Encode(map[string]string{"error": r.Header.Get("Authorization")})
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", token)
	for _, code := range []int{307, 401, 403, 400} {
		status.Store(int32(code))
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		_, readErr := Read(ctx, s.URL)
		_, writeErr := Apply(ctx, s.URL, Action{Op: "init", Revision: "r", Instance: "i"})
		watchErr := Watch(ctx, s.URL, func() { t.Error("unexpected event") })
		cancel()
		for _, err := range []error{readErr, writeErr, watchErr} {
			if err == nil || strings.Contains(err.Error(), token) || errors.Is(err, ErrAccess) != (code != 400) {
				t.Fatalf("unsafe response to HTTP %d", code)
			}
		}
	}
	if forwarded.Load() != 0 {
		t.Fatal("a session request followed a redirect")
	}
}

func TestSharedSessionRequiresAuthenticatedSnapshot(t *testing.T) {
	var posts atomic.Int32
	var actor atomic.Value
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		fmt.Fprintf(w, `{"revision":"r","instance":"i","threads":[],"actor":%s}`, actor.Load())
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	token := rand.Text() + rand.Text()
	t.Setenv("DOCT_TOKEN", token)
	for _, invalid := range []string{
		`null`, `{"role":"editor"}`, `{"name":"Alice","role":"owner"}`,
		`{"name":"Alice","role":"proposer"}`, `{"name":"Alice","role":"commenter","source_write":true}`,
		`{"name":"bot","role":"editor","agent":true}`, `{"name":"bot","role":"proposer","agent":true,"source_write":true}`,
		`{"name":"@bot","role":"reader","agent":true}`, `{"name":"` + token + `","role":"reader"}`,
	} {
		actor.Store(invalid)
		if _, err := Read(t.Context(), s.URL); !errors.Is(err, ErrAccess) {
			t.Error("accepted snapshot without a valid session identity")
		}
		if _, err := Apply(t.Context(), s.URL, Action{Op: "init"}); !errors.Is(err, ErrAccess) || posts.Load() != 0 {
			t.Error("accepted write guard without a valid session identity")
		}
	}
}
