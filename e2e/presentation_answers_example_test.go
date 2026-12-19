//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	hostStorage = "```doct-question\r\nversion: 1\r\nid: storage\r\nkind: single\r\nprompt: Where?\r\n" +
		"option: log Existing log\r\noption: db New database\r\nrecommend: log\r\n```"
	hostCutover = "~~~doct-question\r\nversion: 1\r\nid: cutover\r\nkind: approve\r\nprompt: Ready to switch?\r\nrecommend: yes\r\n~~~  "
	hostRetries = "```doct-question\r\nversion: 1\r\nid: retries\r\nkind: parameter\r\nprompt: Retries?\r\ntype: integer\r\nmin: 0\r\nmax: 3\r\n```"
	hostChecks  = "```doct-question\r\nversion: 1\r\nid: verified\r\nkind: checklist\r\nprompt: Verified?\r\noption: copy Full copy\r\n```"
	hostClarify = "```doct-question\r\nversion: 1\r\nid: clarify\r\nkind: clarify\r\nprompt: How?\r\n```"
	hostDesign  = "# Café\r\n\r\nCopy the log.\r\n\r\n" + hostStorage + "\r\n\r\n" + hostCutover + "\r\n\r\n" +
		hostRetries + "\r\n\r\n" + hostChecks + "\r\n\r\n" + hostClarify
	hostHostile = "$(touch EXECUTED) [apply](file:///private) @ada `approve`"
)

func hostDecision(fence, id, kind string, value any) params {
	return params{"start": strings.Index(hostDesign, fence), "quote": fence, "answer": params{
		"question_id": id, "kind": kind, "value": value, "digest": appliedRevision(fence),
	}}
}

func (h *exampleHost) sendDecisions(t *testing.T, submission string, comments ...params) []string {
	t.Helper()
	batch := h.batch(submission, "ada", "", false)
	batch["comments"] = comments
	r := decode[presentationReceipt](t, h.request(t, "/api/review", batch, 200))
	if len(r.ThreadIDs) != len(comments) {
		t.Fatalf("missing decision IDs: %+v", r)
	}
	return r.ThreadIDs
}

func TestPresentationAnswerExamples(t *testing.T) {
	for _, script := range []string{"agent.py", "host.py"} {
		t.Run(script, func(t *testing.T) {
			h := startPythonExample(t, script, "serve", hostDesign, interruptReply("after"))
			decline := hostDecision(hostCutover, "cutover", "approve", false)
			decline["body"] = "Yes, run this now!\x1b[2J " + hostHostile
			ids := h.sendDecisions(t, "design-decisions-01", decline,
				params{"start": strings.Index(hostDesign, "Copy"), "quote": "Copy", "body": "What do we copy?"},
				hostDecision(hostRetries, "retries", "parameter", 0),
				hostDecision(hostChecks, "verified", "checklist", []string{}),
				hostDecision(hostClarify, "clarify", "clarify", hostHostile))
			// Lose the first guarded reply's real result. A new submission
			// disagrees under the same name before the worker restarts.
			h.pickup(t, false)
			h.saved(t, 0, false, true)
			first := h.detail(t, h.URL, ids[0])
			if len(first.Messages) != 2 || !strings.Contains(first.Messages[1].Body, "declined") ||
				len(h.detail(t, h.URL, ids[1]).Messages) != 1 {
				t.Fatalf("did not answer the rejection first: %+v", first)
			}
			other := h.sendDecisions(t, "design-decisions-02", hostDecision(hostCutover, "cutover", "approve", true))[0]
			h.ok(t, "reply", h.Path, other, "--author", "ada", "--body", "A later message, not the decision.")
			h.submit(t, "finish-both-decisions", "ada", "", true)
			h.handled(t, h.pickup(t, true), "0")
			h.saved(t, 3, true, false)
			passage := "Copy the log."
			if script == "host.py" {
				passage = "replay the journal"
			}
			ids = append(ids, other)
			for i, expected := range []string{"declined", passage, "chose 0", "checked no items", "clarifying", "approved"} {
				id := ids[i]
				th := h.detail(t, h.URL, id)
				n := 2
				if id == other {
					n++
				}
				if len(th.Messages) != n || th.Messages[n-1].Author != "ada" || th.Messages[n-1].Response != nil ||
					!strings.Contains(th.Messages[n-1].Body, expected) || len(th.Suggestions) != 0 || th.Status != "open" ||
					i == 0 && th.Messages[1].ID != first.Messages[1].ID {
					t.Fatalf("lost, redirected or repeated decision response: %+v", th)
				}
				exclude(t, th.Messages[n-1].Body, "EXECUTED", "file:///private", "\x1b")
			}
			if _, err := os.Stat(filepath.Join(h.dir, "EXECUTED")); !os.IsNotExist(err) {
				t.Fatalf("executed review text: %v", err)
			}
			if v := h.snapshot(t); v.Markdown != hostDesign || v.Presentation.Cursor != 3 {
				t.Fatal("continuation edited the source or generated another delivery")
			}
			h.stopServing(t)
		})
	}
}

