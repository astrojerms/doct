//go:build linux || darwin

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Keep the catalog private to one journey, including all of its CLI and MCP children.
func isolatePresentation(t *testing.T) string {
	t.Helper()
	dir := localProjectDir(t)
	// t.TempDir's leaf can be group-writable under the invoking umask.
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, key := range configEnv {
		t.Setenv(key, dir)
	}
	return dir
}

// Decode the host and reviewer protocols independently of the server's Go types.
type livePresentation struct {
	Event, URL, TUI, Path, Revision, Title, Author string
	ReviewID                                       string `json:"review_id"`
	DocumentID                                     string `json:"document_id"`
	Temporary, Archived                            bool
	Instance                                       string

	cmd    *exec.Cmd
	out    *bufio.Reader
	stderr bytes.Buffer
}

type presentationView struct {
	response
	Markdown     string
	Presentation struct {
		ReviewID      string `json:"review_id"`
		Title, Author string
		Cursor        int
		Finished      bool
	}
}

type presentationComment struct {
	Start int    `json:"start"`
	Quote string `json:"quote"`
	Body  string `json:"body"`
}

type presentationReceipt struct {
	ReviewID           string `json:"review_id"`
	DocumentID         string `json:"document_id"`
	SubmissionID       string `json:"submission_id"`
	Instance, Revision string
	Cursor             int
	Finish             bool
	ThreadIDs          []string `json:"thread_ids"`
}

func launchPresentation(t *testing.T, d draft, stdin string, args ...string) *livePresentation {
	t.Helper()
	p := &livePresentation{cmd: exec.Command(binary, args...)}
	p.cmd.Dir, p.cmd.Stdin, p.cmd.Stderr = d.dir, strings.NewReader(stdin), &p.stderr
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.out = bufio.NewReader(out)
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p.cmd.ProcessState == nil {
			p.cmd.Process.Kill()
			p.cmd.Wait()
		}
	})
	return p
}

// Bound each blocking read, not the lifetime of a review. In particular the host
// must be able to read the ready line before any reviewer has contacted doct.
func (p *livePresentation) line(t *testing.T) []byte {
	t.Helper()
	timer := time.AfterFunc(10*time.Second, func() { p.cmd.Process.Kill() })
	defer timer.Stop()
	line, err := p.out.ReadBytes('\n')
	if err != nil {
		exit := p.cmd.Wait()
		t.Fatalf("expected flushed line, got %q: %v, exit %v, stderr %q", line, err, exit, p.stderr.String())
	}
	return line
}

func (p *livePresentation) next(t *testing.T, dst any) {
	t.Helper()
	line := p.line(t)
	if err := json.Unmarshal(line, dst); err != nil {
		t.Fatalf("invalid presentation event %q: %v", line, err)
	}
}

func startPresentation(t *testing.T, d draft, stdin string, args ...string) *livePresentation {
	t.Helper()
	p := launchPresentation(t, d, stdin, append(args, "--json")...)
	// Missing storage flags are not equivalent to false.
	ready := struct {
		*livePresentation
		Temporary, Archived *bool
	}{livePresentation: p}
	p.next(t, &ready)
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(p.URL, "http://"))
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 || p.URL != "http://"+addr.String() || p.TUI != "doct tui "+p.URL {
		t.Fatalf("invalid presentation destinations: %q, %q", p.URL, p.TUI)
	}
	if p.Event != "review.ready" || len(p.ReviewID) != 26 || strings.Trim(p.ReviewID, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" ||
		p.DocumentID == "" || p.DocumentID == p.ReviewID || p.Revision == "" || p.Title == "" || p.Author == "" ||
		!filepath.IsAbs(p.Path) || ready.Archived == nil || *ready.Archived || ready.Temporary == nil {
		t.Fatalf("incomplete review.ready: %+v", ready)
	}
	p.Temporary = *ready.Temporary
	// Replaying a finished stream can exit immediately after its last line.
	if args[0] != "resume" || !slices.Contains(args, "--wait") {
		v := p.snapshot(t)
		if v.Instance == "" || v.Instance == p.ReviewID || v.DocumentID != p.DocumentID || v.Revision != p.Revision ||
			v.Presentation.ReviewID != p.ReviewID || v.Presentation.Title != p.Title || v.Presentation.Author != p.Author || v.Path != filepath.Base(p.Path) {
			t.Fatalf("snapshot does not match review.ready: %+v", v)
		}
		p.Instance = v.Instance
	}
	return p
}

