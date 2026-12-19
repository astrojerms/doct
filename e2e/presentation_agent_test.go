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

func (h *exampleHost) queueFollowup(t *testing.T, id, author, body string, comments ...presentationComment) {
	t.Helper()
	guard := h.detail(t, h.URL, id).control(t, id).Guard
	batch := h.batch("reviewer-follow-up", author, "", false, comments...)
	batch["replies"] = []params{{"index": len(comments), "thread_id": id, "guard": guard, "body": body}}
	h.request(t, "/api/review", batch, 200)
}

func (h *exampleHost) pickup(t *testing.T, success bool) string {
	t.Helper()
	if filepath.Base(h.script) == "agent.py" {
		return h.follow(t, exampleTask, "", success)
	}
	return h.poll(t, exampleTask, success, "--mcp")
}

func (h *exampleHost) stoppedWithoutWriting(t *testing.T, pending bool) {
	t.Helper()
	before := h.ok(t, "threads", h.Path, "--json")
	h.pickup(t, false)
	h.saved(t, 0, false, pending)
	if after := h.ok(t, "threads", h.Path, "--json"); after != before {
		t.Fatalf("changed the discussion before stopping: %s", after)
	}
}

func TestPresentationAgentFirstFollowup(t *testing.T) {
	const source = "Red worker writes.\nBlue worker writes."
	for _, script := range []string{"agent.py", "host.py"} {
		for _, placement := range []string{"original", "redirected"} {
			t.Run(script+"/"+placement, func(t *testing.T) {
				h := startPythonExample(t, script, "serve", source, "")
				id := decode[response](t, h.ok(t, "comment", h.Path, "--quote", "worker",
					"--start", strconv.Itoa(strings.Index(source, "worker")), "--author", "Pat", "--body", "Ownership", "--json")).Thread.ID
				// A valid opener precedes the follow-up. Its answer must not
				// escape if the second target fails its first inspection.
				h.queueFollowup(t, id, "Jo", "Which worker writes?",
					presentationComment{Start: 0, Quote: "Red", Body: "Who writes first?"})
				h.submit(t, "finish-first-followup", "Jo", "", true)
				if placement == "redirected" {
					// The reply points to the discussion. Its feedback alone
					// cannot distinguish two attached copies on this revision.
					before := h.ok(t, "feedback", h.ReviewID, "--after", "0", "--json")
					start := strings.LastIndex(source, "worker")
					h.ok(t, "reattach", h.Path, id, "--quote", "worker", "--start", strconv.Itoa(start))
					h.detail(t, h.Path, id).attached(t, start, "worker")
					if after := h.ok(t, "feedback", h.ReviewID, "--after", "0", "--json"); after != before {
						t.Fatalf("reattachment changed submitted reply feedback: %s", after)
					}
					h.stoppedWithoutWriting(t, false)
				} else {
					h.handled(t, h.pickup(t, true), "0")
					h.saved(t, 2, true, false)
					threads := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
					if len(threads) != 2 || len(threads[1].Messages) != 2 || threads[1].Messages[1].Author != "ada" {
						t.Fatalf("missing answer to preceding opener: %+v", threads)
					}
					th := threads[0]
					if th.ID != id || len(th.Messages) != 3 || th.Messages[2].Author != "ada" ||
						script == "agent.py" && !strings.Contains(th.Messages[2].Body, "Red worker writes.") {
						t.Fatalf("wrong first answer on the original occurrence: %+v", th)
					}
				}
				h.stopServing(t)
			})
		}
	}
}