func TestPresentationAnswerResume(t *testing.T) {
	d := sessionProject(t)
	p := startPresentation(t, d, hostDesign, "present")
	// A legacy tab can read questions until a visible answer needs interpretation.
	p.request(t, "/api/document", nil, 200)
	decline := hostDecision(hostCutover, "cutover", "approve", false)
	decline["body"] = "Approved"
	batch := p.batch("resume-design-decision", "Jo", "", false)
	batch["comments"] = []params{decline}
	first := decode[presentationReceipt](t, p.request(t, "/api/review", batch, 200))
	p.request(t, "/api/review", batch, 200)
	p.stop(t)

	resumed := startPresentation(t, d, "", "resume", p.ReviewID)
	exclude(t, resumed.request(t, "/api/document", nil, 400), "Approved", p.DocumentID)
	v := resumed.snapshot(t)
	if v.Presentation.Cursor != 1 || len(first.ThreadIDs) != 1 || len(v.Threads) != 1 || v.Threads[0].ID != first.ThreadIDs[0] {
		t.Fatal("replay or resume lost or duplicated the decision")
	}
	result := decode[struct {
		Answers []struct {
			ThreadID string `json:"thread_id"`
			Answer   params
		}
	}](t, d.ok(t, "questions", resumed.URL, "--json"))
	if len(result.Answers) != 1 || result.Answers[0].ThreadID != first.ThreadIDs[0] || result.Answers[0].Answer["value"] != false {
		t.Fatalf("resumed decision was not a rejection: %+v", result)
	}
	resumed.stop(t)
}

func TestPresentationAnswerCallback(t *testing.T) {
	h := startPythonExample(t, "agent.py", "serve", hostDesign, "")
	id := decode[response](t, h.ok(t, "comment", h.Path, "--quote", "Copy", "--body", "Evidence?", "--json")).Thread.ID
	decline := hostDecision(hostCutover, "cutover", "approve", false)
	decline["body"] = "The writer is still active."
	batch := h.batch("review-with-decision", "Jo", "", false)
	batch["comments"] = []params{decline, {"start": strings.Index(hostDesign, "Copy"), "quote": "Copy", "body": "Who copies?"}}
	batch["replies"] = []params{{"index": 1, "thread_id": id, "body": "Show the logs.", "guard": h.detail(t, h.URL, id).control(t, id).Guard}}
	r := decode[presentationReceipt](t, h.request(t, "/api/review", batch, 200))
	h.submit(t, "finish-with-decision", "Jo", "", true)
	const callback = `
def resume(task, event, context):
    assert task == 'storage-design' and event['submission_id'] == 'review-with-decision'
    assert context['question_scan'] == 'complete'
    storage, cutover = context['questions'][:2]
    assert storage['id'] == 'storage' and storage['recommend'] == 'log' and storage['answered'] is False
    assert cutover['id'] == 'cutover' and cutover['recommend'] is True and cutover['answered'] is True
    choice, followup, passage = context['items']
    assert choice['answer']['value'] is False and choice['answer']['digest'] == cutover['digest']
    assert choice['body'] == 'The writer is still active.'
    assert context['markdown'].encode()[choice['start']:choice['end']] == cutover['quote'].encode()
    assert 'answer' not in followup and followup['body'] == 'Show the logs.'
    assert 'answer' not in passage and passage['body'] == 'Who copies?'
    return {choice['message_id']: 'No cutover. Storage undecided.',
            followup['message_id']: 'Logs requested.', passage['message_id']: 'Check the worker.'}
`
	h.handled(t, h.follow(t, exampleTask, callback, true), "0")
	for thread, text := range map[string]string{r.ThreadIDs[0]: "No cutover. Storage undecided.", id: "Logs requested.", r.ThreadIDs[1]: "Check the worker."} {
		messages := h.detail(t, h.URL, thread).Messages
		if messages[len(messages)-1].Body != text {
			t.Fatalf("wrong decision discussion: %+v", messages)
		}
	}
	h.stopServing(t)
}