func (p *livePresentation) wait(t *testing.T) {
	t.Helper()
	timer := time.AfterFunc(10*time.Second, func() { p.cmd.Process.Kill() })
	defer timer.Stop()
	extra, err := io.ReadAll(p.out)
	if exit := p.cmd.Wait(); exit != nil || err != nil || len(extra) != 0 || p.stderr.Len() != 0 {
		t.Fatalf("presentation exit %v, trailing stdout %q (%v), stderr %q", exit, extra, err, p.stderr.String())
	}
}

func (p *livePresentation) stop(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	p.wait(t)
}

func (p *livePresentation) kill(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Wait(); err == nil || p.cmd.ProcessState.Exited() {
		t.Fatalf("expected abrupt presentation termination, got %v", err)
	}
}

func rejectPresentation(t *testing.T, d draft, stdin string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	var out, diag bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = d.dir, strings.NewReader(stdin), &out, &diag
	err := cmd.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() <= 0 || out.Len() != 0 || strings.TrimSpace(diag.String()) == "" {
		t.Fatalf("doct %q: expected prompt failure on stderr only, got %v, stdout %q, stderr %q", args, err, out.String(), diag.String())
	}
	return diag.String()
}

var presentationClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (p *livePresentation) newRequest(t *testing.T, endpoint string, body any) *http.Request {
	t.Helper()
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), method, p.URL+endpoint, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}

type presentationResult struct {
	status int
	text   string
}

func sendPresentation(t *testing.T, req *http.Request) presentationResult {
	t.Helper()
	res, err := presentationClient.Do(req)
	if err != nil {
		t.Error(err)
		return presentationResult{}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Error(err)
	}
	return presentationResult{res.StatusCode, string(data)}
}

func expectPresentation(t *testing.T, req *http.Request, wantStatus int) string {
	t.Helper()
	got := sendPresentation(t, req)
	if got.status != wantStatus {
		t.Fatalf("%s: want %d, got %d: %s", req.URL.Path, wantStatus, got.status, got.text)
	}
	return got.text
}

func (p *livePresentation) request(t *testing.T, endpoint string, body any, wantStatus int) string {
	t.Helper()
	return expectPresentation(t, p.newRequest(t, endpoint, body), wantStatus)
}

func (p *livePresentation) snapshot(t *testing.T) presentationView {
	t.Helper()
	req := p.newRequest(t, "/api/document", nil)
	req.Header.Set("Doct-Questions", "1")
	return decode[presentationView](t, expectPresentation(t, req, 200))
}

func (p *livePresentation) batch(id, author, note string, finish bool, comments ...presentationComment) map[string]any {
	body := map[string]any{
		"review_id": p.ReviewID, "document_id": p.DocumentID, "instance": p.Instance,
		"revision": p.Revision, "submission_id": id, "author": author,
	}
	if note != "" {
		body["note"] = note
	}
	if finish {
		body["finish"] = true
	}
	if len(comments) != 0 {
		body["comments"] = comments
	}
	return body
}

func (p *livePresentation) submit(t *testing.T, id, author, note string, finish bool, comments ...presentationComment) presentationReceipt {
	t.Helper()
	body := p.batch(id, author, note, finish, comments...)
	text := p.request(t, "/api/review", body, 200)
	r := presentationReceipt{Finish: !finish}
	if err := json.Unmarshal([]byte(text), &r); err != nil || r.ReviewID != p.ReviewID || r.DocumentID != p.DocumentID ||
		r.Revision != p.Revision || r.Instance != p.Instance || r.SubmissionID != id || r.Finish != finish || r.Cursor < 1 ||
		r.ThreadIDs == nil || len(r.ThreadIDs) != len(comments) || slices.Contains(r.ThreadIDs, "") {
		t.Fatalf("invalid receipt for %s: %s (%v)", id, text, err)
	}
	return r
}

