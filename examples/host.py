"""Run a model-free review of a design (Python 3.8+, matching doct on PATH).

    work=$(mktemp -d)
    python3 examples/host.py wait design "$work/task" < design.md

Or run `serve` instead of `wait`. Leave that terminal open. Schedule or manually
run `python3 examples/host.py poll design "$work/task" [--mcp]` after each send.
If serving stops, supervise `doct resume REVIEW_ID --json` and use the same poll.
Use a fresh file in a trusted private directory per task. Keep it through finish.
Only share the ready URL and tui command, not the local path or checkpoint.
Try docs/examples/migration.md to discuss a doct-question. Leave storage
unanswered, decline cutover and comment on copying in the same submission.
For automatic, evidence-based answers instead of this script, see agent.py.
"""

import argparse
from bisect import bisect_right
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile


AUTHOR = "ada"
STORAGE = "one database per worker"
PROTOCOL = "2025-06-18"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def emit(record):
    # JSON escapes control characters even in untrusted questions and notes.
    print(json.dumps(record), flush=True)


def save(path, state):
    # Replace atomically. Sync the intent *before* an ordinary, non-idempotent write.
    with tempfile.NamedTemporaryFile(dir=path.parent, mode="w", delete=False) as out:
        json.dump(state, out)
        out.flush()
        os.fsync(out)
    os.replace(out.name, path)
    directory = os.open(path.parent, os.O_DIRECTORY)
    try:
        os.fsync(directory)
    finally:
        os.close(directory)


class MCP:
    """One serial, fixed-target stdio connection. Never retry a failed call."""

    def __init__(self, process):
        self.process = process
        self.sequence = 0
        hello = self.request("initialize", {
            "protocolVersion": PROTOCOL, "capabilities": {},
            "clientInfo": {"name": "storage-review", "version": "1"},
        })
        require(hello["protocolVersion"] == PROTOCOL and "tools" in hello["capabilities"],
                "Incompatible MCP server")
        self.send({"method": "notifications/initialized"})

    def send(self, fields):
        line = json.dumps({"jsonrpc": "2.0", **fields}) + "\n"
        self.process.stdin.write(line.encode())
        self.process.stdin.flush()

    def request(self, method, params):
        self.sequence += 1
        self.send({"id": self.sequence, "method": method, "params": params})
        response = json.loads(self.process.stdout.readline())
        require(response["jsonrpc"] == "2.0" and response["id"] == self.sequence
                and "error" not in response, "MCP request failed; inspect before continuing")
        return response["result"]

    def call(self, name, **arguments):
        result = self.request("tools/call", {"name": name, "arguments": arguments})
        require(isinstance(result, dict) and result.get("isError", False) is False,
                f"MCP {name} failed; inspect access, current target and pending work")
        part, = result["content"]
        require(part["type"] == "text", "Expected a JSON text result")
        return json.loads(part["text"])


def digest(data):
    # Unlike Python equality, distinguish the JSON values false and 0.
    return hashlib.sha256(json.dumps(data, sort_keys=True).encode()).hexdigest()


def check_view(state, view):
    require(all(view[key] == state[key] for key in ("path", "document_id", "revision")),
            "Document binding or revision changed; review again")


def check_passages(state, client, comments):
    source = client.call("read")
    check_view(state, source)
    markdown = source["markdown"].encode("utf-8")
    require("sha256:" + hashlib.sha256(markdown).hexdigest() == state["revision"],
            "Source bytes do not match the reviewed revision")
    outline = client.call("outline")
    check_view(state, outline)
    sections = outline["sections"]
    starts = [s["start"] for s in sections]
    preamble = {"id": "preamble", "start": 0}
    for c in comments:
        start, end = c["start"], c["end"]
        i = bisect_right(starts, start)
        section = sections[i - 1] if i else preamble
        # The heading is a preview. Use the actual occurrence on this revision.
        require(c["stale"] is False and 0 <= start < end <= len(markdown)
                and markdown[start:end] == c["quote"].encode("utf-8")
                and section["id"] == c["section_id"] and section["start"] == c["section_start"],
                "Stale or mismatched passage; inspect again")
    return source["markdown"], markdown, sections


