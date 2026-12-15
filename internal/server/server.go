// Package server serves one local review over loopback HTTP or authenticated HTTPS.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

// Config enables HTTPS when Access, Cert and Key are all set. Addr names
// both the local bind address and the public host. No proxy is trusted.
type Config struct {
	Addr, Access, Cert, Key string
}

// Serve calls ready with the session URL after binding and returns nil on
// graceful cancellation. An empty address uses 127.0.0.1:7331.
func Serve(ctx context.Context, path string, config Config, ready func(string)) error {
	if session.Remote(path) {
		return errors.New("serve requires a local document")
	}
	host, addr, auth, secure, err := config.prepare(ctx, path)
	if err != nil {
		return err
	}
	view, err := session.LocalView(path)
	if err != nil {
		return err
	}
	if auth != nil && !auth.policy.unchanged() {
		return errors.New("access file changed during startup")
	}
	ln, err := net.ListenTCP("tcp", addr)
	if err != nil {
		return err
	}
	handler := newHandler(path, net.JoinHostPort(host, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)))
	if auth != nil {
		if err := handler.protect(auth, view.DocumentID); err != nil {
			ln.Close()
			return err
		}
	}
	srv := &http.Server{
		Handler:   handler,
		TLSConfig: secure,
		// Protocol diagnostics can contain arbitrary client-supplied bytes.
		ErrorLog:          log.New(io.Discard, "", 0),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	drainOnShutdown(ctx, srv)
	defer srv.Close()
	done := make(chan error, 1)
	go func() {
		if srv.TLSConfig != nil {
			done <- srv.ServeTLS(ln, "", "")
		} else {
			done <- srv.Serve(ln)
		}
	}()
	if ready != nil {
		ready(handler.origin)
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

func drainOnShutdown(ctx context.Context, srv *http.Server) {
	// Cancellation can race request dispatch, even on an existing connection.
	handler := srv.Handler
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ctx.Err() != nil {
			panic(http.ErrAbortHandler)
		}
		handler.ServeHTTP(w, r)
	})

	// Shutdown waits at least five seconds for a browser preconnect to
	// send its first request. Leave active handlers and keep-alives to Go.
	var mu sync.Mutex
	pending := make(map[net.Conn]struct{})
	srv.ConnState = func(c net.Conn, state http.ConnState) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case state != http.StateNew:
			delete(pending, c)
		case pending == nil: // Accept raced the shutdown sweep.
			c.Close()
		default:
			pending[c] = struct{}{}
		}
	}
	srv.RegisterOnShutdown(func() {
		mu.Lock()
		conns := pending
		pending = nil
		mu.Unlock()
		for c := range conns {
			c.Close()
		}
	})
}

func (c Config) prepare(ctx context.Context, path string) (string, *net.TCPAddr, *access, *tls.Config, error) {
	shared := c.Access != "" || c.Cert != "" || c.Key != ""
	if shared && (c.Access == "" || c.Cert == "" || c.Key == "") {
		return "", nil, nil, nil, errors.New("sharing requires --access, --cert and --key together")
	}
	host, addr, err := endpoint(c.Addr, shared)
	if err != nil {
		return "", nil, nil, nil, err
	}
	if !shared {
		return host, addr, nil, nil, nil
	}
	auth, err := readAccess(c.Access)
	if err != nil {
		return "", nil, nil, nil, err
	}
	secure, err := c.certificate(host, path, auth)
	if err != nil {
		return "", nil, nil, nil, err
	}
	if addr.IP == nil {
		// Resolve only a validated, certificate-covered DNS name. Bind a
		// concrete IP, but keep the original host in the URL and Host check.
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 || !validIP(ips[0]) {
			return "", nil, nil, nil, errors.New("cannot resolve sharing host to a unicast address")
		}
		addr.IP = ips[0].AsSlice()
	}
	return host, addr, auth, secure, nil
}
