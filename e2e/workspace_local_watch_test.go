//go:build linux || darwin

package e2e

import (
	"slices"
	"sync"
	"testing"
)

func TestWorkspaceLocalWatchAcrossReplies(t *testing.T) {
	p := newLocalProject(t)
	first := p.doc(t, p.design, "comment", "--quote", "queue", "--body", "How many?")
	id := first.Thread.ID
	_, next := p.stream(t, "workspace", ".", "doc", p.design, "watch", "--json")
	initial := decode[delta](t, next())
	if initial.Cursor == "" || len(initial.Threads) != 1 || initial.Threads[0].ID != id {
		t.Fatalf("missing initial discussion: %+v", initial)
	}
	// The adjacent CLI and workspace CLI publish by rename to the same
	// initialized review. Polls may coalesce, but must not lose the watch.
	var writers sync.WaitGroup
	for _, args := range [][]string{
		{"reply", localDesign, id, "--body", "Two"},
		{"workspace", ".", "doc", p.design, "reply", id, "--body", "Three"},
	} {
		writers.Go(func() {
			if _, stderr, err := p.run(t, args...); err != nil || stderr != "" {
				t.Errorf("reply: %v, stderr %q", err, stderr)
			}
		})
	}
	writers.Wait()
	if t.Failed() {
		return
	}
	cursor := initial.Cursor
	seen := first.Thread.Messages
	until := func(want []message, count int) {
		t.Helper()
		if len(want) != count {
			t.Fatalf("missing published replies: %+v", want)
		}
		for len(seen) < len(want) {
			line := next()
			p.receipt(t, p.design, line)
			d := decode[delta](t, line)
			if d.Revision != first.Revision || d.Cursor == "" || d.Cursor == cursor || len(d.Sections) != 0 || len(d.Threads) != 1 || d.Threads[0].ID != id {
				t.Fatalf("unexpected discussion delta: %s", line)
			}
			messages := d.Threads[0].Messages
			if len(messages) <= len(seen) || len(messages) > len(want) || !slices.Equal(messages, want[:len(messages)]) {
				t.Fatalf("watch diverged from published replies: %s", line)
			}
			cursor, seen = d.Cursor, messages
		}
	}
	until(p.doc(t, p.design, "thread", id).Thread.Messages, 3)
	until(p.doc(t, p.design, "reply", id, "--body", "Agreed").Thread.Messages, 4)
}