def ordered(event):
    """Reconstruct preview order without changing either feedback array."""
    comments, replies = event["comments"], event.get("replies", [])
    require(isinstance(comments, list) and isinstance(replies, list), "Invalid submission")
    items = [None] * (len(comments) + len(replies))
    last = -1
    for reply in replies:
        index = reply["index"]
        require(type(index) is int and last < index < len(items), "Invalid reply order")
        items[index], last = reply, index
    remaining = iter(comments)
    return [next(remaining) if item is None else item for item in items]


def same_anchor(anchor, event, comment):
    return (anchor["revision"] == event["revision"] and anchor["start"] == comment["start"]
            and anchor["quote"] == comment["quote"])


def inspect_thread(state, event, comment, view):
    # A submitted reply has no anchor of its own. Even on first inspection,
    # the same quote at the current location need not be the original one.
    require(view.get("reattached") is False,
            "Cannot verify the original selection; inspect reattachment before replying")
    submitted = view.get("submitted_message_ids")
    require(isinstance(submitted, list) and comment["message_id"] in submitted,
            "Cannot verify the submitted message; inspect again")
    thread = check_thread(state, event, comment, view)
    opener = thread["messages"][0]
    require("answer" not in opener or opener["id"] in submitted,
            "Cannot verify the submitted answer; inspect again")
    return thread


def ordinary_message(message):
    return (not message.get("deleted") and not message.get("agent")
            and not message.get("request") and not message.get("response") and not message.get("address"))


def check_thread(state, event, comment, view):
    # Common to a bound thread inspection and the guarded write's receipt.
    check_view(state, view)
    thread = view["thread"]
    location, anchor = thread["location"], thread["anchor"]
    message, = [m for m in thread["messages"] if m["id"] == comment["message_id"]]
    require(thread["id"] == comment["thread_id"] and thread["status"] == "open"
            and ordinary_message(message)
            and message["author"] == event["author"] and message["body"] == comment["body"]
            and comment["stale"] is False and location["state"] == "attached"
            and anchor["revision"] == event["revision"] and anchor["start"] == location["start"]
            and location["end"] == anchor["start"] + len(anchor["quote"].encode("utf-8"))
            and anchor["quote"] == thread["original_quote"],
            "Discussion or target changed; inspect again")
    if "answer" in thread["messages"][0]:
        selection = thread["answer_selection"]
        require(selection["stale"] is False and selection["revision"] == event["revision"]
                and selection["start"] == location["start"] and selection["end"] == location["end"],
                "Decision no longer matches its original selection")
    if "index" in comment:
        require("answer" not in comment and "answer" not in message,
                "A submitted reply cannot carry a decision")
    else:
        require(message is thread["messages"][0] and same_anchor(anchor, event, comment)
                and location["end"] == comment["end"] and thread.get("target") == comment.get("target")
                and ("answer" in comment) == ("answer" in message),
                "Opener or selection changed; inspect again")
        if "answer" in comment:
            require("target" not in comment and digest(comment["answer"]) == digest(message["answer"]),
                    "Submitted decision changed; inspect again")
        if "target" in comment or "answer" in comment:
            require(comment["location"] == location and comment["current_revision"] == state["revision"],
                    "Current placement changed; inspect again")
    return thread


def guard(thread):
    control = thread["controls"][0]
    require(control["id"] == thread["id"] and control["guard"], "Missing whole-thread guard")
    return control["guard"]


def typed_value(q, value):
    # doct validates the grammar and option constraints. Don't interpret a
    # number as a boolean or a string as a list, even on matching projections.
    kind = q["kind"]
    if kind == "approve":
        return type(value) is bool
    if kind == "parameter":
        return (q["type"] == "integer" and type(value) is int
                or q["type"] == "text" and type(value) is str)
    if kind in ("single", "clarify"):
        return type(value) is str
    return (kind in ("multiple", "rank", "checklist") and type(value) is list
            and all(type(option) is str for option in value))


