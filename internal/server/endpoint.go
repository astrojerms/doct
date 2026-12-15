package server

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
)

func validIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Zone() == "" && (ip.IsLoopback() || ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast())
}

// Never resolve a name or bind a wildcard for an unprotected listener.
func endpoint(addr string, shared bool) (string, *net.TCPAddr, error) {
	if addr == "" {
		addr = "127.0.0.1:7331"
	}
	if !shared {
		if port, ok := strings.CutPrefix(addr, "localhost:"); ok {
			addr = "127.0.0.1:" + port
		}
		ap, err := netip.ParseAddrPort(addr)
		if err != nil || !ap.Addr().IsLoopback() || ap.Addr().Zone() != "" {
			return "", nil, errors.New("expected a loopback address and port, e.g. 127.0.0.1:7331; sharing requires --access, --cert and --key")
		}
		return ap.Addr().Unmap().String(), net.TCPAddrFromAddrPort(ap), nil
	}
	invalid := errors.New("expected a specific HTTPS host and port, e.g. review.example.org:8443")
	host, port, err := net.SplitHostPort(addr)
	if err != nil || net.JoinHostPort(host, port) != addr {
		return "", nil, invalid
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return "", nil, invalid
	}
	bind := &net.TCPAddr{Port: int(n)}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !validIP(ip) || ip.Is4In6() {
			return "", nil, invalid
		}
		bind.IP = ip.AsSlice()
		return ip.String(), bind, nil
	}
	if !session.ValidDNSName(host) {
		return "", nil, invalid
	}
	host = strings.ToLower(host)
	if host == "localhost" {
		bind.IP = net.IPv4(127, 0, 0, 1)
	}
	return host, bind, nil
}

// A single-file server checks the source up front. Workspace servers instead
// register the credential paths and identities with the project before use.
func (c Config) checkDocument(path string, auth *access) error {
	doc, err := os.Lstat(path)
	if err != nil || !doc.Mode().IsRegular() {
		return errors.New("shared document must be a regular file, not a link or special file")
	}
	if os.SameFile(doc, auth.policy.info) {
		return errors.New("cannot serve a sharing credential as the document")
	}
	for _, file := range []string{c.Cert, c.Key} {
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("expected regular access, certificate and key files")
		}
		if os.SameFile(doc, info) {
			return errors.New("cannot serve a sharing credential as the document")
		}
		auth.document.credentials = append(auth.document.credentials, info)
	}
	return nil
}

func (c Config) keyPair(workspace *project.Project) (tls.Certificate, error) {
	if workspace == nil {
		return tls.LoadX509KeyPair(c.Cert, c.Key)
	}
	// Don't reopen a registered credential by an unchecked filesystem path.
	read := func(path string) ([]byte, error) {
		f, err := workspace.OpenPrivate(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.Size() <= 0 || info.Size() > 16<<20 {
			return nil, errors.New("invalid TLS file size")
		}
		data := make([]byte, info.Size())
		if _, err := io.ReadFull(f, data); err != nil {
			clear(data)
			return nil, err
		}
		return data, nil
	}
	cert, err := read(c.Cert)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := read(c.Key)
	if err != nil {
		return tls.Certificate{}, err
	}
	defer clear(key)
	return tls.X509KeyPair(cert, key)
}

func (c Config) certificate(host, path string, auth *access) (*tls.Config, error) {
	if auth.project == nil {
		if err := c.checkDocument(path, auth); err != nil {
			return nil, err
		}
	}
	pair, err := c.keyPair(auth.project)
	if err != nil {
		return nil, errors.New("cannot load matching TLS certificate and private key")
	}
	if pair.Leaf == nil { // GODEBUG=x509keypairleaf=0
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return nil, errors.New("invalid TLS certificate")
		}
	}
	leaf, now := pair.Leaf, time.Now()
	if leaf.VerifyHostname(host) != nil || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) ||
		(len(leaf.ExtKeyUsage)+len(leaf.UnknownExtKeyUsage) > 0 && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny)) {
		return nil, errors.New("TLS certificate is not valid for this HTTPS host")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}, nil
}
