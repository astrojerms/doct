package e2e

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceTUI(t *testing.T) {
	for _, mode := range []string{"local", "open", "protected"} {
		t.Run(mode, func(t *testing.T) {
			// Fork one real review: equal names, source revisions, thread
			// IDs and opening message IDs. Only document identity differs.
			const source = "Café *worker* or worker.\n\nRoute.\n"
			seed := newDraft(t, source)
			r := seed.json(t, "comment", path, "--quote", "Route", "--body", "SeedNote", "--json")
			review := seed.contents(t, path+".doct.json")
			d := draft{dir: t.TempDir()}
			if err := os.MkdirAll(filepath.Join(d.dir, ".doct/reviews"), 0700); err != nil {
				t.Fatal(err)
			}
			var documents []params
			var ids []string
			add := func(folder, text, body string) {
				t.Helper()
				if err := os.Mkdir(filepath.Join(d.dir, folder), 0700); err != nil {
					t.Fatal(err)
				}
				name := folder + "/notes.md"
				id := folder + "-review"
				contents := strings.NewReplacer(r.DocumentID, id, "SeedNote", body).Replace(review)
				remoteWrite(t, filepath.Join(d.dir, name), text)
				remoteWrite(t, filepath.Join(d.dir, remoteReview(id)), contents)
				ids = append(ids, id)
				documents = append(documents, params{"path": name, "document_id": id})
			}
			add("design", source, "Design check @Sam")
			add("plan", source, "Plan check")
			if mode == "protected" {
				add("vault", "Route. worker restricted-source", "restricted-message @Sam")
			}
			remoteWrite(t, filepath.Join(d.dir, "unlisted.md"), "worker unlisted-source")
			remoteWrite(t, filepath.Join(d.dir, "doct.workspace.json"), remoteJSON(t, params{
				"version": 1, "storage": "project", "documents": documents,
			}))

			cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "tui.py", binary, d.dir, "workspace_"+mode)
			var s *accessSession
			switch mode {
			case "protected":
				s = newAccess(t)
				remoteWrite(t, s.access, remoteJSON(t, params{"users": []params{{
					"name": "Sam", "token": s.editor, "role": "editor", "documents": ids[:2],
				}}}))
				s.startWorkspace(t, d.dir)
				cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+s.editor, "TEST_ACCESS="+s.access)
			case "open":
				origin, committed := openWorkspaceTUI(t, d, ids[0])
				cmd.Stdin = committed
				cmd.Env = append(cmd.Environ(), "TEST_ORIGIN="+origin)
			}
			out, err := cmd.CombinedOutput()
			if s != nil {
				s.noSecrets(t, string(out))
			}
			if err != nil {
				t.Fatalf("workspace terminal: %v\n%s", err, out)
			}
			if d.contents(t, "plan/notes.md") != source || d.contents(t, "design/notes.md") != source+"Later edit.\n" {
				t.Fatal("terminal changed source")
			}
		})
	}
}

func TestWorkspaceTUIRecovery(t *testing.T) {
	for _, scenario := range []string{"workspace_split_paste", "workspace_memory", "workspace_interrupted_edit", "workspace_interrupted_reply"} {
		t.Run(scenario, func(t *testing.T) {
			w := newRemoteProject(t)
			before := w.contents(t, remoteReview("alpha"))
			runTUI(t, w.dir, scenario)
			if w.contents(t, remoteReview("alpha")) != before {
				t.Fatal("terminal changed the discussion without a command")
			}
		})
	}
	t.Run("workspace_kept_replies", func(t *testing.T) {
		w := newRemoteProject(t)
		runTUI(t, w.dir, "workspace_kept_replies")
	})
	t.Run("workspace_reconnect", func(t *testing.T) {
		w := newRemoteProject(t)
		w.startWorkspace(t, w.dir)
		upstream, err := url.Parse(w.base)
		if err != nil {
			t.Fatal(err)
		}
		pair, err := tls.LoadX509KeyPair(w.cert, w.key)
		if err != nil {
			t.Fatal(err)
		}
		proxy := &httputil.ReverseProxy{
			Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(upstream) },
			Transport: w.api(t).client.Transport,
		}
		// Drop the established stream after the draft appears. Hold only
		// replacement streams: an accidental write can still reach the server.
		resume := make(chan struct{})
		var streaming atomic.Bool
		var posts atomic.Int32
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/d/alpha/api/events":
				if streaming.Swap(true) {
					select {
					case <-resume:
					case <-r.Context().Done():
						return
					}
				}
			case "/d/alpha/api/threads":
				posts.Add(1)
			}
			proxy.ServeHTTP(rw, r)
		}))
		server.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
		server.StartTLS()
		defer server.Close()
		t.Setenv("DOCT_ORIGIN", server.URL)
		t.Setenv("DOCT_TOKEN", w.editor)
		cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "tui.py", binary, w.dir, "workspace_reconnect")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		signals, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(signals)
		drop := scanner.Scan() && scanner.Text() == "drop"
		if drop {
			server.CloseClientConnections()
		}
		restore := scanner.Scan() && scanner.Text() == "resume"
		close(resume)
		err = cmd.Wait()
		w.noSecrets(t, stderr.String())
		if err != nil || !drop || !restore || scanner.Err() != nil {
			t.Fatalf("workspace reconnect: %v, %v\n%s", err, scanner.Err(), stderr.String())
		}
		if posts.Load() != 1 {
			t.Fatalf("expected one deliberate reply, got %d write attempts", posts.Load())
		}
	})
}

// Hold back just the first design write receipt. The PTY can switch after
// the real server commits, without a timing guess or blocking event traffic.
func openWorkspaceTUI(t *testing.T, d draft, design string) (string, *os.File) {
	t.Helper()
	server := exec.CommandContext(t.Context(), binary, "workspace", d.dir, "serve", "--addr", "127.0.0.1:0")
	server.Cancel = func() error { return server.Process.Signal(os.Interrupt) }
	server.WaitDelay = 5 * time.Second
	server.Stderr = os.Stderr
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Wait(); err != nil && err != t.Context().Err() {
			t.Errorf("stopping workspace: %v", err)
		}
	})
	timer := time.AfterFunc(10*time.Second, func() { server.Process.Kill() })
	defer timer.Stop()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := url.Parse(strings.TrimSpace(line))
	if err != nil || !strings.HasPrefix(line, "http://127.0.0.1:") {
		t.Fatalf("unexpected workspace URL %q", line)
	}
	committed, notify, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		committed.Close()
		notify.Close()
	})
	var held atomic.Bool
	proxy := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(upstream) },
		ModifyResponse: func(r *http.Response) error {
			if r.Request.URL.Path == "/d/"+design+"/api/threads" && r.StatusCode/100 == 2 && held.CompareAndSwap(false, true) {
				if _, err := notify.Write([]byte{1}); err != nil {
					return err
				}
				select {
				case <-r.Request.Context().Done():
				case <-time.After(10 * time.Second):
					t.Error("terminal did not cancel pending write on switch")
				}
			}
			return nil
		},
	})
	t.Cleanup(proxy.Close)
	return proxy.URL, committed
}
