package e2e

import (
	"bufio"
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPresentationTUI(t *testing.T) {
	for _, scenario := range []string{
		"file", "html", "stdin", "stale", "finish", "restart", "binding", "denied", "lost_send", "lost_finish",
		"edit", "guard", "answer_reply", "region", "conflict", "recover_send", "recover_finish", "other_finish", "status",
	} {
		t.Run(scenario, func(t *testing.T) {
			isolatePresentation(t)
			source := presentedMarkdown
			d := draft{dir: t.TempDir()}
			args := []string{"present"}
			switch scenario {
			case "html":
				source = "<h1>A</h1>\r\n<p>Café: worker and <strong>worker</strong>.</p>"
			case "answer_reply":
				source += "\r\n\r\n" + hostCutover
			case "region":
				source += "\r\n\r\n![View](panel.png)"
				d.writeFixture(t, "panel.png", planPNG(t, 2))
				args = append(args, "--asset", "panel.png")
			case "status":
				source = hostCutover + "\r\n\r\n" + source
				dir := filepath.Join(d.dir, "activity")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--host-activity", dir)
			}
			var stdin string
			switch scenario {
			case "stdin":
				stdin = source
			case "html":
				const name = "plan.HTM"
				d.writeFixture(t, name, source)
				args = append(args, name, "--wait")
			default:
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
			case "denied", "lost_send", "lost_finish", "recover_send", "recover_finish", "other_finish":
				target = interruptPresentationTUI(t, p.URL, scenario)
			}
			cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "presentation.py", binary,
				scenario, target, p.Path, p.ReviewID, p.DocumentID, p.Revision, p.Instance)
			switch scenario {
			case "restart", "region", "recover_send", "other_finish":
				restartPresentationTUI(t, d, p, cmd, scenario)
			default:
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("terminal session: %v\n%s", err, out)
				}
			}
			if scenario == "html" {
				var streamed params
				p.next(t, &streamed)
				poll := decode[struct{ Events []params }](t, d.ok(t, "feedback", p.ReviewID, "--json"))
				if len(poll.Events) != 1 || !reflect.DeepEqual(streamed, poll.Events[0]) {
					t.Fatalf("HTML stream disagrees with persisted feedback: %v / %v", streamed, poll.Events)
				}
			}
		})
	}
}

// Resume at the same address. The old terminal must quarantine its work;
// a new terminal must wait for fresh readiness and deliberately rebind.
func restartPresentationTUI(t *testing.T, d draft, p *livePresentation, cmd *exec.Cmd, scenario string) {
	t.Helper()
	ready, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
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
		// The peer's finish cannot confirm either Jo's committed send
		// (now behind the latest cursor) or Jo's uncommitted finish.
		if scenario == "recover_send" || scenario == "other_finish" {
			p.submit(t, "finish-by-a-different-peer", "Sam", "", true)
		}
		p.stop(t)
		args := []string{"resume", p.ReviewID, "--addr", strings.TrimPrefix(p.URL, "http://")}
		if scenario == "region" {
			d.writeFixture(t, "panel.png", planPNG(t, 3))
			args = append(args, "--asset", "panel.png")
		}
		fresh := startPresentation(t, d, "", args...)
		if fresh.Instance == p.Instance || fresh.URL != p.URL || fresh.Revision != p.Revision ||
			fresh.ReviewID != p.ReviewID || fresh.DocumentID != p.DocumentID {
			t.Fatal("expected the same presentation at a new listener")
		}
		if scenario != "restart" {
			if _, err := ready.Write([]byte("resumed\n")); err != nil {
				t.Fatal(err)
			}
		}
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
	denyFirst := scenario == "denied" || scenario == "other_finish"
	proxy := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			if r.In.Method == http.MethodPost && denyFirst && posts.Load() == 0 {
				r.Out.Header.Set("Origin", "https://untrusted.invalid")
			}
		},
		ModifyResponse: func(r *http.Response) error {
			if r.Request.Method != http.MethodPost {
				return nil
			}
			first := posts.Add(1) == 1
			want := http.StatusOK
			if first && denyFirst {
				want = http.StatusForbidden
			} else if scenario == "other_finish" {
				want = http.StatusConflict
			}
			if r.Request.URL.Path != "/api/review" || r.StatusCode != want {
				t.Errorf("unexpected write: %s %s, want /api/review %d", r.Request.URL.Path, r.Status, want)
			}
			if first && scenario != "denied" {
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
