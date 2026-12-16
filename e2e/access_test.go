package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type accessSession struct {
	draft
	base, access, cert, key, clientDir string
	reader, commenter, editor, writer  string
	observer, checker, bot, outsider   string
	otherID, rotated                   string
	roots                              *x509.CertPool
}

func accessToken() string { return rand.Text() + rand.Text() }

func newAccess(t *testing.T) *accessSession {
	t.Helper()
	// Keep credentials separate from the document, and never use the caller's.
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	dir := localProjectDir(t)
	write := func(name string, data []byte) string {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	s := &accessSession{
		draft: newDraft(t, "Ship **it** now.\n"), clientDir: t.TempDir(), roots: x509.NewCertPool(),
		reader: accessToken(), commenter: accessToken(), editor: accessToken(),
	}
	data, err := json.Marshal(map[string][]map[string]string{"users": {
		{"name": "Lee", "role": "reader", "token": s.reader},
		{"name": "Mina", "role": "commenter", "token": s.commenter},
		{"name": "Sam", "role": "editor", "token": s.editor},
	}})
	if err != nil {
		t.Fatal(err)
	}
	s.access = write("access.json", data)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	trust := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	s.cert = write("cert.pem", trust)
	s.key = write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
	if !s.roots.AppendCertsFromPEM(trust) {
		t.Fatal("invalid generated certificate")
	}
	t.Setenv("SSL_CERT_FILE", s.cert)
	return s
}

// Keep the existing users (including a discussion-only editor) and grant
// access to one initialized review. "away" has a valid but unrelated grant.
func (s *accessSession) enableAgents(t *testing.T, documentID string) {
	t.Helper()
	data, err := os.ReadFile(s.access)
	if err != nil {
		t.Fatal(err)
	}
	config := decode[map[string][]params](t, string(data))
	s.writer, s.observer, s.checker, s.bot, s.outsider = accessToken(), accessToken(), accessToken(), accessToken(), accessToken()
	s.otherID = rand.Text()
	config["users"] = append(config["users"], params{"name": "Jo", "role": "editor", "source_write": true, "token": s.writer})
	agent := func(name, token, id, role string) params {
		return params{"name": name, "token": token, "grants": []params{{"document_id": id, "role": role}}}
	}
	config["agents"] = []params{
		agent("observer", s.observer, documentID, "reader"),
		agent("checker", s.checker, documentID, "commenter"),
		agent("bot", s.bot, documentID, "proposer"),
		agent("away", s.outsider, s.otherID, "reader"),
	}
	data, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.access, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func (s *accessSession) noSecrets(t *testing.T, output string) {
	t.Helper()
	for _, token := range []string{s.reader, s.commenter, s.editor, s.writer, s.observer, s.checker, s.bot, s.outsider, s.rotated} {
		if token != "" && strings.Contains(output, token) {
			t.Fatal("access token disclosed")
		}
	}
}

func (s *accessSession) serveCommand(ctx context.Context, host string, flags ...string) *exec.Cmd {
	args := []string{"serve", path, "--addr", net.JoinHostPort(host, "0")}
	cmd := exec.CommandContext(ctx, binary, append(args, flags...)...)
	cmd.Dir = s.dir
	return cmd
}

func (s *accessSession) start(t *testing.T, host string, flags ...string) {
	t.Helper()
	flags = append(flags, "--access", s.access, "--cert", s.cert, "--key", s.key)
	cmd := s.serveCommand(t.Context(), host, flags...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(stdout)
	t.Cleanup(func() {
		extra, readErr := io.ReadAll(r)
		err := cmd.Wait()
		s.noSecrets(t, stderr.String())
		s.noSecrets(t, string(extra))
		if readErr != nil || err != nil && err != t.Context().Err() {
			t.Errorf("stopping TLS server: %v, %v: %s", readErr, err, stderr.Bytes())
		}
	})
	timer := time.AfterFunc(10*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("reading HTTPS session URL: %v", err)
	}
	s.base = strings.TrimSuffix(line, "\n")
	port, ok := strings.CutPrefix(s.base, "https://"+host+":")
	n, err := strconv.ParseUint(port, 10, 16)
	if !ok || err != nil || n == 0 || port != strconv.FormatUint(n, 10) {
		t.Fatal("expected a loopback HTTPS URL only")
	}
	t.Setenv("DOCT_ORIGIN", s.base)
}

func TestAccessRequiresPrivateConfigurationAndTLS(t *testing.T) {
	s := newAccess(t)
	refuse := func(flags ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := s.serveCommand(ctx, "127.0.0.1", flags...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		s.noSecrets(t, stderr.String())
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() <= 0 || len(out) != 0 || stderr.Len() == 0 {
			t.Fatalf("serve %q: expected refusal before announcing URL, got %v", flags, err)
		}
	}
	refuse("--access", s.access)
	refuse("--cert", s.cert, "--key", s.key)
	refuse("--access", s.access, "--cert", s.cert, "--key", s.cert)
	if err := os.Chmod(s.access, 0644); err != nil {
		t.Fatal(err)
	}
	refuse("--access", s.access, "--cert", s.cert, "--key", s.key)
	s.check(t, false)
}

func (s *accessSession) cli(t *testing.T, token string, allow bool, args ...string) string {
	t.Helper()
	t.Setenv("DOCT_TOKEN", token)
	out, stderr, err := (draft{dir: s.clientDir}).run(t, args...)
	for _, text := range []string{out, stderr} {
		s.noSecrets(t, text)
		if (token != "" && strings.Contains(text, token)) || strings.Contains(text, s.dir) || !allow && strings.Contains(text, strings.TrimSpace(s.source)) {
			t.Fatal("CLI disclosed a token, server path or protected source")
		}
	}
	var exit *exec.ExitError
	if allow {
		if err != nil || stderr != "" {
			t.Fatalf("doct %q: %v: %s", args, err, stderr)
		}
	} else if !errors.As(err, &exit) || exit.ExitCode() <= 0 || out != "" || strings.TrimSpace(stderr) == "" {
		t.Fatalf("doct %q: want nonzero exit and diagnostic only, got %v", args, err)
	}
	return out
}

func requireTestTrust(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("macOS uses the system keychain instead of SSL_CERT_FILE")
	}
}

func TestAccessCLIMixedCaseHost(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	s.start(t, "localhost")
	target := strings.Replace(s.base, "localhost", "LocalHost", 1)
	got := decode[struct{ Path, Markdown string }](t, s.cli(t, s.reader, true, "read", "--json", target))
	if got.Path != target || got.Markdown != s.source {
		t.Fatal("expected the supplied URL and exact source")
	}
	// Even another name covered by the certificate at the same address is a different origin.
	t.Setenv("DOCT_ORIGIN", strings.Replace(s.base, "localhost", "127.0.0.1", 1))
	s.cli(t, s.reader, false, "read", target)
	t.Setenv("DOCT_ORIGIN", "https://localhost:1")
	s.cli(t, s.reader, false, "read", target)
	s.check(t, false)
}

func TestAccessCLIRoles(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	s.start(t, "127.0.0.1")
	s.cli(t, "", false, "read", s.base)
	s.cli(t, accessToken(), false, "read", s.base)
	t.Setenv("SSL_CERT_FILE", "")
	s.cli(t, s.reader, false, "read", s.base)
	t.Setenv("SSL_CERT_FILE", s.cert)
	if s.cli(t, s.reader, true, "read", s.base) != s.source {
		t.Fatal("reader did not receive the exact source")
	}
	s.cli(t, s.reader, false, "comment", s.base, "--quote", "Ship", "--body", "Forbidden")
	s.cli(t, s.commenter, false, "init", s.base)
	s.check(t, false)

	review := func(token, op string, args ...string) response {
		t.Helper()
		cmd := append([]string{op, s.base}, args...)
		result := decode[response](t, s.cli(t, token, true, append(cmd, "--json")...))
		if result.Path != s.base || result.Revision == "" || result.DocumentID == "" {
			t.Fatalf("incomplete session result for %s", op)
		}
		return result
	}
	rev := review(s.editor, "init").Revision
	h := review(s.commenter, "highlight", "--quote", "now", "--revision", rev).Thread
	c := review(s.commenter, "comment", "--quote", "Ship", "--body", "Ready?", "--author", "Sam").Thread
	if h.Author != "Mina" || c.Author != "Mina" || len(c.Messages) != 1 || c.Messages[0].Author != "Mina" {
		t.Fatal("authenticated name did not override DOCT_AUTHOR and --author")
	}
	review(s.commenter, "reply", c.ID, "--body", "Checking")
	review(s.editor, "reply", c.ID, "--body", "Yes", "--author", "Lee")
	before := s.contents(t, path+".doct.json")
	s.noSecrets(t, before)
	s.cli(t, s.reader, false, "reply", s.base, c.ID, "--body", "Forbidden")
	s.cli(t, s.commenter, false, "resolve", s.base, c.ID)
	s.cli(t, s.commenter, false, "reattach", s.base, c.ID, "--quote", "now")
	s.cli(t, s.editor, false, "resolve", s.base, c.ID, "--revision", "stale")
	if before != s.contents(t, path+".doct.json") {
		t.Fatal("refused requests modified the review")
	}
	if review(s.editor, "resolve", c.ID).Thread.Status != "resolved" {
		t.Fatal("editor did not resolve discussion")
	}
	s.cli(t, s.commenter, false, "reopen", s.base, c.ID)
	review(s.editor, "reopen", c.ID)
	review(s.editor, "reattach", c.ID, "--quote", "it")
	got := review(s.reader, "thread", c.ID).Thread
	got.attached(t, strings.Index(s.source, "it"), "it")
	local := s.json(t, "thread", path, c.ID, "--json").Thread
	if got.Status != "open" || !slices.Equal(got.Messages, local.Messages) || len(got.Messages) != 3 ||
		got.Messages[1].Author != "Mina" || got.Messages[2].Author != "Sam" {
		t.Fatal("wrong persisted conversation or authenticated authors")
	}
	s.check(t, true)
}