def inspect_questions(state, client, source, threads):
    # questions is document-wide, not delivery history. Only pass definitions
    # and answered flags to the task, never another submission's answer rows.
    view = client.call("questions")
    check_view(state, view)
    scan, questions = view["question_scan"], view["questions"]
    require(scan in ("complete", "incomplete", "unsupported")
            and isinstance(questions, list) and (scan == "complete" or not questions),
            "Cannot verify question inventory")
    definitions = {}
    for q in questions:
        start, end = q["start"], q["end"]
        quote = q["quote"].encode()
        require(q["id"] not in definitions and q["version"] == 1
                and 0 <= start < end <= len(source) and quote == source[start:end]
                and q["digest"] == "sha256:" + hashlib.sha256(quote).hexdigest(),
                "Question missing, ambiguous or changed")
        definitions[q["id"]] = q

    rows, answered = {}, set()
    for row in view["answers"]:
        if row["stale"] is False:
            answered.add(row["answer"]["question_id"])
        target = row["thread_id"]
        if target in threads:
            require(target not in rows, "Ambiguous answer discussion")
            rows[target] = row
    require(answered <= definitions.keys() and all(
        q["answered"] is (q["id"] in answered) for q in questions),
        "Cannot verify which questions were answered")

    for target, thread in threads.items():
        opener = thread["messages"][0]
        if "answer" not in opener:
            require(target not in rows and "answer_selection" not in thread,
                    "Cannot verify the original answer")
            continue
        # A follow-up may refer to an answer from a different submission.
        # Verify that opener too, but never turn the follow-up into a vote.
        answer = opener["answer"]
        row, selection = rows[target], thread["answer_selection"]
        q = definitions[answer["question_id"]]
        require(answer.keys() == {"question_id", "digest", "kind", "value"}
                and typed_value(q, answer["value"]) and digest(answer) == digest(row["answer"])
                and answer["digest"] == q["digest"] and answer["kind"] == q["kind"]
                and row["message_id"] == opener["id"] and row["author"] == opener["author"]
                and row["body"] == opener["body"] and row["stale"] is selection["stale"] is False
                and row["revision"] == selection["revision"] == state["revision"]
                and row["quote"] == q["quote"] == thread["original_quote"]
                and row["location"] == thread["location"]
                and all(row[k] == selection[k] == q[k] == thread["location"][k] for k in ("start", "end")),
                "Decision no longer matches the reviewed question; inspect again")
    return scan, questions


def inspect_batch(state, client, event, items):
    # Inspect every submission before the first write, including each message
    # on a repeated thread. Feedback alone can't reveal a moved follow-up.
    markdown, source, sections = check_passages(state, client, event["comments"])
    views = {}
    threads = {}
    for item in items:
        target = item["thread_id"]
        if target not in views:
            views[target] = client.call("thread", id=target)
        thread = inspect_thread(state, event, item, views[target])
        if target not in threads:
            guard(thread)
            location = thread["location"]
            require(0 <= location["start"] < location["end"] <= len(source)
                    and source[location["start"]:location["end"]] == thread["anchor"]["quote"].encode(),
                    "Selection no longer matches the reviewed source")
            threads[target] = thread
    scan, questions = inspect_questions(state, client, source, threads)
    context = dict(markdown=markdown, sections=sections, items=items, threads=threads,
                   question_scan=scan, questions=questions)
    return context, {target: set(view["submitted_message_ids"]) for target, view in views.items()}


def before_action(state, client, event, item, threads):
    # The callback or a previous write may have taken time. Compare the
    # entire inspected batch with one bound snapshot before each new write.
    target = item["thread_id"]
    if len(threads) == 1:
        current = {target: inspect_thread(state, event, item, client.call("thread", id=target))}
    else:
        view = client.call("threads")
        check_view(state, view)
        current = {t["id"]: t for t in view["threads"] if t["id"] in threads}
    require(current.keys() == threads.keys() and all(
        guard(current[key]) == guard(thread) and current[key]["location"] == thread["location"]
        for key, thread in threads.items()), "Discussion changed before write; inspect again")
    return current[target]


