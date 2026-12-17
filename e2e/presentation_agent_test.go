//go:build linux || darwin

package e2e

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Exercise the documented embedding boundary in a separate Python process. The
// callback has no CLI-selected implementation; only this caller supplies it.
func (h *exampleHost) follow(t *testing.T, task, callback string, success bool) string {
	t.Helper()
	cmd := h.command(t, "follow", task)
	if callback != "" {
		program := `import sys
sys.path.insert(0, sys.argv.pop(1))
import agent
` + callback + "\nagent.main(resume)\n"
		cmd.Args = append([]string{cmd.Args[0], "-IB", "-c", program, filepath.Dir(h.script)}, cmd.Args[3:]...)
	}
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	out, err := cmd.Output()
	exclude(t, string(out)+diagnostic.String(), "\x1b")
	if success && err != nil || !success && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() <= 0 || len(out) > 0 || diagnostic.Len() == 0) {
		t.Fatalf("follow: %v, output %q, diagnostic %q", err, out, diagnostic.String())
	}
	return string(out)
}

func TestPresentationAgentEvidence(t *testing.T) {
	const source = "# Coordinators\n\nAmber coordinates writes for Green.\nViolet coordinates writes for Blue.\n\n" +
		"# Backups\n\nGreen stores backups at Alder.\nBlue stores backups at Birch.\n"
	h := startPythonExample(t, "agent.py", "serve", source, "")
	// Both passages match the first question. The cover note breaks that
	// tie; the prior answer disambiguates the next question without a note.
	id := h.submit(t, "ask-about-ownership", "Jo", "Focus on Blue.", false,
		presentationComment{Start: 2, Quote: "Coordinators", Body: "Who coordinates writes?"}).ThreadIDs[0]
	worker := h.command(t, "follow", exampleTask)
	worker.Stderr = os.Stderr
	stdout, err := worker.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if worker.ProcessState == nil {
			worker.Wait()
		}
	})
	stream := bufio.NewReader(stdout)
	line, err := stream.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	h.handled(t, line, "0")
	h.saved(t, 1, false, false)
	h.follow(t, exampleTask, "", false) // the first worker owns the checkpoint
	th := h.detail(t, h.URL, id)
	if len(th.Messages) != 2 || !strings.Contains(th.Messages[1].Body, "Violet coordinates writes for Blue.") {
		t.Fatalf("did not use the cover note: %+v", th)
	}
	batch := h.batch("ask-about-backups", "Jo", "", false,
		presentationComment{Start: 2, Quote: "Coordinators", Body: "Which bicycles are rented?"})
	batch["replies"] = []params{{"index": 0, "thread_id": id, "guard": th.control(t, id).Guard, "body": "Where are backups stored?"}}
	h.request(t, "/api/review", batch, 200)
	h.submit(t, "finish-contextual", "Jo", "", true)
	rest, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Wait(); err != nil {
		t.Fatal(err)
	}
	h.handled(t, string(rest), "1")
	h.saved(t, 3, true, false)
	threads := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
	if len(threads) != 2 || len(threads[0].Messages) != 4 || len(threads[1].Messages) != 2 ||
		!strings.Contains(threads[0].Messages[3].Body, "Blue stores backups at Birch.") ||
		!strings.Contains(threads[1].Messages[1].Body, "Insufficient evidence") {
		t.Fatalf("wrong contextual answer, invented evidence or duplicate work: %+v", threads)
	}
	h.stopServing(t)
}

