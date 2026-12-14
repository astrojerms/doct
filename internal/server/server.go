// Package server serves one local Markdown review over loopback HTTP.
package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

// Serve calls ready with the session URL after binding and returns nil on
// graceful cancellation. An empty address uses 127.0.0.1:7331.
func Serve(ctx context.Context, path, addr string, ready func(string)) error {
	if addr == "" {
		addr = "127.0.0.1:7331"
	}
	if port, ok := strings.CutPrefix(addr, "localhost:"); ok {
		addr = "127.0.0.1:" + port
	}
	// Bind the validated IP itself. Never resolve a supplied hostname, or
	// briefly expose a wildcard listener while checking its address.
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() || ap.Addr().Zone() != "" {
		return errors.New("expected a loopback address and port, e.g. 127.0.0.1:7331")
	}
	if session.Remote(path) {
		return errors.New("serve requires a local Markdown file")
	}
	if _, err := session.LocalView(path); err != nil {
		return err
	}
	ln, err := net.ListenTCP("tcp", net.TCPAddrFromAddrPort(ap))
	if err != nil {
		return err
	}
	host := ln.Addr().String()
	origin := "http://" + strings.TrimSuffix(host, ":80")
	srv := &http.Server{
		Handler:           &site{path: path, host: host, origin: origin},
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	defer srv.Close()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	if ready != nil {
		ready(origin)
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
