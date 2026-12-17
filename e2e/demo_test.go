//go:build linux || darwin

package e2e

import (
	"bufio"
	"maps"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Unlike present, demo must reach readiness without waiting for EOF on stdin.
func humanDemo(t *testing.T, d draft) (*livePresentation, string) {
	t.Helper()
	p := &livePresentation{cmd: exec.Command(binary, "demo")}
	p.cmd.Dir, p.cmd.Stderr = d.dir, &p.stderr
	stdin, err := p.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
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
	var text strings.Builder
	for range 24 {
		line := string(p.line(t))
		text.WriteString(line)
		if url, ok := strings.CutPrefix(line, "Browser: "); ok {
			p.URL = strings.TrimSpace(url)
		}
		if strings.HasPrefix(line, "doct cleanup ") {
			return p, text.String()
		}
	}
	t.Fatalf("missing cleanup steps: %q", text.String())
	return nil, ""
}

// Check the advertised destinations against both the live snapshot and the
// local catalog, independently of the human or structured readiness output.
func freshDemo(t *testing.T, d draft, home string, p *livePresentation) (savedPresentation, presentationView) {
	t.Helper()
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(p.URL, "http://"))
	if err != nil || addr.Addr().String() != "127.0.0.1" || addr.Port() == 0 || p.URL != "http://"+addr.String() {
		t.Fatalf("expected open loopback URL, got %q", p.URL)
	}
	v := p.snapshot(t)
	if !strings.HasPrefix(v.Markdown, "# Try doct\n\nRetry failed jobs after 30 seconds.") ||
		v.Presentation.Cursor != 0 || v.Presentation.Finished || len(v.Threads) != 0 ||
		v.Presentation.ReviewID == "" || v.DocumentID == "" || v.Revision == "" || v.Instance == "" {
		t.Fatalf("expected a fresh sample ready for a first comment: %+v", v)
	}
	p.request(t, "/", nil, 200)
	list := decode[struct{ Sessions []savedPresentation }](t, d.ok(t, "sessions", "--json"))
	var sample savedPresentation
	for _, s := range list.Sessions {
		if s.ReviewID == v.Presentation.ReviewID {
			sample = s
			break
		}
	}
	if !sample.Temporary || sample.Archived || !strings.HasPrefix(sample.Path, home+"/") || sample.DocumentID != v.DocumentID ||
		sample.Title == "" || sample.Title != v.Presentation.Title || sample.Author == "" || sample.Author != v.Presentation.Author {
		t.Fatalf("demo does not match a managed temporary review: %+v, %+v", sample, v)
	}
	for _, name := range []string{filepath.Dir(sample.Path), sample.Path, sample.Path + ".doct.json"} {
		if info, err := os.Lstat(name); err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("expected private managed storage: %s: %v (%v)", name, info, err)
		}
	}
	if d.ok(t, "read", p.URL) != v.Markdown || d.ok(t, "read", sample.Path) != v.Markdown {
		t.Fatal("demo destinations disagree with the saved source")
	}
	return sample, v
}