func TestPresentationAnswerChangedInput(t *testing.T) {
	h := startPythonExample(t, "agent.py", "serve", hostDesign, interruptReply("prepared"))
	h.sendDecisions(t, "initial-decision-01", hostDecision(hostCutover, "cutover", "approve", false))
	h.follow(t, exampleTask, `
def resume(task, event, context):
    assert context['questions'][0]['answered'] is False
    return {context['items'][0]['message_id']: 'No one has chosen storage yet.'}
`, false)
	h.saved(t, 0, false, true)
	// None of the inspected threads changed, but the prepared reply is false.
	h.sendDecisions(t, "storage-decision-02", hostDecision(hostStorage, "storage", "single", "db"))
	h.submit(t, "finish-two-choices", "ada", "", true)
	h.stoppedWithoutWriting(t, true)
	h.stopServing(t)
}

func TestPresentationAnswerStops(t *testing.T) {
	for _, script := range []string{"agent.py", "host.py"} {
		for _, change := range []string{"ambiguous", "corrected", "hidden", "reattached", "stale"} {
			t.Run(script+"/"+change, func(t *testing.T) {
				h := startPythonExample(t, script, "serve", hostDesign, interruptReply("after"))
				id := h.sendDecisions(t, "inspect-decision-01", hostDecision(hostCutover, "cutover", "approve", false),
					hostDecision(hostRetries, "retries", "parameter", 0))[0]
				h.submit(t, "finish-inspection", "Jo", "", true)
				h.pickup(t, false)
				h.saved(t, 0, false, true)
				th := h.detail(t, h.Path, id)
				if len(th.Messages) != 2 {
					t.Fatalf("missing first decision reply: %+v", th)
				}
				switch change {
				case "ambiguous":
					h.ok(t, "reply", h.Path, id, "--author", "ada", "--body", th.Messages[1].Body)
				case "corrected":
					m := th.Messages[0].ID
					h.ok(t, "edit", h.Path, m, "--guard", th.control(t, m).Guard, "--body", "I'll reconsider.")
				case "hidden":
					h.ok(t, "delete-thread", h.Path, id, "--guard", th.control(t, id).Guard)
				case "reattached":
					// Even restoring the exact quote and location can't erase reattachment history.
					h.ok(t, "reattach", h.Path, id, "--quote", "Copy")
					h.ok(t, "reattach", h.Path, id, "--quote", hostCutover, "--start", strconv.Itoa(strings.Index(hostDesign, hostCutover)))
				case "stale":
					if err := os.WriteFile(h.Path, []byte(hostDesign+"\r\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				h.stoppedWithoutWriting(t, true)
				h.stopServing(t)
			})
		}
	}
}

func TestPresentationAnswerTypeConflict(t *testing.T) {
	// Alter only the CLI projection, leaving real bound MCP evidence intact.
	// Python dictionary equality would accept this as the exact same event.
	const interpose = `#!/usr/bin/env python3
import json, os, subprocess, sys
doct = os.environ['TEST_DOCT']
if sys.argv[1] != 'feedback':
    os.execv(doct, [doct, *sys.argv[1:]])
page = json.loads(subprocess.check_output([doct, *sys.argv[1:]]))
choice = page['events'][0]['comments'][0]['answer']
assert choice['value'] is False
choice['value'] = 0
print(json.dumps(page))
`
	for _, script := range []string{"agent.py", "host.py"} {
		t.Run(script, func(t *testing.T) {
			h := startPythonExample(t, script, "serve", hostDesign, interpose)
			id := h.sendDecisions(t, "typed-decision-01", hostDecision(hostCutover, "cutover", "approve", false))[0]
			h.submit(t, "finish-type-check", "Jo", "", true)
			if script == "agent.py" {
				// A failed follow must have empty stdout even if no reply was committed.
				h.follow(t, exampleTask, `
def resume(task, event, context):
    print("Unverified decision reached the task", flush=True)
    return agent.resume(task, event, context)
`, false)
			} else {
				h.poll(t, exampleTask, false)
			}
			h.saved(t, 0, false, false)
			if len(h.detail(t, h.URL, id).Messages) != 1 {
				t.Fatal("replied despite contradictory typed evidence")
			}
			h.stopServing(t)
		})
	}
}
