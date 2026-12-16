package e2e

import (
	"bufio"
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPresentationTUI(t *testing.T) {
	for _, scenario := range []string{"file", "stdin", "stale", "finish", "restart", "denied", "lost_send", "lost_finish"} {
		t.Run(scenario, func(t *testing.T) {
			isolatePresentation(t)
			const source = "# A\r\n\r\nCafé: worker and worker."
			d := draft{dir: t.TempDir()}
			args := []string{"present"}
			var stdin string
			if scenario == "stdin" {
				stdin = source
			} else {
				d.edit(t, source)
				args = append(args, path)
			}
			args = append(args, "--title", "Worker study\x1b]0;sneaky\x07", "--author", "Ada")
			p := startPresentation(t, d, stdin, args...)
			if p.TUI != "doct tui "+p.URL {
				t.Fatalf("unexpected terminal command %q", p.TUI)
			}
			target := p.URL
			switch scenario {
			case "denied", "lost_send", "lost_finish":
				target = interruptPresentationTUI(t, p.URL, scenario)
			}
			cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "presentation.py", binary,
				scenario, target, p.Path, p.ReviewID, p.DocumentID, p.Revision)
			if scenario == "restart" {
				restartPresentationTUI(t, d, p, cmd)
			} else if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("terminal session: %v\n%s", err, out)
			}
		})
	}
}

// Preserve the URL, review, document and revision. Only the instance changes.
func restartPresentationTUI(t *testing.T, d draft, p *livePresentation, cmd *exec.Cmd) {
	t.Helper()
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	signals, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(signals)
	queued := scanner.Scan() && scanner.Text() == "queued"
	if queued {
		p.stop(t)
		startPresentation(t, d, "", "resume", p.ReviewID, "--addr", strings.TrimPrefix(p.URL, "http://"))
	}
	if err := cmd.Wait(); err != nil || !queued || scanner.Err() != nil {
		t.Fatalf("terminal restart: %v, %v\n%s", err, scanner.Err(), diagnostic.String())
	}
}

// Interpose on one request only. The live server still validates and commits,
// and its event stream remains available even when a receipt never arrives.
func interruptPresentationTUI(t *testing.T, target, scenario string) string {
	t.Helper()
	upstream, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	var posts atomic.Int32
	proxy := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			if r.In.Method == http.MethodPost && scenario == "denied" && posts.Load() == 0 {
				r.Out.Header.Set("Origin", "https://untrusted.invalid")
			}
		},
		ModifyResponse: func(r *http.Response) error {
			if r.Request.Method != http.MethodPost {
				return nil
			}
			first := posts.Add(1) == 1
			if first && scenario == "denied" {
				if r.StatusCode != http.StatusForbidden {
					t.Errorf("expected an origin refusal, got %s", r.Status)
				}
				return nil
			}
			if r.Request.URL.Path != "/api/review" || r.StatusCode/100 != 2 {
				t.Errorf("unexpected write: %s %s", r.Request.URL.Path, r.Status)
			}
			if first {
				r.Body.Close()
				panic(http.ErrAbortHandler)
			}
			return nil
		},
	})
	t.Cleanup(func() {
		proxy.Close()
		if n := posts.Load(); n != 2 {
			t.Errorf("expected initial attempt and one deliberate retry, got %d responses", n)
		}
	})
	return proxy.URL
}