const presentedMarkdown = "# A\r\n\r\nCafé: worker and worker."

func TestPresentationReadyAndStream(t *testing.T) {
	const title, presenter = "Workers $(touch unexpected)\nreview.ready", "Ada\x1b[2J"
	for _, input := range []string{"file", "stdin"} {
		t.Run(input, func(t *testing.T) {
			config := isolatePresentation(t)
			d := draft{dir: localProjectDir(t)}
			args := []string{"present", "--wait", "--title", title, "--author", presenter}
			stdin := presentedMarkdown
			if input == "file" {
				d.edit(t, presentedMarkdown)
				args = append(args, path)
				stdin = "not the document"
			}
			p := startPresentation(t, d, stdin, args...)
			if !strings.HasPrefix(p.URL, "http://127.0.0.1:") || p.Title != title || p.Author != presenter || p.Temporary != (input == "stdin") {
				t.Fatalf("wrong ready metadata: %+v", p)
			}
			if p.Temporary {
				if !strings.HasPrefix(p.Path, config+string(os.PathSeparator)) {
					t.Fatalf("stdin not managed in isolated state: %s", p.Path)
				}
				for _, name := range []string{filepath.Dir(p.Path), p.Path, p.Path + ".doct.json"} {
					if info, err := os.Stat(name); err != nil || info.Mode().Perm()&0077 != 0 {
						t.Fatalf("expected private managed data: %s: %v (%v)", name, info, err)
					}
				}
			} else if p.Path != filepath.Join(d.dir, path) {
				t.Fatalf("did not present supplied file in place: %q", p.Path)
			}
			p.request(t, "/", nil, 200)
			local := decode[struct{ Markdown, Revision string }](t, d.ok(t, "read", "--json", p.Path))
			v := p.snapshot(t)
			if local.Markdown != presentedMarkdown || local.Revision != p.Revision || v.Markdown != presentedMarkdown ||
				v.Presentation.Cursor != 0 || v.Presentation.Finished || d.ok(t, "read", p.URL) != presentedMarkdown {
				t.Fatalf("ready destinations disagree: %+v, %+v", local, v)
			}

			first := p.submit(t, "submitted-round-1", "Sam", "Please compare", false, presentationComment{25, "worker", "Why this one?"})
			var events [3]params
			p.next(t, &events[0]) // not buffered until the next submission or process exit
			th := d.detail(t, p.Path, first.ThreadIDs[0])
			th.attached(t, 25, "worker")
			if th.Author != "Sam" || len(th.Messages) != 1 || th.Messages[0].Author != "Sam" || th.Messages[0].Body != "Why this one?" {
				t.Fatalf("wrong opening message: %+v", th)
			}
			second := p.submit(t, "submitted-round-2", "Sam", "Note only", false)
			finish := p.submit(t, "finished-review-3", "Sam", "", true)
			p.next(t, &events[1])
			p.next(t, &events[2])
			p.wait(t)
			for i, receipt := range []presentationReceipt{first, second, finish} {
				kind := "review.submitted"
				if receipt.Finish {
					kind = "review.finished"
				}
				e := events[i]
				if receipt.Cursor != i+1 || e["event"] != kind || e["cursor"] != float64(i+1) || e["submission_id"] != receipt.SubmissionID ||
					e["review_id"] != p.ReviewID || e["document_id"] != p.DocumentID || e["revision"] != p.Revision || e["author"] != "Sam" {
					t.Fatalf("stream disagrees with receipt %+v: %v", receipt, e)
				}
			}
			poll := decode[struct{ Events []params }](t, d.ok(t, "feedback", p.ReviewID, "--json"))
			if !reflect.DeepEqual(events[:], poll.Events) || events[0]["note"] != "Please compare" || events[1]["note"] != "Note only" {
				t.Fatalf("live and durable feedback: %v / %v", events, poll.Events)
			}
			if p.Temporary {
				if entries, err := os.ReadDir(d.dir); err != nil || len(entries) != 0 {
					t.Fatalf("stdin changed the project: %v (%v)", entries, err)
				}
			} else {
				d.check(t, true)
			}
		})
	}
}

