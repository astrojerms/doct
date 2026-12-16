package e2e

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"
)

func visualTUI(t *testing.T, dir, scenario string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", append([]string{
		"-I", "-B", "tui_visuals.py", binary, dir, scenario,
	}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("terminal %s: %v\n%s", scenario, err, out)
	}
}

func TestTUIVisuals(t *testing.T) {
	for _, scenario := range []string{"drawings", "checks", "panel"} {
		t.Run(scenario, func(t *testing.T) {
			visualTUI(t, t.TempDir(), scenario)
		})
	}
}

func TestTUIVisualsInert(t *testing.T) {
	var requests atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remote.Close()
	d := newDraft(t, "![Sibling](hidden.png)\n\n![Remote]("+remote.URL+"/pic.png)\n\n"+
		"[Ordinary link](allowed.png)\n\n`![Not an image](allowed.png)`\n\n"+
		"~~~mermaid\nflowchart LR\nA --> B\nB -->\n~~~\n\n"+
		"~~~mermaid\nflowchart LR\nA --> B\nclick A \""+remote.URL+"\"\n~~~\n\n"+
		"~~~mermaid\nflowchart LR\nA[Ready] --> B[Done]\n~~~\n\nStill readable.\n")
	d.writeFixture(t, "hidden.png", planPNG(t, 2))
	d.writeFixture(t, "allowed.png", planPNG(t, 3))
	// An absent thumbnail alone doesn't establish that the file stayed closed.
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if _, err := unix.InotifyAddWatch(fd, filepath.Join(d.dir, "hidden.png"), unix.IN_OPEN); err != nil {
		t.Fatal(err)
	}
	visualTUI(t, d.dir, "inert")
	var event [unix.SizeofInotifyEvent]byte
	if n, err := unix.Read(fd, event[:]); err != unix.EAGAIN {
		t.Fatalf("ungranted sibling: read %d event bytes, error %v", n, err)
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("terminal made %d requests to a document destination", n)
	}
}

func TestTUIVisualsPrivate(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "~~~mermaid\r\nsequenceDiagram\r\n%% id: delivery\r\n"+
		"participant W as Worker\r\nparticipant Q as Queue\r\n"+
		"%% edge: first\r\nW->>Q: Save\r\n%% edge: retry\r\nW->>Q: Save\r\n~~~\r\n\r\n"+
		"![Granted remotely](panel.png)\r\n")
	d.writeFixture(t, "panel.png", planPNG(t, 2))
	p := startPresentation(t, d, "", "present", path, "--asset", "panel.png")
	visualTUI(t, d.dir, "private", p.URL)
	p.stop(t)
	if d.contents(t, path) != d.source {
		t.Fatal("private feedback changed the source")
	}
}
