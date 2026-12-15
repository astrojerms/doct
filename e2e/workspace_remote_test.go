package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func (s *accessSession) workspaceServer(ctx context.Context, root, addr string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, "workspace", root, "serve", "--addr", addr,
		"--access", s.access, "--cert", s.cert, "--key", s.key)
	cmd.Dir = s.dir
	return cmd
}

func (s *accessSession) startWorkspace(t *testing.T, root string) {
	t.Helper()
	s.serveWorkspaceAt(t, root, "127.0.0.1:0")
}

// Keep the option of restarting at exactly the same trusted HTTPS origin.
func (s *accessSession) serveWorkspaceAt(t *testing.T, root, addr string) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	cmd := s.workspaceServer(ctx, root, addr)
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
	stop := sync.OnceFunc(func() {
		cancel()
		extra, readErr := io.ReadAll(r)
		err := cmd.Wait()
		s.noSecrets(t, stderr.String())
		s.noSecrets(t, string(extra))
		if readErr != nil || err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("workspace TLS server: %v, %v: %s", readErr, err, stderr.Bytes())
		}
	})
	t.Cleanup(stop)
	timer := time.AfterFunc(10*time.Second, cancel)
	defer timer.Stop()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("reading HTTPS workspace URL: %v", err)
	}
	s.base = strings.TrimSuffix(line, "\n")
	bound, err := netip.ParseAddrPort(strings.TrimPrefix(s.base, "https://"))
	if err != nil || bound.Addr().String() != "127.0.0.1" || bound.Port() == 0 || s.base != "https://"+bound.String() {
		t.Fatal("expected a loopback HTTPS workspace URL only")
	}
	t.Setenv("DOCT_ORIGIN", s.base)
	return stop
}

// Decode the public tool schema, including constraints that are not part of
// rpcReply. A tool name alone doesn't describe a mixed-role workspace.
func workspaceToolIDs(t *testing.T, c *mcpClient) map[string][]string {
	t.Helper()
	var raw string
	next := c.next
	c.next = func() string { raw = next(); return raw }
	defer func() { c.next = next }()
	if c.request(t, "tools/list", params{}).Error != nil {
		t.Fatal("workspace discovery failed")
	}
	reply := decode[struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema struct {
					Required   []string
					Properties map[string]struct {
						Type string
						Enum []string
					}
				}
			}
		}
	}](t, raw)
	ids := make(map[string][]string)
	for _, tool := range reply.Result.Tools {
		if _, ok := ids[tool.Name]; ok {
			t.Fatalf("duplicate %s tool", tool.Name)
		}
		field, present := tool.InputSchema.Properties["document_id"]
		switch tool.Name {
		case "tree", "workspace_search", "workspace_inbox":
			if present {
				t.Fatalf("aggregate %s exposes a document selector", tool.Name)
			}
		default:
			if field.Type != "string" || len(field.Enum) == 0 || !slices.Contains(tool.InputSchema.Required, "document_id") {
				t.Fatalf("missing required document_id enum for %s", tool.Name)
			}
		}
		ids[tool.Name] = field.Enum
	}
	return ids
}

const (
	remoteScope = "alpha,bravo,charlie"
	remoteQuote = "owner"
)

var remotePaths = map[string]string{
	"alpha": "a/notes.md", "bravo": "b/notes.md", "charlie": "c/notes.md",
	"extra_grant": "unlaunched/notes.md", "no_grant": "restricted/notes.md",
}

type remoteProject struct {
	*accessSession
	topic, revision string
}

func remoteReview(id string) string {
	return fmt.Sprintf(".doct/reviews/%x.doct.json", sha256.Sum256([]byte(id)))
}

