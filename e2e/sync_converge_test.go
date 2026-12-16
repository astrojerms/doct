//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Use only the paths and IDs printed by the CLI to drive subsequent commands.
type convergeResult struct {
	Work, Hub, State, Plan, Deferral string
	DocumentID                       string `json:"document_id"`
	WorkRevision                     string `json:"work_revision"`
	HubRevision                      string `json:"hub_revision"`
	Conflicts                        []convergeConflict
	Changes                          []convergeChange
}

func (r convergeResult) local() draft { return draft{dir: filepath.Dir(r.Work)} }

func runConverge(t *testing.T, d draft, state string, args ...string) convergeResult {
	t.Helper()
	out := d.ok(t, append(append([]string{"sync"}, args...), "--json")...)
	r := decode[convergeResult](t, out)
	if r.State != state || r.DocumentID == "" || r.WorkRevision == "" || r.HubRevision == "" ||
		(state == "ready" || state == "conflicts") && r.Plan == "" || (state == "conflicts" && len(r.Conflicts) == 0) {
		t.Fatalf("sync %q: expected %s with review context, got %s", args, state, out)
	}
	return r
}

func checkoutConverge(t *testing.T, hub draft, name string) convergeResult {
	t.Helper()
	dir := filepath.Join(localProjectDir(t), name)
	r := runConverge(t, hub, "checkout", "checkout", path, dir)
	if r.Hub != filepath.Join(hub.dir, path) || r.Work != filepath.Join(dir, path) || r.WorkRevision != r.HubRevision {
		t.Fatalf("wrong checkout endpoints: %+v", r)
	}
	return r
}

func (r convergeResult) next(t *testing.T, op, state string, flags ...string) convergeResult {
	t.Helper()
	got := runConverge(t, r.local(), state, append([]string{op, r.Work, r.Hub}, flags...)...)
	if got.Work != r.Work || got.Hub != r.Hub || got.DocumentID != r.DocumentID {
		t.Fatalf("%s changed the review binding: %+v", op, got)
	}
	return got
}

func (r convergeResult) publish(t *testing.T, choices ...string) {
	t.Helper()
	got := r.next(t, "apply", "applied", append([]string{"--plan", r.Plan}, choices...)...)
	if got.WorkRevision != got.HubRevision || got.WorkRevision != r.local().json(t, "read", "--json", path).Revision {
		t.Fatalf("apply did not report the resulting revision: %+v", got)
	}
}

func (r convergeResult) reconnect(t *testing.T) {
	t.Helper()
	r.next(t, "preview", "ready").publish(t)
}

// Detect even a byte-identical replacement during preview, rejection or defer.
func preservePairs(t *testing.T, pairs ...draft) func() {
	t.Helper()
	type snapshot struct {
		file string
		info os.FileInfo
		body string
	}
	var before []snapshot
	for _, d := range pairs {
		for _, name := range []string{path, path + ".doct.json"} {
			file := filepath.Join(d.dir, name)
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			before = append(before, snapshot{file, info, d.contents(t, name)})
		}
	}
	return func() {
		t.Helper()
		for _, s := range before {
			info, err := os.Stat(s.file)
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(s.file)
			if err != nil || string(body) != s.body || !os.SameFile(s.info, info) || !s.info.ModTime().Equal(info.ModTime()) {
				t.Fatalf("unexpected write to %s: %v", s.file, err)
			}
		}
	}
}

// Posting order is defined per contributor, not by timestamp or return order.
func checkConvergedMessages(t *testing.T, got []message, sequences ...[]message) {
	t.Helper()
	seen := map[string]bool{}
	for _, seq := range sequences {
		last := -1
		for _, want := range seq {
			i := slices.IndexFunc(got, func(m message) bool { return m.ID == want.ID })
			if want.ID == "" || seen[want.ID] || i <= last || !reflect.DeepEqual(got[i], want) {
				t.Fatalf("missing, changed or reordered message %+v in %+v", want, got)
			}
			last, seen[want.ID] = i, true
		}
	}
	if len(got) != len(seen) {
		t.Fatalf("unexpected or duplicate messages: %+v", got)
	}
}