func TestDemoFirstReviewAndCleanup(t *testing.T) {
	home := isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	t.Setenv("PATH", "")
	first, steps := humanDemo(t, d)
	one, v := freshDemo(t, d, home, first)
	contains(t, steps, "Review: "+one.ReviewID, "temporary", "Terminal: doct tui "+first.URL+"\n",
		"30 seconds", "Queue comment", "Preview review", "Send review", "Ctrl-C", "stop",
		"doct archive "+one.ReviewID+"\ndoct cleanup "+one.ReviewID+"\n")
	contains(t, strings.ToLower(steps), "loopback", "anyone", "select")
	d.reject(t, "archive", one.ReviewID)
	d.reject(t, "cleanup", one.ReviewID)

	first.ReviewID, first.DocumentID, first.Instance, first.Revision = one.ReviewID, one.DocumentID, v.Instance, v.Revision
	const quote = "30 seconds"
	start := strings.Index(v.Markdown, quote)
	receipt := first.submit(t, "demo-first-comment", "Pat", "", false, presentationComment{start, quote, "Why wait?"})
	first.stop(t)
	if conn, err := net.DialTimeout("tcp", strings.TrimPrefix(first.URL, "http://"), time.Second); err == nil {
		conn.Close()
		t.Fatal("demo listener survived Ctrl-C")
	}
	d.reject(t, "cleanup", one.ReviewID) // Stopped, but not archived.
	checkSessions(t, d, one)
	th := d.detail(t, one.Path, receipt.ThreadIDs[0])
	th.attached(t, start, quote)
	if len(th.Messages) != 1 || th.Messages[0].Author != "Pat" || th.Messages[0].Body != "Why wait?" {
		t.Fatalf("stopping the demo lost the submitted comment: %+v", th)
	}
	if entries, err := os.ReadDir(d.dir); err != nil || len(entries) != 0 {
		t.Fatalf("demo left files in the working directory: %v (%v)", entries, err)
	}

	// Even an identical document in the working directory has its own review.
	d.edit(t, v.Markdown)
	project := d.json(t, "comment", path, "--quote", "Retry failed jobs", "--body", "Project only", "--json")
	before := boundaryFiles(t, d)
	second := launchPresentation(t, d, "Not the demo document", "demo", "--json")
	var ready map[string]any
	second.next(t, &ready)
	second.URL, _ = ready["url"].(string)
	two, next := freshDemo(t, d, home, second)
	want := map[string]any{
		"event": "review.ready", "review_id": two.ReviewID, "document_id": two.DocumentID, "revision": next.Revision,
		"title": two.Title, "author": two.Author, "temporary": true, "archived": false,
		"path": two.Path, "url": second.URL, "tui": "doct tui " + second.URL,
	}
	if !reflect.DeepEqual(ready, want) {
		t.Fatalf("demo --json: got %+v, want %+v", ready, want)
	}
	if one.ReviewID == two.ReviewID || one.DocumentID == two.DocumentID || two.DocumentID == project.DocumentID ||
		filepath.Dir(one.Path) == filepath.Dir(two.Path) || next.Markdown != v.Markdown {
		t.Fatalf("expected independent presentations of the built-in sample: %+v, %+v", one, two)
	}
	checkSessions(t, d, one, two)
	keep := draft{dir: filepath.Dir(two.Path)}
	review := keep.contents(t, filepath.Base(two.Path)+".doct.json")
	d.ok(t, "archive", one.ReviewID)
	one.Archived = true
	checkSessions(t, d, one, two)
	d.ok(t, "cleanup", one.ReviewID)
	store := draft{dir: filepath.Dir(one.Path)}
	name := filepath.Base(one.Path)
	store.absentLocal(t, name, name+".doct.json")
	checkSessions(t, d, two)
	if live := second.snapshot(t); live.DocumentID != two.DocumentID || live.Markdown != next.Markdown {
		t.Fatal("cleaning the first demo disturbed the running second demo")
	}
	second.stop(t) // Also requires no output after the one JSON line.
	two.checkPair(t, next.Markdown, review)
	if !maps.Equal(before, boundaryFiles(t, d)) {
		t.Fatal("demo changed the project or its discussion")
	}
	d.check(t, true)
	d.detail(t, path, project.Thread.ID).attached(t, strings.Index(d.source, "Retry failed jobs"), "Retry failed jobs")
}

func TestDemoStartupFailures(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := newDraft(t, "Not the sample")
	before := boundaryFiles(t, home, d)
	for _, args := range [][]string{
		{path}, {"-"}, {"--asset", "image.png"}, {"--addr", "127.0.0.1:0"},
		{"--persistent"}, {"--wait"}, {"--json", "--json"}, {"--json", path},
	} {
		rejectPresentation(t, d, "Private input", append([]string{"demo"}, args...)...)
	}
	t.Run("registration", func(t *testing.T) {
		for _, key := range configEnv {
			t.Setenv(key, filepath.Join(d.dir, path)) // A regular file, not a configuration directory.
		}
		rejectPresentation(t, d, "", "demo", "--json")
	})
	if !maps.Equal(before, boundaryFiles(t, home, d)) {
		t.Fatal("failed demo startup left files behind or changed an existing document")
	}
	checkSessions(t, d)
}