func remoteWrite(t *testing.T, file, data string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func remoteJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Fork one real v1 review: even the revision, thread, message and anchor are
// identical. Only the configured review ID can distinguish the destinations.
func newRemoteProject(t *testing.T) remoteProject {
	t.Helper()
	requireTestTrust(t)
	s := newAccess(t)
	s.edit(t, "Ship café: owner or owner?\r\n")
	seed := s.json(t, "comment", path, "--quote", remoteQuote, "--start", strconv.Itoa(strings.LastIndex(s.source, remoteQuote)), "--body", "SeedNote", "--json")
	review := s.contents(t, path+".doct.json")
	if err := os.MkdirAll(filepath.Join(s.dir, ".doct/reviews"), 0700); err != nil {
		t.Fatal(err)
	}
	var docs, grants []params
	for _, row := range []struct{ id, role, body string }{
		{"alpha", "reader", "Ask @bot and @bot"}, {"bravo", "commenter", "BravoNote"}, {"charlie", "proposer", "CharlieNote"},
		{"extra_grant", "proposer", "@bot LaunchPrivate"}, {"no_grant", "", "@bot GrantPrivate"},
	} {
		label := remotePaths[row.id]
		file := filepath.Join(s.dir, label)
		if err := os.Mkdir(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		source := s.source
		if row.id == "extra_grant" || row.id == "no_grant" {
			source += row.body + strings.Repeat(" owner", 201)
		}
		remoteWrite(t, file, source)
		clone := strings.NewReplacer(seed.DocumentID, row.id, "SeedNote", row.body).Replace(review)
		remoteWrite(t, filepath.Join(s.dir, remoteReview(row.id)), clone)
		docs = append(docs, params{"document_id": row.id, "path": label})
		if row.role != "" {
			grants = append(grants, params{"document_id": row.id, "role": row.role})
		}
	}
	remoteWrite(t, filepath.Join(s.dir, "doct.workspace.json"), remoteJSON(t, params{"version": 1, "documents": docs, "storage": "project"}))
	s.writer, s.bot = accessToken(), accessToken()
	remoteWrite(t, s.access, remoteJSON(t, params{
		"users": []params{
			{"name": "Lee", "role": "reader", "token": s.reader, "documents": []string{"alpha"}},
			{"name": "Mina", "role": "commenter", "token": s.commenter, "documents": []string{"bravo", "charlie"}},
			{"name": "Sam", "role": "editor", "token": s.editor, "documents": strings.Split(remoteScope, ",")},
			{"name": "Jo", "role": "editor", "token": s.writer, "source_write": true, "documents": []string{"charlie"}},
		},
		"agents": []params{{"name": "bot", "token": s.bot, "grants": grants}},
	}))
	return remoteProject{s, seed.Thread.ID, seed.Revision}
}

func (w remoteProject) limited(t *testing.T, text string) {
	t.Helper()
	w.noSecrets(t, text)
	exclude(t, text, w.dir, w.access, w.cert, w.key, ".doct/", "SeedNote", "RetiredPrivate", "GrantPrivate", "restricted/", "no_grant", "LaunchPrivate", "unlaunched/", "extra_grant", "ForeignPrivate", "BEGIN PRIVATE KEY")
}

func (w remoteProject) tools(t *testing.T, role string) *mcpClient {
	t.Helper()
	args := []string{"workspace", w.base, "mcp", "--as", "bot", "--allow", remoteScope}
	if role != "" {
		args = append(args, "--role", role)
	}
	in, next := w.agentStream(t, w.bot, args...)
	c := &mcpClient{in: in, next: func() string {
		line := next()
		w.limited(t, line)
		return line
	}}
	c.initialize(t)
	return c
}

func (w remoteProject) doc(t *testing.T, token, id string, op ...string) string {
	t.Helper()
	args := append([]string{"workspace", w.base, "doc", id}, op...)
	out := w.cli(t, token, true, append(args, "--json")...)
	w.limited(t, out)
	if got := decode[response](t, out); got.DocumentID != id || got.Path != remotePaths[id] || got.Revision == "" {
		t.Fatalf("%s: wrong document receipt", op[0])
	}
	return out
}

// Bound the rejection of long-lived commands too. A hung watch or accepting
// an MCP handshake and then exiting on EOF is not a successful denial.
func (w remoteProject) refuse(t *testing.T, token string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, append([]string{"workspace", w.base}, args...)...)
	cmd.Dir = w.clientDir
	cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+token)
	cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"probe","version":"1"}}}` + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	w.noSecrets(t, string(out))
	w.noSecrets(t, stderr.String())
	exclude(t, stderr.String(), w.dir, w.access, w.key, w.cert, "LaunchPrivate", "GrantPrivate", "restricted/", "unlaunched/", "CharlieNote", "BravoNote", "Ship café")
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() <= 0 || len(out) != 0 || stderr.Len() == 0 {
		t.Fatalf("expected a prompt refusal of %s without data, got %v", args[0], err)
	}
}
