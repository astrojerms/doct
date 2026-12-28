// Package server serves a local review or workspace over loopback HTTP or authenticated HTTPS.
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

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/portable"
	registry "github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
)

// Config enables HTTPS when Access, Cert and Key are all set. Addr names
// both the local bind address and the public host. No proxy is trusted.
type Config struct {
	Addr, Access, Cert, Key string
	Assets                  []string // explicit document-relative image grants for one file
}

// PresentationConfig keeps the protected presentation's bind address and
// certificate-covered public DNS name independent. An address on its own
// retains the open loopback behavior.
type PresentationConfig struct {
	Config
	PublicHost string
}

func (c PresentationConfig) Protected() bool { return c.PublicHost != "" || c.shared() }

// LaunchOptions shields credentials from the source, review and asset reads
// of the lease to be passed to ServePresentation.
func (c PresentationConfig) LaunchOptions() registry.LaunchOptions {
	return registry.LaunchOptions{Assets: c.Assets, PrivateFiles: c.privateFiles()}
}

// Validate checks launch options before a caller reads input or opens a lease.
func (c PresentationConfig) Validate() error {
	_, bind, err := c.endpoint()
	if err == nil && bind.Port != 0 {
		err = checkBrowserPort(bind.Port)
	}
	return err
}

// Serve calls ready with the session URL after binding and returns nil on
// graceful cancellation. An empty address uses 127.0.0.1:7331.
func Serve(ctx context.Context, path string, config Config, ready func(string)) error {
	if session.Remote(path) {
		return errors.New("serve requires a local document")
	}
	return serve(ctx, path, nil, config, ready)
}

// ServeWorkspace opens only the explicitly selected project. Register all
// private files before loading even the manifest. No document is selected
// until an authorized request arrives.
func ServeWorkspace(ctx context.Context, root string, config Config, ready func(string)) error {
	if session.Remote(root) {
		return errors.New("serve requires a local workspace")
	}
	if len(config.Assets) != 0 {
		return errors.New("asset grants require a single document")
	}
	if err := config.checkSharing(); err != nil {
		return err
	}
	workspace, err := project.Open(root, config.privateFiles()...)
	if err != nil {
		if config.shared() {
			// A path or an invalid manifest field might contain a secret.
			return errors.New("cannot open workspace: check the project configuration and private files")
		}
		return err
	}
	return serve(ctx, "", workspace, config, ready)
}

func serve(ctx context.Context, path string, workspace *project.Project, config Config, ready func(string)) error {
	// Shutdown can time out while a handler holds a store (for example,
	// waiting for a directory lock). Never close or reuse the project's
	// descriptors until the server and every admitted handler have left.
	var mu sync.Mutex
	users := 1
	release := func() {
		mu.Lock()
		defer mu.Unlock()
		users--
		if users == 0 {
			workspace.Close()
		}
	}
	if workspace != nil {
		defer release()
	}

	host, addr, auth, secure, err := config.prepare(ctx, path, workspace)
	if err != nil {
		return err
	}
	var documentID string
	var images asset.Set
	if workspace == nil {
		images, err = portable.Images(path, config.Assets, config.privateFiles()...)
		if err != nil {
			return err
		}
		view, err := session.LocalView(path)
		if err != nil {
			return err
		}
		documentID = view.DocumentID
	} else if workspace.Check() != nil {
		return errors.New("workspace changed during startup")
	}
	if auth != nil && !auth.policy.unchanged() {
		return errors.New("access file changed during startup")
	}
	ln, err := net.ListenTCP("tcp", addr)
	if err != nil {
		return err
	}
	handler := newHandler(path, net.JoinHostPort(host, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)))
	handler.project = workspace
	handler.images = images
	if auth != nil {
		if err := handler.protect(auth, documentID); err != nil {
			ln.Close()
			return err
		}
	}
	srv := httpServer(ctx, handler, secure)
	if workspace != nil {
		srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			if users == 0 {
				mu.Unlock()
				panic(http.ErrAbortHandler)
			}
			users++
			mu.Unlock()
			defer release()
			handler.ServeHTTP(w, r)
		})
	}
	return run(ctx, srv, ln, func() {
		if ready != nil {
			ready(handler.origin)
		}
	})
}

const writeTimeout = 30 * time.Second

func httpServer(ctx context.Context, handler http.Handler, secure *tls.Config) *http.Server {
	srv := &http.Server{
		Handler:   handler,
		TLSConfig: secure,
		// Protocol diagnostics can contain arbitrary client-supplied bytes.
		ErrorLog:          log.New(io.Discard, "", 0),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       time.Minute,
	}
	if secure != nil {
		// A stream deadline can't send an HTTP/2 reset over a stalled
		// socket. Bound a lack of progress on the connection itself too.
		srv.HTTP2 = &http.HTTP2Config{WriteByteTimeout: writeTimeout}
	}
	return srv
}

func run(ctx context.Context, srv *http.Server, ln net.Listener, started func()) error {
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
	if started != nil {
		started()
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

func (c Config) shared() bool {
	return c.Access != "" || c.Cert != "" || c.Key != ""
}

func (c Config) privateFiles() []string {
	if !c.shared() {
		return nil
	}
	return []string{c.Access, c.Cert, c.Key}
}

func (c Config) checkSharing() error {
	if c.shared() && (c.Access == "" || c.Cert == "" || c.Key == "") {
		return errors.New("sharing requires --access, --cert and --key together")
	}
	return nil
}

func (c Config) prepare(ctx context.Context, path string, workspace *project.Project) (string, *net.TCPAddr, *access, *tls.Config, error) {
	if err := c.checkSharing(); err != nil {
		return "", nil, nil, nil, err
	}
	host, addr, err := endpoint(c.Addr, c.shared())
	if err != nil {
		return "", nil, nil, nil, err
	}
	if !c.shared() {
		return host, addr, nil, nil, nil
	}
	auth, err := readAccessFor(c.Access, workspace, host, c.Addr)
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
