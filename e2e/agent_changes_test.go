package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Both watch and MCP must flush complete JSON lines while stdin is still open.
func (d draft) stream(t *testing.T, args ...string) (*json.Encoder, func() string) {
	t.Helper()
	return d.streamChecked(t, nil, args...)
}

func (d draft) streamChecked(t *testing.T, check func(string), args ...string) (*json.Encoder, func() string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir, cmd.Stderr = d.dir, os.Stderr
	var stderr bytes.Buffer
	if check != nil {
		cmd.Stderr = &stderr
	}
	cmd.Env = append(cmd.Environ(), "DOCT_AUTHOR=Alex")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// t.Context is canceled before cleanup, including when an assertion fails.
	t.Cleanup(func() {
		cmd.Wait()
		if check != nil {
			check(stderr.String())
		}
	})
	r := bufio.NewReader(out)
	return json.NewEncoder(in), func() string {
		t.Helper()
		line, err := r.ReadString('\n')
		if check != nil {
			check(line)
		}
		if err != nil {
			t.Fatalf("doct %q: expected a JSON line, got %q (%v, context: %v)", args, line, err, ctx.Err())
		}
		return line
	}
}

type section struct {
	ID, Heading, Markdown string
	Level, Start, End     int
}

func TestAgentSections(t *testing.T) {
	const intro = "Notes.\r\n\r\n"
	const parent = "# Café\r\n\r\n```md\r\n# Not a heading\r\n```\r\n\r\n"
	const child = "## Details\r\n\r\nText.  \r\n\r\n"
	const last = "# Café\r\n\r\nEnd"
	d := newDraft(t, intro+parent+child+last)
	out := decode[struct {
		Revision string
		Sections []section
	}](t, d.ok(t, "outline", path, "--json"))
	s := out.Sections
	if len(s) != 3 || s[0].Heading != "Café" || s[0].Level != 1 || s[0].Start != len(intro) ||
		s[1].Heading != "Details" || s[1].Level != 2 || s[1].Start != len(intro+parent) ||
		s[2].ID == s[0].ID || s[2].Heading != "Café" || s[2].Start != len(intro+parent+child) || s[2].End != len(d.source) {
		t.Fatalf("unexpected source outline: %+v", s)
	}
	for i, want := range []string{parent + child, child, last} {
		got := decode[struct{ ID, Markdown, Revision string }](t, d.ok(t, "section", path, s[i].ID, "--json"))
		if got.ID != s[i].ID || got.Revision == "" || got.Revision != out.Revision || got.Markdown != want {
			t.Fatalf("section %d: want %q, got %+v", i, want, got)
		}
	}
	if got := d.ok(t, "section", path, s[2].ID); got != last {
		t.Fatalf("plain section changed the original bytes: %q", got)
	}
	d.reject(t, "section", path, "missing-id", "--json")
	d.check(t, false)
}

func TestAgentCaptionedTable(t *testing.T) {
	const costs = "## Costs\nPrices:\n| Item | Price |\n| --- | --- |\n| Plan | 5 |\n---\n"
	const next = "## Next\n"
	d := newDraft(t, costs+next)
	out := decode[struct{ Sections []section }](t, d.ok(t, "outline", path, "--json")).Sections
	if len(out) != 2 || out[0].Heading != "Costs" || out[0].End != len(costs) ||
		out[1].Heading != "Next" || out[1].Start != len(costs) {
		t.Fatalf("expected only Costs and Next, with the table inside Costs: %+v", out)
	}
	if got := d.ok(t, "section", path, out[0].ID); got != costs {
		t.Fatalf("Costs section: got %q, want %q", got, costs)
	}
	base := decode[delta](t, d.ok(t, "changes", path, "--json"))
	if len(base.Sections) != 2 || base.Sections[0].ID != out[0].ID || base.Sections[0].Markdown != costs ||
		base.Sections[1].ID != out[1].ID || base.Sections[1].Markdown != next {
		t.Fatalf("snapshot split the captioned table: %+v", base)
	}

	updated := strings.Replace(costs, "| 5 |", "| 10 |", 1)
	d.edit(t, updated+next)
	edit := decode[delta](t, d.ok(t, "changes", path, "--since", base.Cursor, "--json"))
	if len(edit.RemovedSections) != 0 || len(edit.Sections) != 1 ||
		edit.Sections[0].ID != out[0].ID || edit.Sections[0].Markdown != updated {
		t.Fatalf("price edit should change only Costs: %+v", edit)
	}
	reader := d.mcp(t, "reader", "")
	for i, want := range []string{updated, next} {
		got := decode[section](t, reader.call(t, "section", params{"id": out[i].ID}))
		if got.ID != out[i].ID || got.Markdown != want {
			t.Fatalf("MCP %s section after edit: got %+v, want %q", out[i].Heading, got, want)
		}
	}
	d.check(t, false)
}

