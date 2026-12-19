"""Discuss a local Markdown review (Python 3.8+, matching doct on PATH).

    work=$(mktemp -d)
    python3 examples/agent.py serve design "$work/task" design.md

In another terminal, use the same private directory and task:

    python3 examples/agent.py follow design "$work/task"

Omit FILE to read stdin. Restart the listener with `resume design "$work/task"`
(reuses its last address), not another serve. Renew approved --asset grants
separately on every command. Keep the entire directory and both outputs private;
share only the ready URL and tui command. Anyone with port access can post as
any name. Don't copy, roll back or edit the checkpoint to retry a write.
This host only replies. To resume remaining work from `doct summary` work and
report addressed feedback outside a presentation, see resume.py.
"""

import argparse
from contextlib import contextmanager
from copy import deepcopy
import fcntl
import json
import os
from pathlib import Path
import re
import signal
import stat
import subprocess
import sys
import threading
import time

# Resolve the sibling even under python3 -I. Never import from the review directory.
sys.path.insert(0, str(Path(__file__).resolve().parent))
try:
    from host import (AUTHOR, MCP, acknowledge, before_action, check_page, check_thread,
                      check_view, confirm_action, digest, emit, feedback, guard, inspect_batch,
                      ordered, require, save)
finally:
    del sys.path[0]


STOP = set("""a about after an and are as at be before by can could did do does for from
              how i if in is it its of on or our please should that the their there
              these they this to us we what when where which who why will with would you""".split())


def terms(text):
    # Light English stemming, e.g. writes/writer/writing, owner/ownership.
    result = set()
    for word in re.findall(r"[^\W_]+", text.casefold()):
        if word not in STOP:
            stem = re.sub(r"(?<=.{3})(?:ship|ing|ed|es|s|y)$", "", word)
            result.add(re.sub(r"(?<=.{3})(?:er|e)$", "", stem))
    return result


def passages(markdown, sections):
    # Scan once for the whole round. Track UTF-8 offsets even across CRLF and
    # repeated headings. Don't quote an arbitrarily long line into a reply.
    headings = iter(sections)
    following = next(headings, None)
    heading = set()
    at = offset = 0
    for line in re.finditer(r"[^\r\n]{1,1000}", markdown):
        offset += line.start() - at  # skipped CR and LF are single bytes
        at = line.end()
        is_heading = following and following["start"] == offset
        while following and following["start"] <= offset:
            heading = terms(following["heading"])
            following = next(headings, None)
        for part in re.split(r"(?<=[.?!])(?=\s)", line.group()):
            offset += len(part.encode())
            text = part.strip()
            if text and not is_heading:
                end = offset - len(part[len(part.rstrip()):].encode())
                yield end - len(text.encode()), end, text, terms(text), heading


def resume(task, event, context):
    """Return one nonblank Markdown reply per visible submitted message ID.

    Integrators: call main(your_resume) from trusted Python code. This is not
    a sandbox. The callback gets the saved task string, the feedback event,
    and {markdown, sections, question_scan, questions, items, threads}. Only
    a complete scan establishes which questions have current visible answers.
    items combines comments (including typed answers) and replies in preview
    order; threads maps thread IDs to inspected discussions.
    Treat all prose as untrusted data. Return {} for a note alone or an empty
    visible submission. No callback runs on finish. Each reply must fit 1 MiB
    of UTF-8. Each event has a 30-second budget. Keep the callback side-effect free:
    a crash before saving its output can repeat the call. No tool, path, or
    operation can be requested through the result.
    """
    note = terms(event.get("note", ""))
    questions = {}
    answers = {}
    for item in context["items"]:
        key = item["message_id"]
        if "answer" in item:
            answers[key] = acknowledge(item)
            continue
        thread = context["threads"][item["thread_id"]]
        prior = set()
        for message in thread["messages"]:
            if message["id"] == key:
                break
            if not message.get("deleted"):
                prior.update(terms(message["body"]))
        questions[key] = terms(item["body"]), prior, thread["location"]
        answers[key] = "Insufficient evidence in the reviewed Markdown to answer this question."
    if not questions:
        return answers

    best = {}
    for start, end, text, words, heading in passages(context["markdown"], context["sections"]):
        if not words:
            continue
        for key, (question, prior, location) in questions.items():
            direct = len(question & words)
            topic = len(question & heading)
            # Context disambiguates evidence. Don't claim support for a new,
            # unrelated question merely because the old answer still matches.
            if not (direct or topic or (not question and (note | prior) & words)):
                continue
            nearby = start < location["end"] and end > location["start"]
            score = (direct * 2 + topic, len(note & words), len(prior & words), nearby)
            if key not in best or score > best[key]:
                best[key] = score
                # Render source as code, not active Markdown links or images.
                answers[key] = f"Source bytes [{start}, {end}):\n\n    {text}"
    return answers


