package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestShutdownDuringAccept(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "finished")
	}))
	drainOnShutdown(ctx, s.Config)
	// Hold the last connection between Accept and StateNew until the
	// shutdown hook has closed the first, still silent, TLS preconnect.
	pause, accepted := make(chan struct{}), make(chan struct{})
	s.Config.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		select {
		case <-pause:
			close(accepted)
			<-release
		default:
		}
		return ctx
	}
	s.StartTLS()
	defer s.Close()
	defer resume()
	deadline := time.Now().Add(3 * time.Second)
	dial := func() net.Conn {
		t.Helper()
		d := net.Dialer{Deadline: deadline}
		c, err := d.Dial("tcp", s.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		return c
	}
	preconnect := dial()
	s.Client().Timeout = time.Until(deadline)
	resp, err := s.Client().Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	close(pause)
	late := dial()
	shutdown, stop := context.WithDeadline(t.Context(), deadline)
	defer stop()
	select {
	case <-accepted:
	case <-shutdown.Done():
		t.Fatal("last connection not accepted")
	}
	cancel()
	done := make(chan error, 1)
	go func() { done <- s.Config.Shutdown(shutdown) }()
	var b [1]byte
	if _, err := preconnect.Read(b[:]); err != io.EOF {
		t.Fatalf("waiting for preconnect closure: %v", err)
	}
	resume()
	if _, err := late.Read(b[:]); err != io.EOF {
		t.Fatalf("waiting for late connection closure: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "finished" {
		t.Fatalf("in-flight response: %q, %v", body, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestCancelBeforeRequestDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("dispatched a request after cancellation")
	}))
	drainOnShutdown(ctx, s.Config)
	s.Start()
	defer s.Close()
	// The listener can still be running between cancellation and Shutdown.
	cancel()
	s.Client().Timeout = 3 * time.Second
	if resp, err := s.Client().Get(s.URL); err == nil {
		resp.Body.Close()
		t.Errorf("received %s after cancellation", resp.Status)
	}
}
