//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharedEndpoint(t *testing.T) {
	for _, tc := range []struct{ addr, host, bind string }{
		{"localhost:0", "localhost", "127.0.0.1:0"},
		{"127.0.0.1:8443", "127.0.0.1", "127.0.0.1:8443"},
		{"[::1]:443", "::1", "[::1]:443"},
		{"Review.Example.org:443", "review.example.org", ":443"},
	} {
		host, bind, err := endpoint(tc.addr, true)
		if err != nil || host != tc.host || bind.String() != tc.bind {
			t.Errorf("%s: got %s %v, %v", tc.addr, host, bind, err)
		}
	}
	for _, addr := range []string{
		":0", "0.0.0.0:0", "[::]:0", "[::ffff:0.0.0.0]:443", "[::1%eth0]:0", "224.0.0.1:0",
		"127.1:443", "[127.0.0.1]:443", "[localhost]:443", "localhost:", "localhost:65536", "localhost:https",
		"*.example.org:443", "https://example.org:443", "you@example.org:443", "example.org.:443", "bad..test:443",
	} {
		if _, _, err := endpoint(addr, true); err == nil {
			t.Errorf("accepted sharing endpoint %s", addr)
		}
	}
}

func keyPair(t *testing.T, until time.Time, usage x509.ExtKeyUsage) (string, string) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: until,
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, kind string, bytes []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: bytes}), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("cert.pem", "CERTIFICATE", der), write("key.pem", "EC PRIVATE KEY", key)
}

func TestSharedStartupFailsClosed(t *testing.T) {
	s := newSite(t)
	access, users := accessFile(t)
	cert, key := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	expired, expiredKey := keyPair(t, time.Now().Add(-time.Hour), x509.ExtKeyUsageServerAuth)
	client, clientKey := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageClientAuth)
	const addr = "127.0.0.1:0"
	valid := Config{Addr: addr, Access: access, Cert: cert, Key: key}
	for _, tc := range []struct {
		name, path string
		config     Config
	}{
		{"no cert", s.path, Config{Addr: addr, Access: access, Key: key}},
		{"no key", s.path, Config{Addr: addr, Access: access, Cert: cert}},
		{"no access", s.path, Config{Addr: addr, Cert: cert, Key: key}},
		{"host mismatch", s.path, Config{Addr: "127.0.0.2:0", Access: access, Cert: cert, Key: key}},
		{"wrong key", s.path, Config{Addr: addr, Access: access, Cert: cert, Key: clientKey}},
		{"expired", s.path, Config{Addr: addr, Access: access, Cert: expired, Key: expiredKey}},
		{"client only", s.path, Config{Addr: addr, Access: access, Cert: client, Key: clientKey}},
		{"serving credentials", access, valid},
		{"serving private key", key, valid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err := Serve(ctx, tc.path, tc.config, func(string) { cancel(); t.Error("advertised invalid sharing endpoint") })
			if err == nil || strings.Contains(err.Error(), users.reader) {
				t.Fatal("startup did not fail safely")
			}
		})
	}
	valid.Addr = "localhost:0"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var printed string
	if err := Serve(ctx, s.path, valid, func(url string) { printed = url; cancel() }); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(printed, "https://localhost:") || strings.Contains(printed, users.reader) {
		t.Fatal("did not advertise the configured TLS name")
	}
}