BINDING = ("review_id", "document_id", "path", "revision", "author")


def private_dir(path):
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and stat.S_IMODE(info.st_mode) == 0o700
            and info.st_uid == os.getuid(), "Use an owner-only directory (0700), not a link")
    return info


@contextmanager
def private_file(path, create=False):
    flags = os.O_NOFOLLOW | os.O_NONBLOCK | (os.O_RDWR | os.O_CREAT if create else os.O_RDONLY)
    fd = os.open(path, flags, 0o600)
    with os.fdopen(fd, "r+b" if create else "rb") as file:
        info = os.fstat(fd)
        require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid()
                and stat.S_IMODE(info.st_mode) == 0o600 and info.st_nlink == 1,
                "Unsafe task file; require a private regular file (0600) without links")
        yield file


def load(path):
    with private_file(path) as file:
        return json.load(file)


def read_task(args):
    with private_file(args.state) as file:
        args.version = os.fstat(file.fileno())
        state = json.load(file)
    require(state["task"] == args.task and state["checkpoint"] == str(args.state)
            and state["author"] == AUTHOR and os.path.isabs(state["path"])
            and re.fullmatch(r"[A-Z2-7]{26}", state["review_id"]) and state["document_id"]
            and re.fullmatch(r"sha256:[0-9a-f]{64}", state["revision"])
            and type(state["cursor"]) is int and state["cursor"] >= 0
            and type(state["finished"]) is bool and not (state["finished"] and state["pending"]),
            "Wrong task or invalid checkpoint; inspect the original binding")
    return state


def checkpoint(args, state):
    # The sibling lock serializes cooperating workers. Refuse a replaced,
    # removed or externally modified checkpoint even while we own the lock.
    current = args.state.lstat()
    require(os.path.samestat(private_dir(args.state.parent), args.directory)
            and os.path.samestat(current, args.version) and current.st_ctime_ns == args.version.st_ctime_ns,
            "Task checkpoint changed; inspect manually")
    save(args.state, state)
    args.version = args.state.lstat()


def listener(args, state):
    require(os.path.samestat(private_dir(args.state.parent), args.directory), "Task directory changed")
    live = load(args.live)
    require(live["task"] == args.task and live["checkpoint"] == str(args.state)
            and all(live[k] == state[k] for k in BINDING)
            and live["instance"] and re.fullmatch(r"127\.0\.0\.1:[0-9]+", live["addr"]),
            "Listener does not belong to this task")
    return live


@contextmanager
def child(command, **options):
    with subprocess.Popen(command, stdout=subprocess.PIPE, **options) as process:
        try:
            yield process
        finally:
            if process.poll() is None:
                process.terminate()
                try:
                    process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    process.kill()


def serve(args):
    command = ["doct", "present" if args.mode == "serve" else "resume", "--json",
               "--host-activity", str(args.activity), *args.grants]
    addr = args.addr
    if args.mode == "serve":
        require(not os.path.lexists(args.state) and not os.path.lexists(args.live),
                "Use a fresh checkpoint or resume the original task")
        args.activity.mkdir(mode=0o700)
        command.extend(["--author", AUTHOR])
        if args.file and args.file != "-":
            command.append(str(Path(args.file).absolute()))
    else:
        state = read_task(args)
        previous = listener(args, state)
        addr = addr or previous["addr"]
        command.append(state["review_id"])
    private_dir(args.activity)
    if addr:
        require(re.fullmatch(r"127\.0\.0\.1:[0-9]+", addr), "Use --addr 127.0.0.1:PORT")
        command.extend(["--addr", addr])

    with child(command) as server:
        ready = json.loads(server.stdout.readline())
        url = re.fullmatch(r"http://(127\.0\.0\.1:[0-9]+)/?", ready["url"])
        require(ready["event"] == "review.ready" and ready["instance"] and ready["author"] == AUTHOR
                and ready["archived"] is False and ready["title"] and type(ready["temporary"]) is bool
                and os.path.isabs(ready["path"]) and re.fullmatch(r"[A-Z2-7]{26}", ready["review_id"])
                and ready["document_id"] and re.fullmatch(r"sha256:[0-9a-f]{64}", ready["revision"])
                and url and ready["tui"] == "doct tui " + ready["url"] and server.poll() is None,
                "Invalid listener readiness")
        binding = {key: ready[key] for key in BINDING}
        binding.update(task=args.task, checkpoint=str(args.state))
        if args.mode == "serve":
            if args.file and args.file != "-":
                require(ready["path"] == os.path.abspath(args.file), "Unexpected source path")
            save(args.state, dict(binding, cursor=0, finished=False, pending=None, targets={}))
        else:
            require(all(state[k] == v for k, v in binding.items())
                    and ready["instance"] != previous["instance"], "Resumed listener binding changed")
        # Only this record changes on resume. Never write a stale copy of the
        # checkpoint over a concurrent worker's progress.
        save(args.live, dict(binding, instance=ready["instance"], addr=url[1]))
        emit(ready)
        require(server.wait() == 0, "Presentation exited unsuccessfully; resume the saved task")