func TestPresentationAgentStalePassage(t *testing.T) {
	h := startPythonExample(t, "agent.py", "serve", exampleSource, "")
	id := h.submit(t, "original-occurrence", "Jo", "", false,
		presentationComment{Start: 0, Quote: exampleQuote, Body: "Which worker?"}).ThreadIDs[0]
	start := strings.LastIndex(exampleSource, exampleQuote)
	h.ok(t, "reattach", h.Path, id, "--quote", exampleQuote, "--start", strconv.Itoa(start))
	h.submit(t, "finish-before-worker", "Jo", "", true)
	h.follow(t, exampleTask, "", false)
	h.saved(t, 0, false, false)
	th := h.detail(t, h.Path, id)
	th.attached(t, start, exampleQuote)
	if len(th.Messages) != 1 {
		t.Fatalf("answered the wrong occurrence: %+v", th)
	}
	h.stopServing(t)
}

func TestPresentationAgentCallback(t *testing.T) {
	h := startPythonExample(t, "agent.py", "serve", exampleSource, "")
	// The submitted replies share a thread, but the intervening opening
	// question goes to a different thread. None is the last visible message.
	id := decode[response](t, h.ok(t, "comment", h.Path, "--quote", "one", "--start", "0", "--author", "Pat", "--body", "First copy", "--json")).Thread.ID
	h.followup(t, id)
	threads := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
	for _, th := range threads {
		h.ok(t, "reply", h.Path, th.ID, "--author", "Pat", "--body", "More context")
	}
	h.submit(t, "note-only-handoff", "Jo", "Remember the appendix.", false)
	hidden := h.submit(t, "no-visible-opener", "Jo", "", false, presentationComment{Start: 0, Quote: "one", Body: "Withdrawn question"}).ThreadIDs[0]
	guard := h.detail(t, h.Path, hidden).control(t, hidden).Guard
	h.ok(t, "delete-thread", h.Path, hidden, "--guard", guard)
	h.submit(t, "last-visible-question", "Jo", "", false,
		presentationComment{Start: 0, Quote: "one", Body: "Did you receive the note?"})
	h.submit(t, "complete-handoff", "Jo", "", true)
	before := h.ok(t, "threads", h.Path, "--json")
	h.follow(t, "different-task", "", false)
	for _, invalid := range []string{`{"body": "change of target"}`, `"   "`} {
		// Reject all output before writing even the first, valid response.
		h.follow(t, exampleTask, `
def resume(task, event, context):
    first, second, third = [item['message_id'] for item in context['items']]
    return {first: 'Not yet', second: `+invalid+`, third: 'Not yet either'}
`, false)
	}
	h.follow(t, exampleTask, `
def resume(task, event, context):
    replies = {item['message_id']: 'Not yet' for item in context['items']}
    replies[context['items'][0]['thread_id']] = 'Wrong target'
    return replies
`, false)
	if after := h.ok(t, "threads", h.Path, "--json"); after != before {
		t.Fatalf("invalid callback output published: %s", after)
	}
	h.saved(t, 0, false, false)
	const callback = `
seen = []
def resume(task, event, context):
    assert task == 'storage-design' and event['event'] == 'review.submitted'
    assert event['cursor'] == len(seen) + 1
    seen.append(event['cursor'])
    items = context['items']
    if event['cursor'] == 4:
        return {items[0]['message_id']: 'Received all three earlier submissions.'}
    if event['cursor'] > 1:
        assert not items
        if event['cursor'] == 2:
            assert event['note'] == 'Remember the appendix.'
        else:
            assert 'Withdrawn question' not in str(context)
        return {}
    assert 'Replay the journal.' in context['markdown']
    assert context['sections'][-1]['heading'] == 'Storage'
    assert [q['body'] for q in items] == ['What if we share?', 'Which journal?', 'And after a crash?']
    for q in items:
        messages = context['threads'][q['thread_id']]['messages']
        assert messages[-1]['body'] == 'More context'
        assert any(m['id'] == q['message_id'] and m['body'] == q['body'] for m in messages)
    return {q['message_id']: 'Answer %d' % i for i, q in reversed(list(enumerate(items)))}
`
	h.handled(t, h.follow(t, exampleTask, callback, true), "0")
	h.saved(t, 5, true, false)
	visible := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
	want := [][]string{
		{"First copy", "What if we share?", "And after a crash?", "More context", "Answer 0", "Answer 2"},
		{"Which journal?", "More context", "Answer 1"},
		{"Did you receive the note?", "Received all three earlier submissions."},
	}
	if len(visible) != len(want) {
		t.Fatalf("unexpected visible discussions: %+v", visible)
	}
	for i, th := range visible {
		var got []string
		for _, m := range th.Messages {
			got = append(got, m.Body)
		}
		if !slices.Equal(got, want[i]) {
			t.Fatalf("thread %s: got %q, want %q", th.ID, got, want[i])
		}
	}
	h.stopServing(t)
}