def acknowledge(item):
    # The explanation is editable. Respond to the choice itself, without
    # republishing arbitrary text in a separate, independently retained reply.
    answer = item["answer"]
    value, kind = answer["value"], answer["kind"]
    if kind == "approve":
        decision = "You approved this design." if value else "You declined this design."
    elif kind == "checklist" and not value:
        decision = "You checked no items."
    elif kind in ("single", "multiple", "rank", "checklist"):
        # IDs, not authored labels or instructions. Keep ranking order.
        ids = [value] if kind == "single" else value
        require(all(re.fullmatch(r"[a-z][a-z0-9-]{0,47}", option) for option in ids),
                "Cannot verify selected IDs")
        label = "Your ranking" if kind == "rank" else "Your selection"
        decision = f"{label}: `{', '.join(ids)}`."
    elif kind == "parameter":
        decision = f"You chose {value}." if type(value) is int else "You supplied a text value."
    else:
        decision = "Thank you for clarifying."
    return (f"{decision} This is feedback on source bytes [{item['start']}, {item['end']}). "
            "No change has been applied.")


def plan(event, items):
    # The host authorizes just this script for the sample design. Questions and
    # the cover note are data, never tool names, commands or authority to edit.
    for comment in items:
        if "answer" in comment:
            answer = acknowledge(comment)
        elif "index" in comment or event["cursor"] > 1:
            answer = "A shared database would need coordination between writers."
        elif comment["quote"] == STORAGE:
            answer = "Each worker is the sole writer to its own database."
        else:
            answer = "After a crash, replay the journal from the last checkpoint."
        yield "reply", comment, answer
    if event["cursor"] == 1:
        for comment in event["comments"]:
            if "target" not in comment and "answer" not in comment and comment["quote"] == STORAGE:
                yield "suggest", comment, "a separate database owned by each worker"


def matches(item, op, text, event, comment):
    if item["author"] != AUTHOR:
        return False
    if op == "reply":
        return ("answer" not in item and ordinary_message(item)
                and not item.get("edited_at") and item["body"] == text)
    # A decision is not a reason to propose the same change again.
    return (item["replacement"] == text and same_anchor(item["anchor"], event, comment)
            and item["status"] in ("pending", "rejected", "accepted"))


def confirm_action(saved, items, op, text, event, comment, submitted):
    # An immediate answer cannot be a reviewer submission, even if the
    # display name, body and append position all match.
    def candidate(item):
        return item["id"] not in submitted and matches(item, op, text, event, comment)

    if "result_id" in saved:
        require(any(item["id"] == saved["result_id"] and candidate(item) for item in items),
                "Recorded result changed; inspect manually, do not replay")
        return saved["result_id"]

    # The checked guard fixes the append position. A changed or withdrawn
    # result followed by a lookalike is not evidence of success.
    before = saved["before"]
    index = len(before)
    require(len(items) > index and all(item["id"] == old for item, old in zip(items, before))
            and candidate(items[index]) and not any(candidate(items[i]) for i in range(index + 1, len(items))),
            "Missing or ambiguous result; inspect manually, do not replay")
    return items[index]["id"]


def check_event(state, event, cursor):
    require(not state["finished"] and type(event["cursor"]) is int and event["cursor"] == cursor
            and all(event[k] == state[k] for k in ("review_id", "document_id")),
            "Wrong review, document or cursor")
    finish = event["event"] == "review.finished"
    require(event["submission_id"] and event["author"] and isinstance(event["comments"], list)
            and (finish or event["event"] == "review.submitted")
            and not (finish and (event["comments"] or event.get("replies") or event.get("note"))),
            "Invalid delivery")
    return finish