func TestPresentationHumanReady(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	p := launchPresentation(t, d, presentedMarkdown, "present", "-", "--title", "Plan\nBrowser: bogus", "--author", "Ada\x1b[2J")
	var out strings.Builder
	for range 10 {
		line := string(p.line(t))
		out.WriteString(line)
		if _, url, ok := strings.Cut(line, "doct tui "); ok {
			url = strings.TrimSpace(url)
			contains(t, out.String(), "Plan", "Ada", "temporary", "Browser: "+url)
			exclude(t, out.String(), "\x1b", "\nBrowser: bogus")
			if !strings.HasPrefix(url, "http://127.0.0.1:") || d.ok(t, "read", url) != presentedMarkdown {
				t.Fatalf("unusable terminal destination: %q", url)
			}
			return
		}
	}
	t.Fatalf("missing terminal destination: %q", out.String())
}

func TestPresentationStartupFailures(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	d.ok(t, "comment", path, "--quote", "Café", "--body", "Preserve this")
	before := d.contents(t, path+".doct.json")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for _, args := range [][]string{
		{path, path}, {path, "--temporary", "--persistent"}, {"missing.md"}, {path, "--title", " "},
		{path, "--author", strings.Repeat("é", 2049)}, {path, "--addr", "0.0.0.0:0"}, {path, "--addr", "192.0.2.1:0"},
		{path, "--addr", ln.Addr().String()},
	} {
		rejectPresentation(t, d, "", append([]string{"present", "--json"}, args...)...)
	}
	rejectPresentation(t, d, presentedMarkdown+"\xff", "present", "-")
	t.Run("registration", func(t *testing.T) {
		for _, key := range configEnv {
			t.Setenv(key, filepath.Join(d.dir, path)) // a regular file, not a config directory
		}
		rejectPresentation(t, d, "", "present", path, "--json")
	})
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("failed startup rewrote an existing discussion")
	}
	d.check(t, true)
	d.writeFixture(t, path+".doct.json", `{"version":1,`)
	rejectPresentation(t, d, "", "present", path, "--json")
	if d.contents(t, path+".doct.json") != `{"version":1,` {
		t.Fatal("corrupt sidecar was replaced")
	}
	// Syntactically valid even at the end, so only the byte bound rejects it.
	oversize := strings.Repeat(" ", 16<<20+1)
	rejectPresentation(t, d, oversize, "present", "--json")
	d.writeFixture(t, path+".doct.json", before+oversize)
	rejectPresentation(t, d, "", "present", path, "--json")
	d.writeFixture(t, path+".doct.json", before)
	d.writeFixture(t, path, oversize)
	rejectPresentation(t, d, "", "present", path, "--json")
}

