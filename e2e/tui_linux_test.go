package e2e

import (
	"io"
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
)

func runTUI(t *testing.T, dir, scenario string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "tui.py", binary, dir, scenario)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("terminal session: %v\n%s", err, out)
	}
}

func TestTUI(t *testing.T) {
	for _, scenario := range []string{
		"offline", "utf8", "paste", "editor", "reader_failure", "shutdown", "connected",
		"author", "discussion", "live_discussion", "stale", "purge",
		"evidence_ranges",
		"navigate", "filters", "detached", "narrow", "reading", "structure", "settings", "formatting",
		"recovery", "live_recovery", "initialized", "draft_scope", "unavailable", "compact_draft_quit",
		"proposals", "proposal_frames", "comparison_draft", "comparison_view", "live_pass", "decision_races", "collaboration",
		"compact_request", "reopen_approval", "filter_approval", "denied_suggestion", "denied_request",
		"reading_discovery",
	} {
		t.Run(scenario, func(t *testing.T) {
			runTUI(t, t.TempDir(), scenario)
		})
	}
}

func TestQueueGuardTUI(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "docs", "examples", "queue.md"))
	if err != nil {
		t.Fatal(err)
	}
	d := newDraft(t, string(source))
	runTUI(t, d.dir, "guard")
	if d.contents(t, path) != d.source {
		t.Fatal("review changed the queue example")
	}
}

func TestRichDocumentTUI(t *testing.T) {
	isolatePresentation(t)
	// A supported exchange and an unsupported semicolon-separated statement.
	source := "~~~mermaid\nsequenceDiagram\nA->>B: Allocate\nB-->>A: Ready\n~~~\n\n" +
		"~~~mermaid\nsequenceDiagram\nA->>B: Café one database per worker; one database per worker\n~~~\n\n" +
		"![Search panel](mock.png)\n\n```mermaid\nunknownDiagram\nA -->\n\x1b]0;untrusted title\x07\n```\n\n" +
		"```go\nfmt.Println(\"Café: retry after timeout; retry after timeout\")\n```\n\nEnd of design.\n"
	d := newDraft(t, strings.ReplaceAll(source, "\n", "\r\n"))
	p := startPresentation(t, d, "", "present", path, "--title", "Storage design")
	t.Setenv("TEST_ORIGIN", p.URL)
	runTUI(t, d.dir, "rich_document")
	p.stop(t)
	if d.contents(t, path) != d.source {
		t.Fatal("terminal review changed the illustrated document")
	}
}

func TestTUIDraftQuitBeforeInvalidation(t *testing.T) {
	d := newDraft(t, "Stable source.")
	d.ok(t, "comment", path, "--quote", "Stable", "--body", "Opening")
	upstream, err := url.Parse(d.serve(t))
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(upstream) },
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			proxy.ServeHTTP(w, r)
			return
		}
		// Keep the client connected but suppress subsequent invalidations.
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: connected\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	t.Setenv("TEST_ORIGIN", server.URL)
	runTUI(t, d.dir, "draft_quit_before_invalidation")
}

func TestTUIDraftQuitWaitsForReceipt(t *testing.T) {
	d := newDraft(t, "Stable source.")
	d.ok(t, "comment", path, "--quote", "Stable", "--body", "Opening")
	upstream, err := url.Parse(d.serve(t))
	if err != nil {
		t.Fatal(err)
	}
	committed, release := make(chan struct{}), make(chan struct{})
	var posts atomic.Int32
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(upstream) },
		ModifyResponse: func(r *http.Response) error {
			if r.Request.Method == http.MethodPost && posts.Add(1) == 1 {
				close(committed)
				select {
				case <-release:
				case <-r.Request.Context().Done():
					t.Error("TUI canceled the post before taking its receipt")
				}
			}
			return nil
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/test/committed":
			select {
			case <-committed:
				w.WriteHeader(http.StatusNoContent)
			case <-r.Context().Done():
			}
		case "/test/release":
			close(release)
			w.WriteHeader(http.StatusNoContent)
		default:
			proxy.ServeHTTP(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("TEST_ORIGIN", server.URL)
	runTUI(t, d.dir, "draft_quit_waits_for_receipt")
	if posts.Load() != 1 {
		t.Fatalf("expected one post, got %d", posts.Load())
	}
}

func TestTUIInterruptedPost(t *testing.T) {
	for _, scenario := range []string{"first_comment", "restored_reply", "lost_response", "replace_reject", "lost_reject"} {
		t.Run(scenario, func(t *testing.T) {
			d := newDraft(t, "Stable source.")
			review := filepath.Join(d.dir, path+".doct.json")
			var replacement string
			if scenario == "first_comment" {
				d.ok(t, "init", path)
				replacement = d.contents(t, path+".doct.json")
				if err := os.Rename(review, review+".incoming"); err != nil {
					t.Fatal(err)
				}
			} else {
				r := d.json(t, "comment", path, "--quote", "Stable", "--body", "Original", "--json")
				if scenario == "replace_reject" || scenario == "lost_reject" {
					d.ok(t, "suggest", path, r.Thread.ID, "--with", "Updated")
				}
				if scenario == "restored_reply" || scenario == "replace_reject" {
					replacement = strings.Replace(d.contents(t, path+".doct.json"), r.DocumentID, "another-review", 1)
					if err := os.WriteFile(review+".incoming", []byte(replacement), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}

			// Interpose only after the terminal's last read. Keep the real server,
			// event stream, revision, instance and (for replies) thread ID intact.
			upstream, err := url.Parse(d.serve(t))
			if err != nil {
				t.Fatal(err)
			}
			var posts atomic.Int32
			proxy := &httputil.ReverseProxy{
				Rewrite: func(r *httputil.ProxyRequest) {
					r.SetURL(upstream)
					if r.In.Method == http.MethodPost && posts.Add(1) == 1 && replacement != "" {
						if err := os.Rename(review+".incoming", review); err != nil {
							t.Error(err)
						}
					}
				},
				ModifyResponse: func(r *http.Response) error {
					if r.Request.Method == http.MethodPost {
						if scenario == "lost_response" || scenario == "lost_reject" {
							r.Body.Close()
							panic(http.ErrAbortHandler) // Commit succeeded; the terminal never sees the result.
						}
						if r.StatusCode != http.StatusConflict {
							t.Errorf("review replacement: got %s, want conflict", r.Status)
						}
					}
					return nil
				},
			}
			server := httptest.NewServer(proxy)
			defer server.Close()
			t.Setenv("TEST_ORIGIN", server.URL)
			runTUI(t, d.dir, scenario)
			if posts.Load() != 1 {
				t.Fatalf("expected a single guarded post, got %d", posts.Load())
			}
			if replacement != "" && d.contents(t, path+".doct.json") != replacement {
				t.Fatal("terminal wrote into the replacement review")
			}
			if d.contents(t, path) != d.source {
				t.Fatal("interrupted post changed the source")
			}
		})
	}
}