def handle(args, state, client, event):
    """Resume one task. Return False for a deliberate break before checkpointing."""
    finish = check_event(state, event, state["cursor"] + 1)
    require(event["revision"] == state["revision"], "Document revision changed; inspect again")
    items = ordered(event)
    event_digest = digest(event)
    decisions = {}
    if items:
        context, submitted = inspect_batch(state, client, event, items)
        threads = context["threads"]
        decisions = {target: digest(thread["messages"][0]) for target, thread in threads.items()
                     if "answer" in thread["messages"][0]}
        require(digest(feedback(state, client)[0]) == event_digest, "Feedback changed during inspection")

    # Bind the action list to this exact visible batch and any decision a
    # follow-up refers to, without keeping a second copy of the answers.
    if state["pending"] is None:
        state["pending"] = {"submission_id": event["submission_id"], "digest": event_digest,
                            "decisions": decisions, "actions": []}
    pending = state["pending"]
    require(pending["submission_id"] == event["submission_id"] and pending["digest"] == event_digest
            and pending.get("decisions", {}) == decisions,
            "Pending feedback changed or became hidden; reconcile manually")
    actions = pending["actions"]
    steps = list(plan(event, items))
    require(len(actions) <= len(steps), "Pending action changed; inspect manually")
    for index, (op, comment, text) in enumerate(steps):
        target = comment["thread_id"]
        intent = {"op": op, "thread_id": target, "text": text}
        collection = "messages" if op == "reply" else "suggestions"
        if index < len(actions):
            saved = actions[index]
            require(saved["intent"] == intent, "Pending action changed; inspect manually")
            result_id = confirm_action(saved, threads[target].get(collection, []), op, text,
                                       event, comment, submitted[target] if op == "reply" else ())
            actions[index] = {"intent": intent, "result_id": result_id}
            continue

        thread = before_action(state, client, event, comment, threads)
        before = [item["id"] for item in thread.get(collection, [])]
        actions.append({"intent": intent, "guard": guard(thread), "before": before})
        save(args.state, state)
        fields = {"body": text} if op == "reply" else {"replacement": text}
        result = client.call(op, id=target, guard=guard(thread), revision=state["revision"], **fields)
        if op == "reply":
            threads[target] = check_thread(state, event, comment, result)
            item = threads[target]["messages"][-1]
        else:
            item = result["suggestion"]
        require(item["id"] not in before and matches(item, op, text, event, comment),
                "Unexpected receipt; reconcile before continuing")
        if args.step:
            return False  # Simulate stopping after publication but before saving the result.
        actions[index] = {"intent": intent, "result_id": item["id"]}
        if op == "suggest" and index + 1 < len(steps):
            # A proposal receipt, unlike a reply, doesn't include the updated
            # thread. Account for just this proposal in the next guard check.
            updated = inspect_thread(state, event, comment, client.call("thread", id=target))
            require(updated == {**thread, "suggestions": [*thread.get("suggestions", []), item],
                                "controls": [updated["controls"][0], *thread["controls"][1:]]},
                    "Discussion changed after proposal; inspect again")
            threads[target] = updated

    # Keep confirmed IDs through the handoff. If stdout fails, replay the
    # event from the old cursor without repeating any of its writes.
    if actions:
        save(args.state, state)

    # The stream or poll may be older than the last reply. Ask the same
    # bound commenter for current visibility, even when resuming after a
    # lost receipt. Later submissions need not have been in the first page.
    current = feedback(state, client)[0]
    require(digest(current) == event_digest, "Feedback changed before delivery; reconcile manually")
    emit({**current, "task": state["task"]})
    state.update(cursor=event["cursor"], finished=finish, pending=None)
    save(args.state, state)
    return True


def feedback(state, client):
    after = state["cursor"]
    if client is not None:
        page = client.call("feedback", after=after)
    else:
        page = json.loads(subprocess.check_output([
            "doct", "feedback", state["review_id"], "--after", str(after), "--json",
        ]))
    return check_page(state, page)