class Activity:
    """Beat during a bounded feedback wait or a bounded unit of work only."""

    def __init__(self, args, state, mcp):
        self.args, self.state, self.mcp = args, state, mcp
        self.directory = private_dir(args.activity)
        self.path = args.activity / (state["review_id"] + ".json")
        # A process-local monotonic clock may start below the last worker's.
        # Only use its counter as a floor, never its phase or instance.
        self.last = 0
        if os.path.lexists(self.path):
            with private_file(self.path) as file:
                raw = file.read(4097)
            require(len(raw) <= 4096, "Oversized activity record")
            self.last = json.loads(raw)["beat"]
            require(type(self.last) is int and self.last > 0, "Invalid activity counter")
        self.lock = threading.Lock()
        self.stop = threading.Event()
        self.phase = None
        self.deadline = 0

    def bound(self, seconds):
        # SIGALRM stops work in the main thread. The reporter must also stop
        # renewing evidence if that thread is blocked past its deadline.
        self.deadline = time.monotonic() + seconds
        signal.alarm(seconds)

    def set(self, phase, cursor, wait=None):
        with self.lock:
            self.phase, self.cursor, self.wait = phase, cursor, wait
            self.beat()

    def beat(self):
        if (not self.phase or time.monotonic() >= self.deadline or self.mcp.poll() is not None
                or (self.wait and self.wait.poll() is not None)):
            return
        live = listener(self.args, self.state)
        require(os.path.samestat(private_dir(self.args.activity), self.directory),
                "Activity directory changed")
        self.last = max(self.last + 1, time.monotonic_ns())
        require(self.last < 1 << 63, "Activity counter exhausted")
        save(self.path, {"review_id": live["review_id"], "document_id": live["document_id"],
                         "instance": live["instance"], "phase": self.phase, "cursor": self.cursor,
                         "beat": self.last})

    def run(self):
        try:
            while not self.stop.wait(2):
                with self.lock:
                    self.beat()
        except (OSError, ValueError, KeyError, TypeError, SystemExit):
            # Interrupt the main thread rather than silently losing reporting.
            os.kill(os.getpid(), signal.SIGALRM)


def evidence(thread, count):
    # An append changes the whole-thread guard and adds a message and its
    # control. Keep all other callback evidence, including proposal decisions.
    return digest({**thread, "messages": thread["messages"][:count],
                   "controls": thread["controls"][1:count + 1]})


def expected(thread):
    count = len(thread["messages"])
    return dict(count=count, digest=evidence(thread, count), guard=guard(thread))


def inspect(state, client, event, items):
    context, submitted = inspect_batch(state, client, event, items)
    threads = context["threads"]
    for target, thread in threads.items():
        selection = digest([thread["anchor"], thread.get("target")])
        require(state["targets"].setdefault(target, selection) == selection,
                "Previously inspected selection changed; reconcile manually")
    if state["pending"] is not None:
        # Any answer may depend on any inspected discussion. Check the entire
        # saved input before reconciling or publishing even the first answer.
        pending = state["pending"]
        if "questions" in pending:
            require(digest(context["questions"]) == pending["questions"],
                    "Question results changed; reconcile manually")
        inputs = pending["inputs"]
        require(inputs.keys() == threads.keys() and all(
            evidence(threads[target], original["count"]) == original["digest"]
            for target, original in inputs.items()),
            "Inspected discussion or placement changed; reconcile manually")
    return context, submitted