// Interrupt a real MCP connection after batch preparation, just before
// forwarding a write, or on either side of checkpointing its result.
// Restarts use the real binary so any repeated or out-of-order write is visible.
func interruptReply(stage string) string {
	return strings.Replace(`#!/usr/bin/env python3
import json, os, subprocess, sys
doct = os.environ['TEST_DOCT']
if sys.argv[1] != 'mcp' or os.path.exists('dropped'):
    os.execv(doct, [doct, *sys.argv[1:]])
stage = 'STAGE'
with subprocess.Popen([doct, *sys.argv[1:]], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as mcp:
    for line in sys.stdin.buffer:
        request = json.loads(line)
        if stage in ('prepared', 'recorded'):
            with open('host state.json') as checkpoint:
                pending = json.load(checkpoint)['pending']
                if pending and (stage == 'prepared' or 'result_id' in pending['actions'][0]):
                    open('dropped', 'x').close()
                    break
        reply = request.get('params', {}).get('name') == 'reply'
        if reply and stage == 'before':
            with open('dropped', 'x', encoding='utf-8') as out:
                out.write(request['params']['arguments']['body'])
            break
        mcp.stdin.write(line)
        mcp.stdin.flush()
        if 'id' not in request:
            continue
        response = mcp.stdout.readline()
        if reply and stage == 'after':
            open('dropped', 'x').close()
            break
        sys.stdout.buffer.write(response)
        sys.stdout.buffer.flush()
`, "STAGE", stage, 1)
}

func TestPresentationAgentWithdrawnCallbackInput(t *testing.T) {
	h := startPythonExample(t, "agent.py", "serve", exampleSource, interruptReply("prepared"))
	id := decode[response](t, h.ok(t, "comment", h.Path, "--quote", "one", "--start", "0",
		"--author", "Pat", "--body", "Storage", "--json")).Thread.ID
	const owner = "Alder team"
	h.ok(t, "reply", h.Path, id, "--author", "Pat", "--body", owner)
	h.queueFollowup(t, id, "Jo", "Who owns storage?",
		presentationComment{Start: strings.Index(h.source, "journal"), Quote: "journal", Body: "Who owns the journal?"})
	h.submit(t, "finish-ownership", "Jo", "", true)

	// A's answer cites an ordinary message on B, not part of the submission.
	h.follow(t, exampleTask, `
def resume(task, event, context):
    a, b = context["items"]
    prior = context["threads"][b["thread_id"]]["messages"][-2]
    return {a["message_id"]: "Owner: " + prior["body"], b["message_id"]: "Same owner."}
`, false)
	h.saved(t, 0, false, true)
	actions := decode[struct {
		Pending struct {
			Actions []struct {
				Text   string
				Before []string
			}
		}
	}](t, h.contents(t, filepath.Base(h.state))).Pending.Actions
	if len(actions) != 2 || actions[0].Text != "Owner: "+owner || actions[0].Before != nil {
		t.Fatalf("expected both answers prepared before any write attempt: %+v", actions)
	}
	th := h.detail(t, h.Path, id)
	prior := th.Messages[1].ID
	h.ok(t, "delete", h.Path, prior, "--guard", th.control(t, prior).Guard)
	h.stoppedWithoutWriting(t, true)
	h.stopServing(t)
}

