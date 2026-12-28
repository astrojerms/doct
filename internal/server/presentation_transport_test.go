//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	registry "github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
)

func protectedPresentationConfig(t *testing.T) PresentationConfig {
	t.Helper()
	home := workspaceTestPath(t, t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	access := filepath.Join(home, "access.json")
	workspacePrivateFile(t, access, fmt.Sprintf(`{"users":[{"name":"Reader","role":"reader","token":%q}]}`, rand.Text()+rand.Text()))
	cert, key := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	return PresentationConfig{
		Config:     Config{Addr: "127.0.0.1:0", Access: access, Cert: workspaceTestPath(t, cert), Key: workspaceTestPath(t, key)},
		PublicHost: "localhost",
	}
}

func TestProtectedPresentationEndpoint(t *testing.T) {
	base := PresentationConfig{Config: Config{Addr: "100.64.0.1:8443", Access: "access", Cert: "cert", Key: "key"}, PublicHost: "Review.Example.org"}
	for _, literal := range []string{base.Addr, "[fd7a:115c:a1e0::1]:0"} {
		c := base
		c.Addr = literal
		host, bind, err := c.endpoint()
		if err != nil || host != "review.example.org" || bind.String() != literal {
			t.Fatalf("launch changed a bind literal or public DNS name: %q, %v, %v", host, bind, err)
		}
	}
	for _, addr := range []string{"", "127.0.0.1:22", "localhost:8443", "0.0.0.0:0", "[::]:0", "[::1%lo0]:0", "[::ffff:127.0.0.1]:0", "224.0.0.1:0", "[ff02::1]:0", "255.255.255.255:0"} {
		c := base
		c.Addr = addr
		if err := c.Validate(); err == nil {
			t.Errorf("accepted unusable bind address %q", addr)
		}
	}
	for _, host := range []string{"", "127.0.0.1", "[::1]", "https://localhost", "localhost:8443", "*.example.org", "localhost.", "0x7f000001", "127.0.0.0x01"} {
		c := base
		c.PublicHost = host
		if err := c.Validate(); err == nil {
			t.Errorf("accepted unsafe public host %q", host)
		}
	}
}

func TestProtectedPresentationTLSLaunchAndAuthority(t *testing.T) {
	config := protectedPresentationConfig(t)
	lease, err := config.LaunchOptions().Prepare("", strings.NewReader("# Private review"), "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() {
		done <- ServePresentation(ctx, lease, config, nil, func(url, revision, instance string) error {
			records, err := registry.List()
			if err != nil || len(records) != 1 || records[0].ReviewID != lease.ReviewID {
				return fmt.Errorf("announced before registration: %v, %v", records, err)
			}
			ready <- url
			return nil
		})
	}()
	var origin string
	select {
	case origin = <-ready:
	case err := <-done:
		t.Fatalf("protected startup: %v", err)
	case <-ctx.Done():
		<-done
		t.Fatal("missing protected readiness")
	}
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("protected shutdown: %v", err)
		}
	}()
	if !strings.HasPrefix(origin, "https://localhost:") {
		t.Fatalf("readiness used the bind address instead of the public host: %q", origin)
	}
	pem, err := os.ReadFile(config.Cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("cannot trust the test certificate")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{}).DialContext(ctx, network, "127.0.0.1:"+port)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	for _, tc := range []struct {
		path, host string
		status     int
	}{
		{"/", "", http.StatusOK},
		{"/api/document", "", http.StatusUnauthorized},
		{"/", "127.0.0.1", http.StatusForbidden},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.host != "" {
			req.Host = tc.host
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Fatalf("%s as %q: got HTTP %d, want %d", tc.path, req.Host, resp.StatusCode, tc.status)
		}
	}
}

func TestProtectedPresentationStartupFailureDoesNotActivate(t *testing.T) {
	config := protectedPresentationConfig(t)
	ln, err := net.Listen("tcp4", config.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, differentKey := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	differentKey = workspaceTestPath(t, differentKey)
	for _, tc := range []struct {
		name string
		edit func(*PresentationConfig)
	}{
		{"host mismatch", func(c *PresentationConfig) { c.PublicHost = "review.example.org" }},
		{"key mismatch", func(c *PresentationConfig) { c.Key = differentKey }},
		{"occupied port", func(c *PresentationConfig) { c.Addr = ln.Addr().String() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := config
			tc.edit(&c)
			lease, err := c.LaunchOptions().Prepare("", strings.NewReader("# Private review"), "", "", false)
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Close()
			err = ServePresentation(t.Context(), lease, c, nil, func(string, string, string) error {
				t.Error("failed launch announced readiness")
				return context.Canceled
			})
			if err == nil {
				t.Fatal("invalid launch succeeded")
			}
			if records, err := registry.List(); err != nil || len(records) != 0 {
				t.Fatalf("failed launch registered a review: %v, %v", records, err)
			}
		})
	}
}

func TestProtectedPresentationFailedResumeStaysArchived(t *testing.T) {
	config := protectedPresentationConfig(t)
	local, err := registry.Create("", strings.NewReader("# Private review"), "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	id := local.ReviewID
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Archive(id); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", config.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	config.Addr = ln.Addr().String()
	resumed, err := config.LaunchOptions().PrepareResume(id)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	err = ServePresentation(t.Context(), resumed, config, nil, func(string, string, string) error {
		t.Error("failed resume announced readiness")
		return context.Canceled
	})
	records, listErr := registry.List()
	if err == nil || listErr != nil || len(records) != 1 || !records[0].Archived || records[0].ReviewID != id {
		t.Fatalf("failed resume changed the saved review: %v, %v, %v", err, listErr, records)
	}
}

func TestProtectedPresentationRejectsPrivateSourceSidecarAndAssets(t *testing.T) {
	config := protectedPresentationConfig(t)
	dir := filepath.Dir(config.Access)
	path := filepath.Join(dir, "source.md")
	workspacePrivateFile(t, path, "# Notes")
	asset := filepath.Join(dir, "private.svg")
	workspacePrivateFile(t, asset, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><path d="M0 0h1v1z"/></svg>`)
	// Initialize a real local review, then ensure a protected resume does not
	// read or serve its source or sidecar if used as one of the private files.
	local, err := registry.Create(path, nil, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	id := local.ReviewID
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, private string
		assets        []string
		temporary     bool
	}{
		{"source", path, nil, false},
		{"temporary source", path, nil, true},
		{"source path alias", dir + "/./source.md", nil, false},
		{"sidecar", review.ReviewPath(path, "", false), nil, false},
		{"image", dir + "/./private.svg", []string{"private.svg"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := config
			c.Key, c.Assets = tc.private, tc.assets
			options := c.LaunchOptions()
			if lease, err := options.Prepare(path, nil, "", "", tc.temporary); err == nil {
				lease.Close()
				t.Fatal("accepted a private file into a new presentation")
			}
			if lease, err := options.PrepareResume(id); err == nil {
				lease.Close()
				t.Fatal("accepted a private file into a resumed presentation")
			}
		})
	}
	alias := filepath.Join(dir, "alias.md")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	config.Key = alias
	if lease, err := config.LaunchOptions().Prepare(path, nil, "", "", true); err == nil {
		lease.Close()
		t.Fatal("accepted a hard-linked private source into a managed presentation")
	}
}