func TestPresentationResumeActivation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		signal os.Signal
		save   string
		exit   int
	}{
		{name: "interrupt", signal: os.Interrupt, exit: 130},
		{name: "terminate", signal: unix.SIGTERM, exit: 130},
		{name: "invalid replacement", save: "invalid\xff", exit: 1},
		{name: "editor save", save: "New revision: Café."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := sessionProject(t)
			d.edit(t, "Original revision.")
			first := startPresentation(t, d, "", "present", path)
			first.stop(t)
			archived := saved(first).archive(t, d)
			addr := strings.TrimPrefix(first.URL, "http://")

			// Resume has acquired the session lease and installed its signal
			// handler by the time it binds, but cannot yet activate.
			lock, err := os.Open(d.dir)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
				t.Fatal(err)
			}
			p := launchPresentation(t, d, "", "resume", first.ReviewID, "--addr", addr, "--wait", "--json")
			deadline := time.Now().Add(5 * time.Second)
			for {
				conn, err := net.DialTimeout("tcp", addr, time.Second)
				if err == nil {
					conn.Close()
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("resume did not bind: %v", err)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if tc.signal != nil {
				if err := p.cmd.Process.Signal(tc.signal); err != nil {
					t.Fatal(err)
				}
			} else {
				d.writeFixture(t, "replacement.md", tc.save)
				if err := os.Rename(filepath.Join(d.dir, "replacement.md"), first.Path); err != nil {
					t.Fatal(err)
				}
				if err := unix.Flock(int(lock.Fd()), unix.LOCK_UN); err != nil {
					t.Fatal(err)
				}
			}
			if tc.exit == 0 {
				p.next(t, p)
				v := p.snapshot(t)
				if p.Event != "review.ready" || p.Revision != v.Revision || v.Markdown != tc.save || p.Archived {
					t.Fatalf("ready %q at %s, snapshot %q at %s", p.Event, p.Revision, v.Markdown, v.Revision)
				}
				p.Instance = v.Instance
				finish := p.submit(t, "finished-after-save", "Jo", "", true)
				var event params
				p.next(t, &event)
				if event["event"] != "review.finished" || event["submission_id"] != finish.SubmissionID ||
					event["cursor"] != float64(finish.Cursor) || event["revision"] != p.Revision ||
					event["review_id"] != first.ReviewID || event["document_id"] != first.DocumentID {
					t.Fatalf("finish after save disagrees with receipt %+v: %v", finish, event)
				}
				p.wait(t)
				return
			}
			// A canceled host must exit even while the lock remains held.
			timer := time.AfterFunc(2*time.Second, func() { p.cmd.Process.Kill() })
			defer timer.Stop()
			out, err := io.ReadAll(p.out)
			exit := p.cmd.Wait()
			if err != nil || len(out) != 0 || p.cmd.ProcessState.ExitCode() != tc.exit || p.stderr.Len() == 0 {
				t.Fatalf("want exit %d without readiness, got %v, stdout %q (%v), stderr %q", tc.exit, exit, out, err, p.stderr.String())
			}
			checkSessions(t, d, archived)
			if tc.signal != nil {
				if err := unix.Flock(int(lock.Fd()), unix.LOCK_UN); err != nil {
					t.Fatal(err)
				}
			} else {
				d.edit(t, "Original revision.")
			}
			// Both the listener and the exclusive session lease are reusable.
			startPresentation(t, d, "", "resume", first.ReviewID, "--addr", addr).stop(t)
		})
	}
}

func TestPresentationHTTPBoundary(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	d.writeFixture(t, "neighbor.md", "PRIVATE-NEIGHBOR")
	p := startPresentation(t, d, "", "present", path)
	th := decode[response](t, d.ok(t, "comment", p.URL, "--quote", "Café", "--body", "Discuss", "--json")).Thread
	proposal := decode[proposal](t, d.ok(t, "suggest", path, th.ID, "--with", "Tea", "--json"))
	before := d.contents(t, path+".doct.json")
	for _, endpoint := range []string{"/neighbor.md", "/" + filepath.Base(path) + ".doct.json", p.Path, "/api/sessions", "/api/workspace"} {
		exclude(t, p.request(t, endpoint, nil, 404), d.dir, "PRIVATE-NEIGHBOR", p.DocumentID)
	}
	post := p.batch("request-boundary", "Sam", "Not allowed", false)
	for _, header := range []string{"Host", "Origin", "Content-Type"} {
		req := p.newRequest(t, "/api/review", post)
		want := 403
		switch header {
		case "Host":
			req.Host = "untrusted.invalid"
		case "Origin":
			req.Header.Set(header, "https://untrusted.invalid")
		case "Content-Type":
			req.Header.Set(header, "text/plain")
			want = 415
		}
		if got := sendPresentation(t, req); got.status != want {
			t.Fatalf("%s: got %+v, want %d", header, got, want)
		}
	}
	post["path"] = "neighbor.md"
	p.request(t, "/api/review", post, 400)
	promote := sendPresentation(t, p.newRequest(t, "/api/promote", params{"review_id": p.ReviewID, "path": "other"}))
	if promote.status != 404 && promote.status != 405 {
		t.Fatalf("unexpected HTTP administration response: %+v", promote)
	}
	raw := p.request(t, "/api/document", nil, 200)
	exclude(t, raw, d.dir, "PRIVATE-NEIGHBOR")
	view := decode[response](t, raw)
	p.request(t, "/api/threads", collaborationAction(t, view, "accept", proposal.Suggestion.ID), 403)
	if d.contents(t, path+".doct.json") != before || d.contents(t, "neighbor.md") != "PRIVATE-NEIGHBOR" || d.contents(t, path) != d.source {
		t.Fatal("rejected request mutated local files")
	}
	if r := p.submit(t, "finish-no-batches", "Sam", "", true); r.Cursor != 1 {
		t.Fatalf("ordinary activity became feedback: %+v", r)
	}
	// A non-waiting presentation stays open, but ordinary serve still has no batch API.
	ordinary := &livePresentation{URL: d.serve(t)}
	ordinaryView := decode[params](t, ordinary.request(t, "/api/document", nil, 200))
	if _, ok := ordinaryView["presentation"]; ok {
		t.Fatal("ordinary serve exposed presentation metadata")
	}
	ordinary.request(t, "/api/review", p.batch("ordinary-request", "Sam", "Not accepted", false), 404)
	d.ok(t, "reply", ordinary.URL, th.ID, "--body", "Still open")
	finished := p.snapshot(t)
	if !finished.Presentation.Finished || finished.Presentation.Cursor != 1 || len(finished.Threads) != 1 || finished.Threads[0].Status != "open" || len(finished.Threads[0].Messages) != 2 {
		t.Fatalf("finish changed discussion or blocked replies: %+v", finished)
	}
	p.stop(t) // also checks that nothing followed review.ready on stdout
	if conn, err := net.DialTimeout("tcp", strings.TrimPrefix(p.URL, "http://"), time.Second); err == nil {
		conn.Close()
		t.Fatal("presentation listener survived process exit")
	}
}