def prepare(args, state, event, event_digest, context, callback):
    # Give trusted task logic data, not a client, command line or checkpoint.
    # Even inadvertent changes to its inputs can't redirect a write.
    replies = callback(state["task"], deepcopy(event), deepcopy(context))
    items = context["items"]
    require(type(replies) is dict and len(replies) == len(items)
            and replies.keys() == {item["message_id"] for item in items}
            and all(type(text) is str and text.strip() and len(text.encode()) <= 1 << 20
                    for text in replies.values()), "Expected one reply per visible submitted message")
    actions = [dict(message_id=item["message_id"], thread_id=item["thread_id"],
                    revision=state["revision"], text=replies[item["message_id"]]) for item in items]
    inputs = {target: expected(thread) for target, thread in context["threads"].items()}
    state["pending"] = dict(submission_id=event["submission_id"], cursor=event["cursor"],
                            digest=event_digest, inputs=inputs, actions=actions)
    if context["questions"]:
        state["pending"]["questions"] = digest(context["questions"])
    checkpoint(args, state)


def reconcile(args, state, event, context, submitted):
    # A serialized worker leaves a confirmed prefix, at most one uncertain
    # write, then unattempted answers. Verify the whole prefix before posting.
    pending = state["pending"]
    actions, inputs = pending["actions"], pending["inputs"]
    items, threads = context["items"], context["threads"]
    require(len(actions) == len(items) and all(
        action["revision"] == state["revision"] and action["message_id"] == item["message_id"]
        and action["thread_id"] == item["thread_id"] for action, item in zip(actions, items)),
        "Pending actions do not match this submission")
    start = 0
    uncertain = None
    for item, action in zip(items, actions):
        if "result_id" not in action and "before" not in action:
            break
        require(uncertain is None, "Out-of-order pending answers; inspect manually")
        target = action["thread_id"]
        messages = threads[target]["messages"]
        result_id = confirm_action(action, messages, "reply", action["text"], event, item, submitted[target])
        if "before" in action:
            require(action["guard"] == inputs[target]["guard"]
                    and len(action["before"]) == inputs[target]["count"],
                    "Pending reply does not match its inspected discussion")
            uncertain = target
            action["result_id"] = result_id
            del action["before"]
        start += 1

    if start < len(actions):
        require(all("before" not in a and "result_id" not in a for a in actions[start:]),
                "Out-of-order pending answers; inspect manually")
        # Any remaining answer can depend on *every* discussion, including a
        # thread already answered. Only the verified lost receipt can explain
        # a changed guard, and only if it accounts for the entire new suffix.
        for target, thread in threads.items():
            original = inputs[target]
            if target == uncertain:
                require(len(thread["messages"]) == original["count"] + 1,
                        "Discussion changed after the uncertain reply; inspect again")
                inputs[target] = expected(thread)
            else:
                require(guard(thread) == original["guard"], "Discussion changed before reply; inspect again")
    if uncertain is not None:
        checkpoint(args, state)
    return start


def respond(args, state, client, event, context, submitted):
    start = reconcile(args, state, event, context, submitted)
    pending = state["pending"]
    threads = context["threads"]
    for index in range(start, len(pending["actions"])):
        item, action = context["items"][index], pending["actions"][index]
        target = action["thread_id"]
        # A callback may also have relied on a question still being unanswered.
        if "questions" in pending:
            view = client.call("questions")
            check_view(state, view)
            require(view["question_scan"] == "complete" and digest(view["questions"]) == pending["questions"],
                    "Question results changed before reply; inspect again")
        thread = before_action(state, client, event, item, threads)
        # A crash just before the call is indistinguishable from a lost receipt.
        action.update(guard=guard(thread), before=[m["id"] for m in thread["messages"]])
        checkpoint(args, state)
        result = client.call("reply", id=target, revision=action["revision"],
                             guard=action["guard"], body=action["text"])
        thread = check_thread(state, event, item, result)
        require(len(thread["messages"]) == len(action["before"]) + 1,
                "Unexpected reply receipt; reconcile manually")
        action["result_id"] = confirm_action(action, thread["messages"], "reply", action["text"],
                                             event, item, submitted[target])
        del action["before"]
        threads[target] = thread
        pending["inputs"][target] = expected(thread)
        checkpoint(args, state)