type delta struct {
	Revision, Cursor string
	Sections         []section
	Threads          []agentThread
	RemovedSections  []string `json:"removed_sections"`
	RemovedThreads   []string `json:"removed_threads"`
}

func TestAgentWatchSignalWithStalledReader(t *testing.T) {
	d := newDraft(t, strings.Repeat("x", 2<<20))
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "watch", path, "--json")
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			cmd.Dir, cmd.Stdout, cmd.Stderr = d.dir, w, os.Stderr
			err = cmd.Start()
			w.Close()
			if err != nil {
				t.Fatal(err)
			}
			// Wait for the snapshot write to start, then keep the pipe open
			// without draining the rest of the line until the child exits.
			var first [1]byte
			if _, err := io.ReadFull(r, first[:]); err != nil {
				t.Fatalf("reading watch output: %v (exit: %v)", err, cmd.Wait())
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Errorf("signaling watch: %v", err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("watch did not exit cleanly on %v: %v (context: %v)", sig, err, ctx.Err())
			}
			n, err := io.Copy(io.Discard, r)
			if err != nil || first[0] != '{' || n+1 >= int64(len(d.source)) {
				t.Fatalf("expected a partial snapshot, got %q and %d more bytes (%v)", first, n, err)
			}
		})
	}
}

func TestAgentWatchAndResume(t *testing.T) {
	const left = "# Left\nUse a queue.\n"
	d := newDraft(t, left+"# Right\nPlan A\n")
	id := d.json(t, "comment", path, "--quote", "queue", "--body", "Why?", "--json").Thread.ID
	base := decode[delta](t, d.ok(t, "changes", path, "--json"))
	if base.Cursor == "" || len(base.Sections) != 2 || base.Sections[0].Markdown != left || len(base.Threads) != 1 || base.Threads[0].ID != id {
		t.Fatalf("incomplete initial state: %+v", base)
	}
	d.rejectUpdate(t, "changes", path, "--since", "malformed!", "--json")
	// Miss a save, then catch up on the first line without a second edit.
	const right = "# Right\nPlan B\n"
	d.edit(t, left+right)
	_, next := d.stream(t, "watch", path, "--since", base.Cursor, "--json")
	edit := decode[delta](t, next())
	if edit.Cursor == "" || edit.Cursor == base.Cursor || edit.Revision == base.Revision || len(edit.Threads) != 0 ||
		len(edit.Sections) != 1 || edit.Sections[0].ID != base.Sections[1].ID || edit.Sections[0].Markdown != right {
		t.Fatalf("not an incremental source update: %+v", edit)
	}
	d.ok(t, "assign", path, id, "--to", "Pat")
	assigned := decode[delta](t, next())
	if assigned.Cursor == "" || assigned.Cursor == edit.Cursor || assigned.Revision != edit.Revision || len(assigned.Sections) != 0 ||
		len(assigned.Threads) != 1 || assigned.Threads[0].ID != id || assigned.Threads[0].Assignee != "Pat" {
		t.Fatalf("expected only the assigned thread: %+v", assigned)
	}
	// Hand the watch cursor to a new process. An unchanged query is empty.
	unchanged := decode[delta](t, d.ok(t, "changes", path, "--since", assigned.Cursor, "--json"))
	if unchanged.Cursor == "" || len(unchanged.Sections)+len(unchanged.Threads)+len(unchanged.RemovedSections)+len(unchanged.RemovedThreads) != 0 {
		t.Fatalf("replayed already consumed changes: %+v", unchanged)
	}
	d.ok(t, "resolve", path, id)
	resolved := decode[delta](t, next())
	if len(resolved.Threads) != 1 || resolved.Threads[0].ID != id || resolved.Threads[0].Status != "resolved" || len(resolved.Sections) != 0 {
		t.Fatalf("expected resolution, not a duplicate event or removal: %+v", resolved)
	}
	d.edit(t, left)
	removed := decode[delta](t, d.ok(t, "changes", path, "--since", resolved.Cursor, "--json"))
	if !slices.Equal(removed.RemovedSections, []string{edit.Sections[0].ID}) || len(removed.Sections)+len(removed.Threads) != 0 {
		t.Fatalf("expected only the removed section ID: %+v", removed)
	}
	d.check(t, true)
}