func TestPresentationAgentCallbackDependencies(t *testing.T) {
	for _, stage := range []string{"prepared", "after", "recorded"} {
		for _, change := range []string{"unchanged", "objection"} {
			t.Run(stage+"/"+change, func(t *testing.T) {
				h := startPythonExample(t, "agent.py", "serve", exampleSource, interruptReply(stage))
				id := decode[response](t, h.ok(t, "comment", h.Path, "--quote", "one", "--start", "0",
					"--author", "Pat", "--body", "Storage", "--json")).Thread.ID
				h.followup(t, id) // A, B, A: both answers can depend on the other thread.
				h.submit(t, "finish-objections", "Jo", "", true)
				h.follow(t, exampleTask, `
def resume(task, event, context):
    a, b, again = context["items"]
    def report(item):
        messages = context["threads"][item["thread_id"]]["messages"]
        return "Objection." if any(m["body"] == "I object." for m in messages) else "No objections."
    return {a["message_id"]: report(b), b["message_id"]: report(a), again["message_id"]: "Noted."}
`, false)
				h.saved(t, 0, false, true)
				threads := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
				if len(threads) != 2 || len(threads[1].Messages) != 1 {
					t.Fatalf("unexpected discussions at interruption: %+v", threads)
				}
				a, b := threads[0], threads[1]
				if stage == "prepared" {
					if len(a.Messages) != 3 {
						t.Fatalf("answered before interruption: %+v", a)
					}
				} else if len(a.Messages) != 4 || a.Messages[3].Body != "No objections." {
					t.Fatalf("missing first publication: %+v", a)
				}
				if change == "objection" {
					// Before any write, A depends on B's original guard. After
					// one write, B depends on A plus just the worker's reply.
					target := a.ID
					if stage == "prepared" {
						target = b.ID
					}
					h.ok(t, "reply", h.Path, target, "--author", "Pat", "--body", "I object.")
					h.stoppedWithoutWriting(t, true)
				} else {
					h.handled(t, h.follow(t, exampleTask, `
def resume(task, event, context):
    raise AssertionError("already prepared")
`, true), "0")
					h.saved(t, 2, true, false)
					got := decode[response](t, h.ok(t, "threads", h.Path, "--json")).Threads
					if len(got) != 2 || len(got[0].Messages) != 5 || len(got[1].Messages) != 2 ||
						got[0].Messages[3].Body != "No objections." || got[1].Messages[1].Body != "No objections." ||
						got[0].Messages[4].Body != "Noted." ||
						stage != "prepared" && got[0].Messages[3].ID != a.Messages[3].ID {
						t.Fatalf("lost, regenerated or duplicated replies: %+v", got)
					}
				}
				h.stopServing(t)
			})
		}
	}
}

func TestPresentationAgentSubmittedLookalike(t *testing.T) {
	for _, script := range []string{"agent.py", "host.py"} {
		t.Run(script, func(t *testing.T) {
			h := startPythonExample(t, script, "serve", exampleSource, interruptReply("before"))
			id := h.submit(t, "ownership-question", "Jo", "", false,
				presentationComment{Start: 0, Quote: "one", Body: "Who writes?"}).ThreadIDs[0]
			h.stoppedWithoutWriting(t, true)
			// The very next message matches the attempted body and display
			// name exactly, but belongs to a review, not an immediate write.
			h.queueFollowup(t, id, "ada", h.contents(t, "dropped"))
			h.submit(t, "finish-ownership", "Jo", "", true)
			h.stoppedWithoutWriting(t, true)
			h.stopServing(t)
		})
	}
}

func TestPresentationAgentAddressLookalike(t *testing.T) {
	for _, script := range []string{"host.py", "agent.py"} {
		t.Run(script, func(t *testing.T) {
			h := startPythonExample(t, script, "serve", exampleSource, interruptReply("before"))
			id := h.submit(t, "ownership-question", "Jo", "", false,
				presentationComment{Start: 0, Quote: "one", Body: "Who writes?"}).ThreadIDs[0]
			h.stoppedWithoutWriting(t, true)
			th := h.detail(t, h.Path, id)
			h.ok(t, "address", h.Path, id, "--message", th.Messages[0].ID, "--author", "ada",
				"--body", h.contents(t, "dropped"), "--guard", th.control(t, id).Guard, "--revision", h.Revision)
			h.submit(t, "finish-ownership", "Jo", "", true)
			h.stoppedWithoutWriting(t, true)
			h.stopServing(t)
		})
	}
}

func TestPresentationAgentUncertainReply(t *testing.T) {
	for _, change := range []string{"confirmed", "ambiguous", "withdrawn", "corrected"} {
		t.Run(change, func(t *testing.T) {
			const source = "# Ownership\n\nAster coordinates writes.\n"
			h := startPythonExample(t, "agent.py", "serve", source, interruptReply("after"))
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
