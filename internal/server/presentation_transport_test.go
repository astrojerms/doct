//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	registry "github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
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
	interfaces := func() ([]net.Interface, error) {
		return []net.Interface{{Index: 1}, {Index: 2, Flags: net.FlagUp}}, nil
	}
	addresses := func(iface *net.Interface) ([]net.Addr, error) {
		if iface.Index == 1 {
			return []net.Addr{&net.IPNet{IP: net.ParseIP("100.64.0.2"), Mask: net.CIDRMask(24, 32)}}, nil
		}
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("100.64.0.1"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("fd7a:115c:a1e0::1"), Mask: net.CIDRMask(64, 128)},
		}, nil
	}
	for _, literal := range []string{base.Addr, "[fd7a:115c:a1e0::1]:0"} {
		c := base
		c.Addr = literal
		host, bind, err := c.endpointOn(interfaces, addresses)
		if err != nil || host != "review.example.org" || bind.String() != literal {
			t.Fatalf("launch changed a bind literal or public DNS name: %q, %v, %v", host, bind, err)
		}
	}
	for _, literal := range []string{"100.64.0.2:8443", "100.64.0.3:8443", "[fd7a:115c:a1e0::2]:0"} {
		c := base
		c.Addr = literal
		if _, _, err := c.endpointOn(interfaces, addresses); err == nil {
			t.Errorf("accepted address not assigned to an up interface: %q", literal)
		}
	}
	base.Addr = "127.0.0.1:8443"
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
	token := rand.Text() + rand.Text()
	workspacePrivateFile(t, config.Access, fmt.Sprintf(`{"users":[{"name":"Reader","role":"reader","token":%q}]}`, token))
	dir := filepath.Dir(config.Access)
	path := filepath.Join(dir, "report.html")
	const body = `<h1>Private review</h1><img src="wire.svg" alt="Wireframe">`
	workspacePrivateFile(t, path, body)
	workspacePrivateFile(t, filepath.Join(dir, "wire.svg"), wireframe)
	config.Assets = []string{"wire.svg"}
	lease, err := config.LaunchOptions().Prepare(path, nil, "", "", false)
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
		path, host, view string
		authenticated    bool
		status           int
	}{
		{path: "/", status: http.StatusOK},
		{path: "/api/document", status: http.StatusUnauthorized},
		{path: "/", host: "127.0.0.1", status: http.StatusForbidden},
		{path: "/wire.svg", authenticated: true, status: http.StatusNotFound},
		{path: "/api/document", authenticated: true, status: http.StatusOK},
		{path: "/api/document", view: "source", authenticated: true, status: http.StatusOK},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.host != "" {
			req.Host = tc.host
		}
		if tc.authenticated {
			bearer(req, token)
		}
		if tc.view != "" {
			req.Header.Set("Doct-View", tc.view)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status {
			t.Fatalf("%s as %q: got HTTP %d, want %d (read error: %v)", tc.path, req.Host, resp.StatusCode, tc.status, err)
		}
		if tc.status == http.StatusOK && tc.path == "/api/document" {
			var view session.View
			if err := json.Unmarshal(data, &view); err != nil || view.Markdown != body ||
				(tc.view == "" && strings.Count(view.HTML, "data:image/svg+xml;base64,") != 1) ||
				(tc.view == "source" && (view.HTML != "" || strings.Contains(string(data), "data:image/"))) {
				t.Fatalf("wrong %q snapshot: %v, %s", tc.view, err, data)
			}
		} else if strings.Contains(string(data), "data:image/") || strings.Contains(string(data), "wire.svg") || strings.Contains(string(data), wireframe) {
			t.Fatalf("%s disclosed an illustration outside the authenticated article", tc.path)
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

func TestProtectedPresentationCredentialReplacementBeforeActivation(t *testing.T) {
	for _, target := range []string{"unchanged pair", "replaced source", "replaced sidecar"} {
		t.Run(target, func(t *testing.T) {
			config := protectedPresentationConfig(t)
			lease, err := config.LaunchOptions().Prepare("", strings.NewReader("# Private review"), "", "", true)
			if err != nil {
				t.Fatal(err)
			}
			// Replace the credential with identical bytes: the prepared
			// lease must neither adopt it nor lose its cleanup authority.
			replace := func(path string) os.FileInfo {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path+".new", data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				return info
			}
			credential := replace(config.Access)
			if _, err := lease.Activate(t.Context()); err == nil {
				t.Error("registered a review after its credential changed")
			}
			sidecar := review.ReviewPath(lease.Path, "", false)
			var replacement os.FileInfo
			switch target {
			case "replaced source":
				replacement = replace(lease.Path)
			case "replaced sidecar":
				replacement = replace(sidecar)
			}
			err = lease.Close()
			if info, statErr := os.Stat(config.Access); statErr != nil || !os.SameFile(info, credential) {
				t.Fatal("cleanup changed the replacement credential")
			}
			if replacement == nil {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(filepath.Dir(lease.Path)); !os.IsNotExist(err) {
					t.Fatalf("failed launch left a managed copy: %v", err)
				}
			} else {
				if err == nil {
					t.Fatal("cleanup accepted a substituted managed file")
				}
				for _, path := range []string{lease.Path, sidecar} {
					info, err := os.Stat(path)
					if err != nil || info.Name() == replacement.Name() && !os.SameFile(info, replacement) {
						t.Fatalf("cleanup changed the substituted pair: %s: %v", path, err)
					}
				}
			}
			if records, err := registry.List(); err != nil || len(records) != 0 {
				t.Fatalf("failed activation registered a review: %v, %v", records, err)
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
