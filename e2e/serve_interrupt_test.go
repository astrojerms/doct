package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestServeInterruptWithPreconnect(t *testing.T) {
	d := newDraft(t, "Discuss this.")
	var interrupted time.Time
	var posted response
	// serve sends SIGINT on subtest cancellation and waits for a clean exit
	// in cleanup. Keep the client sockets open until that wait finishes.
	if !t.Run("drain", func(server *testing.T) {
		base := d.serve(server)
		addr := strings.TrimPrefix(base, "http://")
		dial := func() net.Conn {
			server.Helper()
			conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
			if err != nil {
				server.Fatal(err)
			}
			t.Cleanup(func() { conn.Close() })
			if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
				server.Fatal(err)
			}
			return conn
		}
		// The subsequent requests ensure the server has accepted the earlier
		// browser preconnect, which never sends any HTTP bytes.
		preconnect := dial()
		keepAlive := dial()
		if _, err := fmt.Fprintf(keepAlive, "GET /api/document HTTP/1.1\r\nHost: %s\r\n\r\n", addr); err != nil {
			server.Fatal(err)
		}
		readJSON := func(r *bufio.Reader, dst *response) *http.Response {
			server.Helper()
			res, err := http.ReadResponse(r, nil)
			if err != nil {
				server.Fatal(err)
			}
			defer res.Body.Close()
			if err := json.NewDecoder(res.Body).Decode(dst); err != nil || res.StatusCode != http.StatusOK {
				server.Fatalf("%s: %+v (%v)", res.Status, dst, err)
			}
			return res
		}
		var view response
		idle := bufio.NewReader(keepAlive)
		if readJSON(idle, &view).Close {
			server.Fatal("document request did not leave a keep-alive connection")
		}

		// 100 Continue proves the handler is already reading this write.
		active := dial()
		body := fmt.Sprintf(`{"op":"highlight","quote":"this","author":"Pat","revision":%q}`, view.Revision)
		if _, err := fmt.Fprintf(active, "POST /api/threads HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", addr, len(body)); err != nil {
			server.Fatal(err)
		}
		r := bufio.NewReader(active)
		res, err := http.ReadResponse(r, nil)
		if err != nil {
			server.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusContinue {
			server.Fatalf("expected 100 Continue, got %s", res.Status)
		}
		server.Cleanup(func() {
			// Shutdown closes idle keep-alives. Only then finish the active
			// request, so an indiscriminate socket close cannot pass.
			if _, err := idle.ReadByte(); err != io.EOF {
				server.Fatalf("waiting for keep-alive shutdown: %v", err)
			}
			if _, err := io.WriteString(active, body); err != nil {
				server.Fatal(err)
			}
			readJSON(r, &posted)
			var b [1]byte
			if _, err := preconnect.Read(b[:]); err != io.EOF {
				server.Fatalf("waiting for preconnect shutdown: %v", err)
			}
		})
		interrupted = time.Now()
	}) {
		return
	}
	if elapsed := time.Since(interrupted); elapsed >= 3*time.Second {
		t.Fatalf("interrupt took %v with an unused browser connection", elapsed)
	}
	got := d.json(t, "threads", path, "--json")
	if posted.Thread.ID == "" || len(got.Threads) != 1 || got.Threads[0].ID != posted.Thread.ID {
		t.Fatalf("in-flight highlight %q not saved exactly once: %+v", posted.Thread.ID, got.Threads)
	}
	got.Threads[0].attached(t, 8, "this")
}
