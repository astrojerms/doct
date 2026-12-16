//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/session"
)

// Keep both ends of net/http inside synctest. A pipe has no kernel send
// buffer, so pacing body reads also exercises blocked writes deterministically.
type snapshotListener struct {
	incoming chan net.Conn
	once     sync.Once
}

func (l *snapshotListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7331}
}
func (l *snapshotListener) Close() error { l.once.Do(func() { close(l.incoming) }); return nil }
func (l *snapshotListener) Accept() (net.Conn, error) {
	c, ok := <-l.incoming
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}

// Unlike a blocked HTTP/2 stream, a stuck socket can't even carry a reset.
// Pause the transport itself after the handshake and response headers.
type pausedSnapshotConn struct {
	net.Conn
	remaining int
}

func (c *pausedSnapshotConn) Read(p []byte) (int, error) {
	if c.remaining <= 0 {
		time.Sleep(time.Minute)
		c.remaining = 1 << 20
	}
	n, err := c.Conn.Read(p)
	c.remaining -= n
	return n, err
}

func TestSnapshotDelivery(t *testing.T) {
	for _, protocol := range []string{"http1", "https2"} {
		modes := []string{"progress", "source", "stalled", "ceiling"}
		if protocol == "https2" {
			modes = append(modes, "revoked", "unbound", "socket")
		}
		for _, mode := range modes {
			t.Run(protocol+"/"+mode, func(t *testing.T) {
				// Go 1.25 net/http pools HTTP/2 write-completion channels
				// across servers. A channel created in one synctest bubble
				// panics in another, even across -count runs. Give each
				// HTTP/2 case its own pool without changing the transport.
				const child = "DOCT_TEST_SNAPSHOT_CHILD"
				if protocol == "https2" && os.Getenv(child) != "1" {
					pattern := "^" + strings.ReplaceAll(t.Name(), "/", "$/^") + "$"
					cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run="+pattern)
					cmd.Env = append(os.Environ(), child+"=1")
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("HTTP/2 snapshot: %v\n%s", err, out)
					}
					return
				}
				synctest.Test(t, func(t *testing.T) { testSnapshotDelivery(t, protocol, mode) })
			})
		}
	}
}

func testSnapshotDelivery(t *testing.T, protocol, mode string) {
	var s *site
	var secure *tls.Config
	var cookie *http.Cookie
	var token string
	if protocol == "https2" {
		secure = &tls.Config{NextProtos: []string{"h2"}}
	}
	switch {
	case mode == "unbound":
		s = newSite(t)
		initial, err := session.LocalApply(s.path, session.Action{Op: "init"})
		if err != nil {
			t.Fatal(err)
		}
		token = rand.Text() + rand.Text()
		startProtected(t, s, fmt.Sprintf(`{"agents":[{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"reader"}]}]}`, token, initial.DocumentID))
	case secure != nil:
		var users credentials
		s, users = sharedSite(t)
		cookie = login(t, s, users.reader, nil)
	default:
		s = newSite(t)
	}
	image, err := asset.Decode([]byte(`<svg width="100" height="20"><text>` + strings.Repeat("x", 48<<10) + `</text></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	s.images = asset.Set{"plan.svg": image}
	copies := 8
	if mode == "ceiling" {
		copies = 32
	}
	text := strings.Repeat("![Design](plan.svg)\n\n", copies)
	if mode == "source" {
		text = strings.Repeat("x", 512<<10)
	}
	if err := os.WriteFile(s.path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	l := &snapshotListener{incoming: make(chan net.Conn)}
	var handler http.Handler = s
	done := make(chan struct{})
	if mode == "socket" {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(done)
			s.ServeHTTP(w, r)
		})
	}
	ts := &httptest.Server{Listener: l, Config: httpServer(t.Context(), handler, secure), EnableHTTP2: secure != nil}
	if secure != nil {
		ts.StartTLS()
	} else {
		ts.Start()
	}
	defer ts.Close()
	transport := ts.Client().Transport.(*http.Transport)
	transport.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10}
	var dials atomic.Int32
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		server, client := net.Pipe()
		dials.Add(1)
		l.incoming <- server
		if mode == "socket" {
			return &pausedSnapshotConn{client, 32 << 10}, nil
		}
		return client, nil
	}
	get := func(key string) *http.Response {
		t.Helper()
		r, err := http.NewRequest("GET", ts.URL+"/api/document", nil)
		if err != nil {
			t.Fatal(err)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if token != "" {
			bearer(r, token)
		}
		if mode == "source" {
			r.Header.Set("Doct-View", "source")
		}
		if key != "" {
			r.Header.Set("Doct-Article", key)
		}
		res, err := ts.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 || (res.ProtoMajor == 2) != (secure != nil) {
			t.Fatalf("unexpected %s %s", res.Proto, res.Status)
		}
		return res
	}
	res := get("")
	defer res.Body.Close()
	key := res.Header.Get("Doct-Article")
	switch mode {
	case "socket":
		time.Sleep(40 * time.Second)
		select {
		case <-done:
		default:
			t.Error("a stuck socket still holds the snapshot handler")
		}
	case "stalled":
		time.Sleep(31 * time.Second)
	case "revoked", "unbound":
		path := s.path + ".doct.json"
		if mode == "revoked" {
			path = s.access.policy.path
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
	var body bytes.Buffer
	start := time.Now()
	for {
		_, err = io.CopyN(&body, res.Body, 32<<10)
		if err != nil {
			break
		}
		if mode == "progress" || mode == "ceiling" || mode == "source" {
			time.Sleep(8 * time.Second)
		}
	}
	elapsed := time.Since(start)
	if mode != "progress" {
		if err == io.EOF || json.Valid(body.Bytes()) {
			t.Fatalf("unexpected completion after %v (%d bytes)", elapsed, body.Len())
		}
		if mode == "source" && elapsed > time.Minute {
			t.Fatalf("ordinary response lost its original deadline: %v", elapsed)
		}
		if mode == "ceiling" && (elapsed < time.Minute || elapsed > 6*time.Minute) {
			t.Fatalf("progressing but too slow: stopped after %v", elapsed)
		}
		return
	}
	var v session.View
	if err != io.EOF || elapsed <= 30*time.Second || key == "" || json.Unmarshal(body.Bytes(), &v) != nil || v.Markdown != text || strings.Count(v.HTML, image.DataURL()) != copies {
		t.Fatalf("incomplete paced response after %v (%d bytes): %v", elapsed, body.Len(), err)
	}
	if err := os.WriteFile(s.path, []byte("Changed"), 0600); err != nil {
		t.Fatal(err)
	}
	next := get(key)
	defer next.Body.Close()
	var refreshed session.View
	if err := json.NewDecoder(next.Body).Decode(&refreshed); err != nil || dials.Load() != 1 || next.Header.Get("Doct-Article") == key || refreshed.Markdown != "Changed" || !strings.Contains(refreshed.HTML, "Changed") {
		t.Fatalf("stale response on reused connection (%d dials): %v", dials.Load(), err)
	}
}
