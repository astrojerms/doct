package session

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/astrojerms/doct/internal/review"
)

// ErrAccess ends an interactive session rather than retrying with an old view.
var ErrAccess = errors.New("session access denied")

// ValidToken accepts secrets that round-trip verbatim in a Bearer header.
func ValidToken(t string) bool {
	if len(t) < 32 || len(t) > 1024 {
		return false
	}
	for i := range len(t) {
		if t[i] < '!' || t[i] > '~' {
			return false
		}
	}
	return true
}

// ValidDNSName checks an ASCII hostname, not an IP literal. Require an
// unambiguous final label so a numeric address cannot be parsed as DNS.
func ValidDNSName(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	var numeric bool
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		numeric = true
		for i := range len(label) {
			c := label[i]
			if c >= '0' && c <= '9' {
				continue
			}
			if c != '-' && !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				return false
			}
			numeric = false
		}
	}
	return !numeric
}

func sessionURL(target string) (*url.URL, error) {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.EscapedPath() != "" && u.EscapedPath() != "/" || strings.ContainsAny(target, "?#") {
		return nil, errors.New("expected a session root URL such as http://127.0.0.1:7331")
	}
	return u, nil
}

func validHTTPSOrigin(u *url.URL) bool {
	if u.Scheme != "https" || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil || port[0] == '0' {
			return false
		}
	}
	host := u.Hostname()
	bracketed := strings.HasPrefix(u.Host, "[")
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == "" && ip.Is6() == bracketed
	}
	return !bracketed && ValidDNSName(host)
}

type remoteSession struct {
	base, token, origin string
	workspace           bool
	documentID          string
	reviewTransport     *http.Transport
}

// Bind credentials once per operation, before opening a connection (including
// a guard read or an event stream). Never fall back to anonymous access.
func remoteFor(target string) (remoteSession, error) {
	u, err := sessionURL(target)
	if err != nil {
		return remoteSession{}, err
	}
	s := remoteSession{base: u.Scheme + "://" + u.Host, token: os.Getenv("DOCT_TOKEN")}
	origin := os.Getenv("DOCT_ORIGIN")
	s.origin = origin
	if s.token == "" && origin == "" {
		return s, nil
	}
	if origin == "" || s.token == "" {
		return remoteSession{}, fmt.Errorf("%w: set both DOCT_ORIGIN and DOCT_TOKEN", ErrAccess)
	}
	trusted, err := sessionURL(origin)
	if err != nil || !validHTTPSOrigin(trusted) || !validHTTPSOrigin(u) || !strings.EqualFold(trusted.Host, u.Host) {
		return remoteSession{}, fmt.Errorf("%w: DOCT_ORIGIN must match the exact HTTPS session origin", ErrAccess)
	}
	if !ValidToken(s.token) {
		return remoteSession{}, fmt.Errorf("%w: DOCT_TOKEN must contain 32–1024 visible ASCII bytes", ErrAccess)
	}
	if strings.Contains(target, s.token) || strings.Contains(origin, s.token) {
		return remoteSession{}, fmt.Errorf("%w: credentials are not permitted in a session URL", ErrAccess)
	}
	return s, nil
}

// ValidAgentRole is separate from the human role hierarchy.
func ValidAgentRole(role string) bool {
	return role == "reader" || role == "commenter" || role == "proposer"
}

// ValidActor checks the same identity/authority combinations in the private
// configuration and in authenticated snapshots. A human name is not a handle.
func ValidActor(a Actor) bool {
	if a.Agent {
		return !a.SourceWrite && review.ValidHandle(a.Name) && ValidAgentRole(a.Role)
	}
	if a.Name == "" || a.Name != strings.TrimSpace(a.Name) || strings.IndexFunc(a.Name, unicode.IsControl) >= 0 {
		return false
	}
	return a.Role == "editor" || !a.SourceWrite && (a.Role == "reader" || a.Role == "commenter")
}

func (s remoteSession) checkActor(a *Actor) error {
	if s.token == "" && a == nil {
		return nil
	}
	if s.token == "" || a == nil || !ValidActor(*a) || strings.Contains(a.Name, s.token) {
		return fmt.Errorf("%w: invalid authenticated identity", ErrAccess)
	}
	return nil
}

// Direct TLS with Go's default certificate and hostname verification. Do not
// pick up proxy settings or share connections with anonymous sessions.
var sharedTransport = &http.Transport{
	TLSHandshakeTimeout: 10 * time.Second,
	IdleConnTimeout:     90 * time.Second,
}

// Workspaces and presentation submissions span multiple requests. Never
// silently change credentials between them.
func (s remoteSession) currentCredentials() bool {
	return !s.workspace && s.reviewTransport == nil || s.credentialsMatch()
}

func (s remoteSession) credentialsMatch() bool {
	return s.token == os.Getenv("DOCT_TOKEN") && s.origin == os.Getenv("DOCT_ORIGIN")
}

// TechnicalArtifactsHeader negotiates the technical artifact source projection.
const TechnicalArtifactsHeader = "Doct-Technical-Artifacts"

// HTMLArtifactsHeader opts into HTML artifact snapshots and immediate actions.
const HTMLArtifactsHeader = "Doct-HTML-Artifacts"

func (s remoteSession) send(ctx context.Context, method, path, accept string, body io.Reader) (*http.Response, error) {
	if !s.currentCredentials() {
		return nil, ErrAccess
	}
	endpoint := s.base + path
	if s.workspace && s.token != "" && strings.Contains(endpoint, s.token) {
		return nil, ErrAccess
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if path == "/api/document" {
		req.Header.Set("Doct-View", "source")
		req.Header.Set("Doct-Work", "1")
		req.Header.Set(TechnicalArtifactsHeader, "1")
	}
	if path == "/api/document" || path == "/api/threads" {
		req.Header.Set("Doct-Questions", "1")
		req.Header.Set(HTMLArtifactsHeader, "1")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	transport := http.DefaultTransport
	if s.reviewTransport != nil || path == "/api/presence" {
		req.GetBody = nil // A private POST must never be replayed.
	}
	if s.reviewTransport != nil {
		transport = s.reviewTransport
	} else if s.token != "" {
		transport = sharedTransport
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	// RoundTrip makes a single exchange: even a same-host redirect must not
	// replay a mutation or carry credentials, nor parse an untrusted Location.
	resp, err := transport.RoundTrip(req)
	if err != nil && s.token != "" {
		var cert *tls.CertificateVerificationError
		var header tls.RecordHeaderError
		switch {
		case errors.As(err, &cert):
			return nil, fmt.Errorf("%w: TLS certificate verification failed", ErrAccess)
		case errors.As(err, &header):
			return nil, fmt.Errorf("%w: expected a TLS server", ErrAccess)
		case strings.Contains(err.Error(), s.token):
			return nil, errors.New("invalid session response")
		}
	}
	return resp, err
}