func TestPresentationAgentUncertainReply(t *testing.T) {
	// Forward the ordinary write to a real bound MCP process, but sever
	// stdout before the worker can record the result ID.
	const loseResult = `#!/usr/bin/env python3
import json, os, subprocess, sys
doct = os.environ['TEST_DOCT']
if sys.argv[1] != 'mcp' or os.path.exists('dropped'):
    os.execv(doct, [doct, *sys.argv[1:]])
with subprocess.Popen([doct, *sys.argv[1:]], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as mcp:
    for line in sys.stdin.buffer:
        request = json.loads(line)
        mcp.stdin.write(line)
        mcp.stdin.flush()
        if 'id' not in request:
            continue
        response = mcp.stdout.readline()
        if request.get('params', {}).get('name') == 'reply':
            open('dropped', 'x').close()
            break
        sys.stdout.buffer.write(response)
        sys.stdout.buffer.flush()
`
	for _, change := range []string{"confirmed", "ambiguous", "withdrawn", "corrected"} {
		t.Run(change, func(t *testing.T) {
			const source = "# Ownership\n\nAster coordinates writes.\n"
			h := startPythonExample(t, "agent.py", "serve", source, loseResult)
			id := h.submit(t, "ownership-question", "Jo", "", false, presentationComment{
				Start: strings.Index(source, "Aster"), Quote: "Aster", Body: "Who coordinates writes?",
			}).ThreadIDs[0]
			h.submit(t, "finish-ownership", "Jo", "", true)
			h.follow(t, exampleTask, "", false)
			h.saved(t, 0, false, true)
			th := h.detail(t, h.Path, id)
			if len(th.Messages) != 2 || th.Messages[1].Author != "ada" || !strings.Contains(th.Messages[1].Body, "Aster coordinates writes.") {
				t.Fatalf("expected one grounded answer before interruption: %+v", th)
			}
			answer := th.Messages[1]
			switch change {
			case "ambiguous":
				h.ok(t, "reply", h.Path, id, "--author", answer.Author, "--body", answer.Body)
			case "withdrawn":
				h.ok(t, "delete", h.Path, answer.ID, "--guard", th.control(t, answer.ID).Guard)
			case "corrected":
				h.ok(t, "edit", h.Path, answer.ID, "--guard", th.control(t, answer.ID).Guard, "--body", "Now unclear")
			}
			before := h.ok(t, "threads", h.Path, "--json")
			if change == "confirmed" {
				// A unique match allows progress through finish without even
				// asking the task to generate the pending answer again.
				const noRegeneration = `
def resume(task, event, context):
    raise AssertionError('already answered')
`
				h.handled(t, h.follow(t, exampleTask, noRegeneration, true), "0")
				h.saved(t, 2, true, false)
			} else {
				h.follow(t, exampleTask, "", false)
				h.saved(t, 0, false, true)
			}
			if after := h.ok(t, "threads", h.Path, "--json"); after != before {
				t.Fatalf("reposted an uncertain answer: %s", after)
			}
			if data, err := os.ReadFile(h.Path); err != nil || string(data) != source {
				t.Fatalf("Markdown changed: %q (%v)", data, err)
			}
			h.stopServing(t)
		})
	}
}
