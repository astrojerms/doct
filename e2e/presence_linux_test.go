package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func presenceTerminal(t *testing.T, dir, scenario, origin string, auth *accessSession) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "presence.py", binary, dir, scenario, origin)
	if auth != nil {
		cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+auth.commenter, "TEST_ACCESS="+auth.access)
	}
	out, err := cmd.CombinedOutput()
	if auth != nil {
		auth.noSecrets(t, string(out))
	}
	if err != nil {
		t.Fatalf("presence terminal %s: %v\n%s", scenario, err, out)
	}
}

// Only the PTY goes through this proxy. A separate observer talks directly to
// the same doct listener, including when the terminal's connection is down.
func presenceProxy(t *testing.T, origin string, drop func(path string) bool) string {
	t.Helper()
	upstream, err := url.Parse(origin)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(upstream) }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if drop(r.URL.Path) {
			panic(http.ErrAbortHandler)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestPresenceTUIConsent(t *testing.T) {
	d := newDraft(t, "First passage.")
	origin := presenceProxy(t, d.serve(t), func(path string) bool {
		if path != "/api/presence" {
			return false
		}
		t.Error("presence request without consent")
		return true
	})
	presenceTerminal(t, t.TempDir(), "consent", origin, nil)
	thread := d.json(t, "threads", path, "--json").Threads
	if len(thread) != 1 || thread[0].Author != "Jo" || len(thread[0].Messages) != 1 || thread[0].Messages[0].Body != "Still reviewing" {
		t.Fatal("reviewing without joining did not save the expected comment")
	}
}

func TestPresenceTUILocal(t *testing.T) {
	p := newLocalProject(t)
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("local review contacted a listener")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	t.Setenv("DOCT_ORIGIN", trap.URL)
	presenceTerminal(t, p.dir, "local", localPlan, nil)
}

func TestPresenceTUINarrow(t *testing.T) {
	d := newDraft(t, "First passage. Second passage.")
	d.ok(t, "comment", path, "--author", "Lee", "--quote", "First", "--body", "Earlier")
	d.ok(t, "comment", path, "--author", "Lee", "--quote", "Second", "--body", "Later")
	origin := d.serve(t)
	v, err := session.Read(t.Context(), origin)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 15; i++ {
		if _, err := session.Presence(t.Context(), origin, v, "join", fmt.Sprintf("Peer%02d", i), ""); err != nil {
			t.Fatal(err)
		}
	}
	peer, err := session.Presence(t.Context(), origin, v, "join", "You: Eve", "")
	if err != nil {
		t.Fatal(err)
	}
	presenceTerminal(t, t.TempDir(), "narrow", origin, nil)
	fresh, err := session.Presence(t.Context(), origin, v, "refresh", "You: Eve", peer.Lease)
	if err != nil || len(fresh.Participants) != 16 {
		t.Fatalf("after leave: %d participants, %v", len(fresh.Participants), err)
	}
	threads := d.json(t, "threads", path, "--json").Threads
	if len(threads) != 2 || len(threads[0].Messages) != 1 || len(threads[1].Messages) != 2 ||
		threads[1].Messages[1].Body != "Same target" || threads[1].Messages[1].Author != "Jo" {
		t.Fatal("participant list changed the active discussion")
	}
}

func TestPresenceTUILeaveDuringRefresh(t *testing.T) {
	d := newDraft(t, "First passage.")
	d.ok(t, "comment", path, "--author", "Lee", "--quote", "First", "--body", "Earlier")
	var posting atomic.Bool
	proxy := presenceProxy(t, d.serve(t), func(path string) bool {
		switch path {
		case "/api/threads":
			posting.Store(true)
		case "/api/document", "/api/presence":
			// Interrupt both the read after posting and the leave attempt.
			return posting.Load()
		}
		return false
	})
	presenceTerminal(t, t.TempDir(), "leave", proxy, nil)
	threads := d.json(t, "threads", path, "--json").Threads
	if len(threads) != 1 || len(threads[0].Messages) != 2 || threads[0].Messages[1].Body != "Only once" {
		t.Fatal("leaving during refresh lost or replayed a successful reply")
	}
}

func TestPresenceTUIReconnect(t *testing.T) {
	d := newDraft(t, "First passage.")
	origin := d.serve(t)
	v, err := session.Read(t.Context(), origin)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := session.Presence(t.Context(), origin, v, "join", "Departing", "")
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	proxy := presenceProxy(t, origin, func(path string) bool {
		if path != "/api/presence" || requests.Add(1) != 2 { // Let the join through, interrupt the first renewal.
			return false
		}
		if _, err := session.Presence(t.Context(), origin, v, "leave", "Departing", peer.Lease); err != nil {
			t.Error(err)
		}
		if _, err := session.Presence(t.Context(), origin, v, "join", "Arriving", ""); err != nil {
			t.Error(err)
		}
		return true
	})
	presenceTerminal(t, t.TempDir(), "reconnect", proxy, nil)
	fresh, err := session.Presence(t.Context(), origin, v, "join", "Observer", "")
	if err != nil || len(fresh.Participants) != 2 {
		t.Fatalf("after normal quit: %d participants, %v", len(fresh.Participants), err)
	}
	for _, p := range fresh.Participants {
		if !p.Self && p.Name != "Arriving" {
			t.Fatalf("unexpected participant after quit: %q", p.Name)
		}
	}
	d.check(t, false)
}

func TestPresenceTUIAccess(t *testing.T) {
	s := newAccess(t)
	home := t.TempDir()
	s.start(t, "127.0.0.1")
	presenceTerminal(t, home, "revoke", s.base, s)
	// Restoring the file doesn't reactivate this listener. On the new
	// listener the same user and profile have to join explicitly again.
	s.cli(t, s.commenter, false, "read", s.base)
	s.start(t, "127.0.0.1")
	presenceTerminal(t, home, "restore", s.base, s)
	s.check(t, false)
}