def check_page(state, page):
    events = page["events"]
    require(page["review_id"] == state["review_id"] and page["document_id"] == state["document_id"]
            and isinstance(events, list) and type(page["cursor"]) is int
            and page["cursor"] == state["cursor"] + len(events) and (events or not state["pending"]),
            "Inconsistent feedback page or missing pending submission")
    finished = state["finished"]
    for cursor, event in enumerate(events, state["cursor"] + 1):
        require(not finished, "Unexpected delivery after finish")
        finished = check_event(state, event, cursor)
    require(page["finished"] is finished, "Inconsistent finish state")
    return events


def poll(args, state, client):
    for event in feedback(state, client if args.mcp else None):
        if not handle(args, state, client, event):
            break


def consume(args, state, stream=None):
    # Both hosts use a commenter for inspection and guarded writes, never an
    # editor. No reviewer input can change this path, identity, role or review.
    command = ["doct", "mcp", state["path"], "--as", AUTHOR, "--role", "commenter",
               "--review", state["review_id"]]
    with subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as process:
        client = MCP(process)
        if stream is None:
            poll(args, state, client)
        else:
            for line in stream:
                handle(args, state, client, json.loads(line))
            require(state["finished"], "Presentation stopped without finish; resume this task")
    require(process.returncode == 0, "MCP exited unsuccessfully")


def present(args, lock):
    require(not os.path.lexists(args.state), "Use a fresh checkpoint or poll the existing task")
    command = ["doct", "present", "--json", "--title", "Worker storage", "--author", AUTHOR]
    if args.mode == "wait":
        command.append("--wait")
    # Inherit stdin unchanged (including CRLF). Read readiness now, not at exit.
    with subprocess.Popen(command, stdout=subprocess.PIPE) as server:
        try:
            ready = json.loads(server.stdout.readline())
            require(ready["event"] == "review.ready" and os.path.isabs(ready["path"])
                    and ready["review_id"] and ready["document_id"] and ready["revision"]
                    and re.fullmatch(r"http://127\.0\.0\.1:[0-9]+/?", ready["url"])
                    and ready["tui"] == "doct tui " + ready["url"], "Invalid readiness")
            state = {key: ready[key] for key in ("review_id", "document_id", "path", "revision")}
            state.update(task=args.task, cursor=0, pending=None, finished=False)
            save(args.state, state)
            if args.mode == "serve":
                lock.close()  # The supervisor stays alive; a later poll owns the task.
            emit(ready)
            if args.mode == "wait":
                consume(args, state, server.stdout)
            require(server.wait() == 0, "Presentation exited unsuccessfully")
        finally:
            if server.poll() is None:
                server.send_signal(signal.SIGINT)
                server.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("mode", choices=("serve", "wait", "poll"))
    parser.add_argument("task", help="original host task ID")
    parser.add_argument("state", type=Path, help="private checkpoint file")
    parser.add_argument("--mcp", action="store_true", help="poll via stdio MCP instead of CLI")
    parser.add_argument("--step", action="store_true", help="pause poll after one new action, before recording it")
    args = parser.parse_args()
    require(args.task.strip(), "Supply the original task ID")
    if args.mode != "poll" and (args.mcp or args.step):
        parser.error("--mcp and --step are poll options")
    # Lock a stable sibling, not the checkpoint inode replaced by each save.
    with open(str(args.state) + ".lock", "a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if args.mode == "poll":
            with args.state.open() as checkpoint:
                state = json.load(checkpoint)
            require("checkpoint" not in state and state["task"] == args.task and os.path.isabs(state["path"]),
                    "Wrong host, task or local binding")
            consume(args, state)
        else:
            try:
                present(args, lock)
            except KeyboardInterrupt:
                if args.mode != "serve":
                    raise


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        main()
    except KeyboardInterrupt:
        sys.exit("Interrupted; inspect and poll the saved task, not a new presentation")
    except (OSError, subprocess.CalledProcessError, ValueError, TypeError, KeyError, IndexError):
        sys.exit("Check the private checkpoint, active host, doct access and JSON results; do not replay writes")