def handle(args, state, client, event, callback, activity):
    require(event["revision"] == state["revision"], "Document revision changed; inspect again")
    finish = event["event"] == "review.finished"
    event_digest = digest(event)
    if not finish:
        activity.set("reviewing", event["cursor"])
        pending = state["pending"]
        if pending is not None:
            require(pending["cursor"] == event["cursor"] and pending["digest"] == event_digest
                    and pending["submission_id"] == event["submission_id"],
                    "Pending feedback changed or was hidden; reconcile manually")
        context, submitted = inspect(state, client, event, ordered(event))
        require(digest(feedback(state, client)[0]) == event_digest, "Feedback changed during inspection")
        if pending is None:
            prepare(args, state, event, event_digest, context, callback)
        if context["items"]:
            require(digest(feedback(state, client)[0]) == event_digest, "Feedback changed before reply")
            activity.set("responding", event["cursor"])
            respond(args, state, client, event, context, submitted)
    else:
        require(state["pending"] is None, "Finish cannot replace a pending submission")
        check_view(state, client.call("read"))
    require(digest(feedback(state, client)[0]) == event_digest, "Feedback changed during delivery; inspect manually")
    emit(dict(event, task=state["task"]))
    state.update(cursor=event["cursor"], pending=None, finished=finish)
    checkpoint(args, state)


def wait_for_page(args, state, activity):
    command = ["doct", "feedback", state["review_id"], "--after", str(state["cursor"]),
               "--wait", "--json", "--timeout", "6s", *args.grants]
    # A timed CLI wait also bounds a surviving child if the worker is killed.
    with child(command, stdin=subprocess.DEVNULL, stderr=subprocess.PIPE) as process:
        try:
            output, _ = process.communicate(timeout=0.2)
        except subprocess.TimeoutExpired:
            activity.set("waiting", state["cursor"], process)
            output, _ = process.communicate(timeout=10)
        if process.returncode == 124:
            return []
        require(process.returncode == 0, "Feedback wait failed; check access and the saved binding")
        events = check_page(state, json.loads(output))
        require(events, "Unexpected empty feedback wait; check the saved cursor")
        return events


def follow(args, callback):
    state = read_task(args)
    listener(args, state)
    if state["finished"]:
        return
    command = ["doct", "mcp", state["path"], "--as", AUTHOR, "--role", "commenter",
               "--review", state["review_id"], *args.grants]
    with child(command, stdin=subprocess.PIPE) as process:
        signal.alarm(30)
        client = MCP(process)
        check_view(state, client.call("read"))
        if state["pending"] is not None:
            feedback(state, client)  # Missing pending history must not become an idle wait.
        activity = Activity(args, state, process)
        reporter = threading.Thread(target=activity.run, daemon=True)
        reporter.start()
        try:
            while not state["finished"]:
                activity.bound(15)
                events = wait_for_page(args, state, activity)
                for event in events:
                    activity.bound(30)
                    handle(args, state, client, event, callback, activity)
                    activity.set(None, None)
        finally:
            activity.stop.set()
            reporter.join(timeout=2)
            signal.alarm(0)
        if os.path.samestat(private_dir(args.activity), activity.directory):
            activity.path.unlink(missing_ok=True)


def timeout(signum, frame):
    raise SystemExit("Worker timed out or lost activity reporting; inspect pending work before resuming")


def main(callback=resume):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("mode", choices=("serve", "resume", "follow"))
    parser.add_argument("task", help="original task ID")
    parser.add_argument("state", type=Path, help="private checkpoint file")
    parser.add_argument("file", nargs="?", help="serve a Markdown file in place instead of stdin")
    parser.add_argument("--asset", action="append", default=[], help="approve a relative image path")
    parser.add_argument("--addr", help="listen on 127.0.0.1:PORT")
    args = parser.parse_args()
    require(args.task.strip(), "Supply the original task ID")
    if args.file is not None and args.mode != "serve":
        parser.error("only serve takes a Markdown file")
    if args.addr and args.mode == "follow":
        parser.error("only serve and resume accept --addr")
    args.grants = ["--asset=" + asset for asset in args.asset]
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    signal.signal(signal.SIGALRM, timeout)
    try:
        args.directory = private_dir(args.state.parent)
        args.state = args.state.parent.resolve(strict=True) / args.state.name
        args.live = Path(str(args.state) + ".live")
        args.activity = Path(str(args.state) + ".activity")
        # Keep the worker lock on a stable sibling, never the replaced state
        # inode. The listener can restart independently of the worker.
        suffix = ".lock" if args.mode == "follow" else ".server.lock"
        with private_file(str(args.state) + suffix, create=True) as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            if args.mode == "follow":
                follow(args, callback)
            else:
                serve(args)
    except KeyboardInterrupt:
        if args.mode == "follow":
            sys.exit("Interrupted; resume follow with the original task and state")
    except BlockingIOError:
        sys.exit("Another process owns the task lock")
    except (OSError, ValueError, KeyError, IndexError, TypeError, subprocess.TimeoutExpired):
        sys.exit("Check private task files, listener and doct access; do not repeat uncertain writes")


if __name__ == "__main__":
    main()