func TestPresentationRejectWholeBatch(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	p := startPresentation(t, d, "", "present", path)
	before := d.contents(t, path+".doct.json")
	first := presentationComment{0, "# A", "First"}
	valid := p.batch("submission-retry", "Sam", "All or nothing", false, first, presentationComment{25, "worker", "Second"})
	reject := func(batch map[string]any, status int) {
		t.Helper()
		text := p.request(t, "/api/review", batch, status)
		exclude(t, text, d.dir, "thread_ids")
		if decode[struct{ Error string }](t, text).Error == "" || d.contents(t, path+".doct.json") != before {
			t.Fatalf("missing conflict or partial publication: %s", text)
		}
	}
	for key := range valid {
		if key == "comments" || key == "note" {
			continue
		}
		bad := maps.Clone(valid)
		delete(bad, key)
		reject(bad, 400)
	}
	for _, tc := range []struct {
		key    string
		value  any
		status int
	}{
		{"instance", p.ReviewID, 409}, {"review_id", p.Instance, 409}, {"document_id", p.ReviewID, 409},
		{"finish", true, 400}, {"author", " ", 400}, {"author", strings.Repeat("é", 2049), 400},
		{"submission_id", "too-short", 400}, {"note", strings.Repeat("x", 1<<20), 413},
		{"comments", slices.Repeat([]presentationComment{first}, 101), 400},
		{"comments", []any{first, params{"quote": "# A", "body": "No start"}}, 400},
		{"comments", []presentationComment{first, {24, "worker", "Off by one"}}, 400},
		{"comments", []presentationComment{first, {11, "é", "Split character"}}, 400},
		{"comments", []presentationComment{first, {25, "worker", " "}}, 400},
	} {
		bad := maps.Clone(valid)
		bad[tc.key] = tc.value
		reject(bad, tc.status)
	}
	reject(p.batch("submission-retry", "Sam", "", false), 400)
	d.edit(t, strings.Replace(d.source, ".", "!", 1)) // same length, mtime and both target ranges
	reject(valid, 409)
	if v := p.snapshot(t); len(v.Threads) != 0 || v.Presentation.Cursor != 0 || v.Presentation.Finished {
		t.Fatalf("failed submission visible: %+v", v)
	}
	d.check(t, true)
}

func (p *livePresentation) race(t *testing.T, a, b map[string]any) [2]presentationResult {
	t.Helper()
	var results [2]presentationResult
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, body := range []map[string]any{a, b} {
		req := p.newRequest(t, "/api/review", body)
		wg.Go(func() {
			<-start
			results[i] = sendPresentation(t, req)
		})
	}
	close(start)
	wg.Wait()
	return results
}