func TestSyncConvergeOffline(t *testing.T) {
	const title = "# Draft\r\n"
	const ready = "# Ready\r\n"
	const question = "How many queues should we run?\r\n"
	const oldA, oldB = "Café: one\r\n", "Cache: local\r\n"
	const newA, newB = "Café: two  \r\n", "Cache: shared\r\n"
	const end = "Closing notes."
	const merged = ready + question + newA + newB + end
	for _, first := range []int{0, 1} {
		names := []string{"Ada", "Bo"}
		t.Run(names[first]+" first", func(t *testing.T) {
			isolatePresentation(t)
			hub := newDraft(t, title+question+oldA+oldB+end)
			opened := hub.json(t, "comment", path, "--quote", "queues", "--body", "Size?", "--json")
			id := opened.Thread.ID
			unchanged := preservePairs(t, hub)
			copies := []convergeResult{checkoutConverge(t, hub, names[0]), checkoutConverge(t, hub, names[1])}
			away := filepath.Join(localProjectDir(t), "disconnected")
			if err := os.Rename(hub.dir, away); err != nil {
				t.Fatal(err)
			}
			var replies [2][]message
			var notes [2]thread
			for i, c := range copies {
				d := c.local()
				d.edit(t, []string{ready + question + newA + oldB + end, ready + question + oldA + newB + end}[i])
				quote := []string{"two", "shared"}[i]
				notes[i] = d.json(t, "comment", path, "--quote", quote, "--body", "Check capacity", "--author", names[i], "--json").Thread
				d.ok(t, "reply", path, id, "--body", "Agreed", "--author", names[i])
				replies[i] = d.json(t, "reply", path, id, "--body", "See my correction", "--author", names[i], "--json").Thread.Messages[1:]
				if len(replies[i]) != 2 || c.DocumentID != opened.DocumentID {
					t.Fatal("offline review lost its conversation")
				}
			}
			ada, bo := copies[0].local(), copies[1].local()
			mark := ada.json(t, "highlight", path, "--quote", "Closing", "--author", names[0], "--json").Thread
			ada.ok(t, "assign", path, id, "--to", "Sam")
			bo.ok(t, "resolve", path, id)
			ada.reject(t, "sync", "preview", copies[0].Work, copies[0].Hub, "--json")
			if err := os.Rename(away, hub.dir); err != nil {
				t.Fatal(err)
			}
			unchanged()

			a, b := copies[first], copies[1-first]
			stale := b.next(t, "preview", "ready")
			a.reconnect(t)
			intact := preservePairs(t, hub, b.local())
			b.local().reject(t, "sync", "apply", b.Work, b.Hub, "--plan", stale.Plan, "--json")
			intact()
			b.reconnect(t)
			a.reconnect(t)
			intact = preservePairs(t, hub, ada, bo)
			for _, c := range copies {
				current := c.next(t, "preview", "unchanged")
				current.next(t, "apply", "unchanged", "--plan", current.Plan)
			}
			intact()
			var agreed []thread
			for _, d := range []draft{hub, ada, bo} {
				stored := decode[struct {
					Version int
					Threads []agentThread
				}](t, d.contents(t, path+".doct.json"))
				view := d.json(t, "threads", path, "--json")
				if d.contents(t, path) != merged || stored.Version != 1 || len(stored.Threads) != 4 || stored.Threads[0].Assignee != "Sam" ||
					view.DocumentID != opened.DocumentID || len(view.Threads) != 4 || view.Threads[0].ID != id || view.Threads[0].Status != "resolved" {
					t.Fatalf("incomplete reconciliation in %s: %+v", d.dir, view)
				}
				if agreed != nil && !reflect.DeepEqual(agreed, view.Threads) {
					t.Fatal("reviewers see different discussions or order")
				}
				agreed = view.Threads
				checkConvergedMessages(t, view.Threads[0].Messages, opened.Thread.Messages, replies[0], replies[1])
				for _, want := range []thread{notes[0], notes[1], mark} {
					i := slices.IndexFunc(view.Threads, func(th thread) bool { return th.ID == want.ID })
					if i < 1 || view.Threads[i].Author != want.Author || !reflect.DeepEqual(view.Threads[i].Messages, want.Messages) {
						t.Fatalf("lost offline selection %+v", want)
					}
					view.Threads[i].attached(t, strings.Index(merged, want.OriginalQuote), want.OriginalQuote)
				}
			}
		})
	}
}

func TestSyncConvergeIdenticalAndReverse(t *testing.T) {
	isolatePresentation(t)
	const draftText, ready = "Stage: draft\n", "Stage: ready\n"
	hub := newDraft(t, draftText)
	opened := hub.json(t, "highlight", path, "--quote", "Stage", "--json")
	id := opened.Thread.ID
	work := draft{dir: filepath.Join(localProjectDir(t), "reviewer")}
	human := hub.ok(t, "sync", "checkout", path, work.dir)
	hubPath, workPath := filepath.Join(hub.dir, path), filepath.Join(work.dir, path)
	contains(t, human, hubPath, workPath, opened.DocumentID, "plaintext", "doct tui", "doct edit", "doct sync preview")
	c := runConverge(t, work, "unchanged", "preview", workPath, hubPath)
	for _, d := range []*draft{&hub, &work} {
		d.edit(t, ready)
		d.ok(t, "resolve", path, id)
	}
	unchanged := preservePairs(t, work, hub)
	c.reconnect(t)
	c.next(t, "preview", "unchanged")
	unchanged()
	for _, d := range []draft{work, hub} {
		if len(d.revisions(t).Entries) != 0 {
			t.Fatal("identical changes created history")
		}
	}
	work.edit(t, draftText)
	work.ok(t, "reopen", path, id)
	c.reconnect(t)
	if hub.contents(t, path) != draftText || hub.json(t, "thread", path, id, "--json").Thread.Status != "open" {
		t.Fatal("replayed the old change instead of accepting a deliberate reversal")
	}
	h := hub.revisions(t)
	if len(h.Entries) != 2 || h.Entries[1].Kind != "sync" || len(work.revisions(t).Entries) != 0 {
		t.Fatalf("wrong reversal history: %+v", h)
	}
	hub.checkVersion(t, h.Entries[0].ID, h.Entries[0].Revision, ready)
	hub.checkVersion(t, h.Entries[1].ID, h.Revision, draftText)
	c.next(t, "preview", "unchanged")
	if !reflect.DeepEqual(hub.revisions(t), h) {
		t.Fatal("reconnect created another checkpoint")
	}
}
