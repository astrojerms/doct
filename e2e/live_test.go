package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func (d draft) serve(t *testing.T) string {
	t.Helper()
	return d.serveWith(t, "--addr", "127.0.0.1:0")
}

func (d draft) serveWith(t *testing.T, flags ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, append([]string{"serve", path}, flags...)...)
	cmd.Dir, cmd.Stderr = d.dir, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// The test context is canceled before cleanup, including on assertion failures.
	t.Cleanup(func() {
		if err := cmd.Wait(); err != nil && err != t.Context().Err() {
			t.Errorf("stopping doct serve: %v", err)
		}
	})
	timer := time.AfterFunc(10*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("reading session URL: %v", err)
	}
	base := strings.TrimSuffix(line, "\n")
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(base, "http://"))
	if err != nil || addr.Addr().String() != "127.0.0.1" || addr.Port() == 0 || base != "http://"+addr.String() {
		t.Fatalf("unexpected session URL %q", base)
	}
	return base
}

func TestLiveURLReview(t *testing.T) {
	d := newDraft(t, "# Café\r\n\r\né go *go* with a queue.")
	base := d.serve(t)
	if out := d.ok(t, "read", base); out != d.source {
		t.Fatalf("URL read changed Markdown: %q", out)
	}
	rev := d.json(t, "read", "--json", path).Revision
	var read map[string]string
	out := d.ok(t, "read", "--json", base)
	if err := json.Unmarshal([]byte(out), &read); err != nil || !maps.Equal(read, map[string]string{
		"path": base, "revision": rev, "markdown": d.source,
	}) {
		t.Fatalf("URL read --json: %q (%v)", out, err)
	}
	d.check(t, false)

	review := func(op string, args ...string) response {
		t.Helper()
		cmd := append([]string{op, base}, args...)
		out := d.ok(t, append(cmd, "--json")...)
		var result response
		if err := json.Unmarshal([]byte(out), &result); err != nil || result.Path != base || result.Revision != rev {
			t.Fatalf("URL %s: %q (%v)", op, out, err)
		}
		return result
	}
	id := review("init").DocumentID
	start := strings.LastIndex(d.source, "go")
	h := review("highlight", "--quote", "go", "--start", fmt.Sprint(start), "--revision", rev)
	h.Thread.attached(t, start, "go")
	if id == "" || h.DocumentID != id || h.Thread.Author != "Alex" {
		t.Fatalf("unexpected URL highlight: %+v", h)
	}
	c := review("comment", "--quote", "queue", "--body", "Why?", "--author", "Jo").Thread
	// Exercise the same review lock across an HTTP request and an offline process.
	var writers sync.WaitGroup
	for _, target := range []string{path, base} {
		writers.Go(func() {
			_, stderr, err := d.run(t, "reply", target, c.ID, "--body", "From "+target)
			if err != nil || stderr != "" {
				t.Errorf("reply %s: %v, %s", target, err, stderr)
			}
		})
	}
	writers.Wait()
	messages := review("thread", c.ID).Thread.Messages
	local := d.json(t, "thread", path, c.ID, "--json").Thread
	if !slices.Equal(messages, local.Messages) || len(messages) != 3 || messages[0].Body != "Why?" || messages[0].Author != "Jo" {
		t.Fatalf("session and local conversation: %+v, %+v", messages, local.Messages)
	}
	for _, target := range []string{path, base} {
		if !slices.ContainsFunc(messages[1:], func(m message) bool { return m.Body == "From "+target }) {
			t.Errorf("missing reply from %q: %+v", target, messages)
		}
	}
	review("resolve", c.ID)
	if open := review("threads", "--open").Threads; len(open) != 1 || open[0].ID != h.Thread.ID {
		t.Fatalf("open threads after resolve: %+v", open)
	}
	d.rejectUpdate(t, "reply", base, c.ID, "--body", "closed", "--json")
	review("reopen", c.ID)
	d.edit(t, "Use a queue instead.")
	d.rejectUpdate(t, "comment", base, "--revision", rev, "--quote", "queue", "--body", "stale", "--json")
	rev = d.json(t, "read", "--json", path).Revision
	moved := review("reattach", c.ID, "--quote", "instead").Thread
	moved.attached(t, strings.Index(d.source, "instead"), "instead")
	if moved.OriginalQuote != "queue" || moved.Status != "open" || !slices.Equal(moved.Messages, messages) {
		t.Fatalf("unexpected reattachment: %+v", moved)
	}
	d.check(t, true)
}

func TestLiveHTTPAndEvents(t *testing.T) {
	d := newDraft(t, "# Plan A\r\n\r\nUse **one** queue.")
	base := d.serve(t)
	client := http.Client{Timeout: 10 * time.Second}
	get := func(endpoint string) *http.Response {
		t.Helper()
		res, err := client.Get(base + endpoint)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			t.Fatalf("GET %s: %s", endpoint, res.Status)
		}
		return res
	}
	snapshot := func() response {
		t.Helper()
		res := get("/api/document")
		defer res.Body.Close()
		var view struct {
			response
			Markdown, HTML string
		}
		if err := json.NewDecoder(res.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		if view.Path != filepath.Base(path) || view.Markdown != d.source || view.Revision != d.json(t, "read", "--json", path).Revision {
			t.Fatalf("unexpected document snapshot: %+v", view)
		}
		contains(t, view.HTML, "<strong>", "one")
		return view.response
	}
	stream := get("/api/events")
	defer stream.Body.Close()
	contains(t, stream.Header.Get("Content-Type"), "text/event-stream")
	scanner := bufio.NewScanner(stream.Body)
	next := func() {
		t.Helper()
		data := false
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				data = true
			}
			if line == "" && data {
				return
			}
		}
		t.Fatalf("expected an SSE data event: %v", scanner.Err())
	}
	next()
	initial := snapshot()
	if initial.DocumentID != "" || initial.Threads == nil || len(initial.Threads) != 0 {
		t.Fatalf("unexpected initial review: %+v", initial)
	}
	d.check(t, false)

	// Neither the length nor the modification time changes, and the quote still matches.
	d.edit(t, strings.Replace(d.source, "Plan A", "Plan B", 1))
	next()
	if snapshot().Revision == initial.Revision {
		t.Fatal("stale Markdown after change event")
	}
	for _, guard := range []string{`"revision":"` + initial.Revision + `",`, ""} {
		body := `{` + guard + `"op":"highlight","quote":"one","author":"Pat"}`
		res, err := client.Post(base+"/api/threads", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var problem struct{ Error string }
		err = json.NewDecoder(res.Body).Decode(&problem)
		res.Body.Close()
		if err != nil || problem.Error == "" || res.StatusCode/100 != 4 || (guard != "" && res.StatusCode != http.StatusConflict) {
			t.Fatalf("guard %q: %s, %+v (%v)", guard, res.Status, problem, err)
		}
		d.check(t, false)
	}
	h := d.json(t, "highlight", path, "--quote", "one", "--json")
	next()
	got := snapshot()
	if got.DocumentID != h.DocumentID || len(got.Threads) != 1 || got.Threads[0].ID != h.Thread.ID {
		t.Fatalf("stale review after change event: %+v", got)
	}
	got.Threads[0].attached(t, strings.Index(d.source, "one"), "one")
	d.check(t, true)
}