func TestPresentationLostReceiptAndRaces(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	p := startPresentation(t, d, "", "present", path)
	comments := []presentationComment{{25, "worker", "Later"}, {14, "worker", "Earlier"}}
	lost := p.batch("lost-receipt-001", "Sam", "Together", false, comments...)
	res, err := presentationClient.Do(p.newRequest(t, "/api/review", lost))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close() // discard the receipt; establish publication through an independent reader
	v := p.snapshot(t)
	if v.Presentation.Cursor != 1 || v.Presentation.Finished || len(v.Threads) != 2 {
		t.Fatalf("incomplete first submission: %+v", v)
	}
	for i, c := range comments {
		v.Threads[i].attached(t, c.Start, c.Quote)
		if len(v.Threads[i].Messages) != 1 || v.Threads[i].Messages[0].Body != c.Body {
			t.Fatalf("wrong opening message: %+v", v.Threads[i])
		}
	}
	before := d.contents(t, path+".doct.json")
	collision := maps.Clone(lost)
	collision["note"] = "Changed"
	p.request(t, "/api/review", collision, 409)
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("operation ID collision rewrote the review")
	}

	double := p.batch("double-action-02", "Sam", "Once", false, comments[0])
	both := p.race(t, double, double)
	if both[0].status != 200 || both[1].status != 200 || !reflect.DeepEqual(decode[params](t, both[0].text), decode[params](t, both[1].text)) {
		t.Fatalf("concurrent retry did not return one receipt: %+v", both)
	}
	if r := decode[presentationReceipt](t, both[0].text); r.Cursor != 2 || len(r.ThreadIDs) != 1 {
		t.Fatalf("wrong concurrent receipt: %+v", r)
	}
	send := p.batch("race-new-batch-3", "Sam", "", false, comments...)
	finish := p.batch("race-to-finish-4", "Pat", "", true)
	race := p.race(t, send, finish)
	if race[1].status != 200 || race[0].status != 200 && race[0].status != 409 {
		t.Fatalf("unexpected send/finish results: %+v", race)
	}
	cursor, threads := 3, 3
	if race[0].status == 200 {
		cursor, threads = 4, 5
		if r := decode[presentationReceipt](t, race[0].text); r.Cursor != 3 || len(r.ThreadIDs) != 2 {
			t.Fatalf("batch did not precede finish: %+v", r)
		}
	}
	if r := decode[presentationReceipt](t, race[1].text); !r.Finish || r.Cursor != cursor {
		t.Fatalf("finish not terminal: %+v", r)
	}
	closed := p.snapshot(t)
	if !closed.Presentation.Finished || closed.Presentation.Cursor != cursor || len(closed.Threads) != threads {
		t.Fatalf("non-atomic send/finish: %+v", closed)
	}
	before = d.contents(t, path+".doct.json")
	for _, finish := range []bool{false, true} {
		late := p.batch("another-action-5", "Sam", "", finish)
		if !finish {
			late["note"] = "Too late"
		}
		p.request(t, "/api/review", late, 409)
	}
	d.edit(t, "Moved\n"+d.source)
	replayed := p.submit(t, "lost-receipt-001", "Sam", "Together", false, comments...)
	if replayed.Cursor != 1 || !slices.Equal(replayed.ThreadIDs, []string{v.Threads[0].ID, v.Threads[1].ID}) || d.contents(t, path+".doct.json") != before {
		t.Fatalf("lost receipt replay changed the finished review: %+v", replayed)
	}
	other := newDraft(t, d.source)
	other.ok(t, "init", path)
	replacement := other.contents(t, path+".doct.json")
	d.writeFixture(t, path+".doct.json", replacement)
	exclude(t, p.request(t, "/api/review", lost, 404), d.dir, "thread_ids", v.Threads[0].ID)
	if d.contents(t, path+".doct.json") != replacement {
		t.Fatal("retry targeted a substituted review")
	}
	d.check(t, true)
}
