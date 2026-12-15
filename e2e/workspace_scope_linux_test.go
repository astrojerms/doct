package e2e

import (
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// A filtered JSON result alone cannot prove that neither the server nor a
// remote MCP discovery pass read a document outside the effective scope.
func TestWorkspaceHTTPSNarrowBeforeOpening(t *testing.T) {
	w := newRemoteProject(t)
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	for _, id := range []string{"extra_grant", "no_grant"} {
		for _, name := range []string{remotePaths[id], remoteReview(id)} {
			if _, err := unix.InotifyAddWatch(fd, filepath.Join(w.dir, name), unix.IN_OPEN); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.startWorkspace(t, w.dir)
	a := w.api(t)
	for _, op := range []string{"list", "search", "inbox"} {
		q := params{"op": op, "allow": []string{"alpha", "no_grant"}}
		if op == "search" {
			q["query"] = "owner"
		}
		out := a.workspace(w.bot, "/api/workspace", q, 200)
		w.limited(t, out)
		contains(t, out, "a/notes.md")
		exclude(t, out, "b/notes.md", "c/notes.md")
	}
	a.workspace(w.bot, "/d/no_grant/api/document", nil, 404)
	a.workspace(w.writer, "/d/extra_grant/api/events", nil, 404)
	w.limited(t, w.cli(t, w.editor, true, "workspace", w.base, "search", "--query", "owner", "--json"))
	c := w.tools(t, "proposer")
	workspaceToolIDs(t, c)
	c.call(t, "tree", params{})
	c.call(t, "workspace_search", params{"query": "owner"})
	c.call(t, "workspace_inbox", params{})
	c.denied(t, "read", params{"document_id": "extra_grant"})
	c.denied(t, "read", params{"document_id": "no_grant"})
	var events [4096]byte
	if _, err := unix.Read(fd, events[:]); !errors.Is(err, unix.EAGAIN) {
		t.Fatalf("unexpected access outside the effective scope: %v", err)
	}
	// Positive control: the same bearer, unrestricted by the MCP launch,
	// really does read D. Events are queued synchronously by open(2).
	contains(t, a.workspace(w.bot, "/d/extra_grant/api/document", nil, 200), "LaunchPrivate")
	if n, err := unix.Read(fd, events[:]); err != nil || n < unix.SizeofInotifyEvent {
		t.Fatalf("authorized read not observed: %v", err)
	}
}
