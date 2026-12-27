"""Keyboard journeys against a foreground doct presentation, also used by the browser handoff."""

import base64
import fcntl
import hashlib
import json
import os
import pty
import re
import select
import struct
import subprocess
import sys
import termios
import time
from contextlib import contextmanager
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from pty_wait import wait_terminal


LIMIT = 10
CSI = re.compile(rb"\x1b\[[0-?]*[ -/]*[@-~]")
ESC = "\x1b"
UNSAFE = b"\x1b]0;sneaky\x07"
SEND = "s Send review · f Finish review · N cover note · ? help · Esc back"
CONFIRM = "y confirm · Esc cancel"
UNCONFIRMED = "Unconfirmed · s retry exactly · Esc inspect document"
REMINDER = "Check my doct review"
SECOND = "Ghvhhhhh"  # From the final period, select the preceding six cells backwards.
FIRST = "G0llllllvlllll"  # Six cells (seven bytes) after the start of Café.


@contextmanager
def terminal(binary, url, author, columns=180, rows=36, quit_keys=b"q"):
    master, slave = pty.openpty()

    def take_tty():
        fcntl.ioctl(0, termios.TIOCSCTTY, 0)

    def resize(height, width):
        nonlocal rows
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", height, width, 0, 0))
        rows = height

    def press(keys, deadline):
        if keys in (b"s", b"ss", b"y", b"yy"):
            # Even the last output byte can arrive before doct records its display
            # receipt. Ctrl+G is inert in previews and confirmations. Bubble Tea's
            # unbuffered dispatch must finish the first update (taking the renderer
            # lock after the flush) before accepting the second and reading our key.
            for _ in range(2):
                os.write(master, b"\x07")
                while select.select([slave], [], [], 0)[0]:
                    if time.monotonic() >= deadline:
                        raise AssertionError("terminal did not read display barrier")
                    os.sched_yield()
        os.write(master, keys)

    def see(keys, *markers, size=None, read_size=32768, sensitive=False):
        # Observe only new output: a previous preview cannot satisfy a later barrier.
        if size:
            resize(*size)
        deadline = time.monotonic() + LIMIT
        if keys:
            press(keys.encode(), deadline)
        # Bubble Tea ends each alternate-screen flush at the start of its last row.
        # A title, or even a footer without this cursor move, is a partial frame.
        end = f"\x1b[{rows};H".encode()
        output = bytearray()
        while (left := deadline - time.monotonic()) > 0 and select.select([master], [], [], left)[0]:
            output.extend(os.read(master, read_size))
            assert UNSAFE not in output, "presentation title emitted a terminal command"
            if not output.endswith(end):
                continue
            text = CSI.sub(b"", output).decode(errors="replace")
            if all(marker in text for marker in markers):
                return text
        if sensitive:
            raise AssertionError(f"waiting for {markers!r} during recovery (screen withheld)")
        text = CSI.sub(b"", output).decode(errors="replace")
        raise AssertionError(f"waiting for {markers!r}, received {text!r}")

    try:
        resize(rows, columns)
        cooked = termios.tcgetattr(slave)
        env = dict(os.environ, TERM="xterm-256color", DOCT_AUTHOR=author)
        with subprocess.Popen([binary, "tui", url], env=env, stdin=slave, stdout=slave, stderr=slave,
                              start_new_session=True, preexec_fn=take_tty) as child:
            try:
                yield see
                if quit_keys is None:
                    # Simulate abrupt client loss: no quit handler or final save.
                    assert child.poll() is None, "terminal exited before interruption"
                    child.kill()
                    child.wait(timeout=LIMIT)
                    return
                press(quit_keys, time.monotonic() + LIMIT)
                tail = bytearray()
                status = wait_terminal(child, master, LIMIT, tail)
                assert status == 0, status
                assert UNSAFE not in tail, "presentation title emitted a terminal command"
                assert termios.tcgetattr(slave) == cooked, "terminal settings not restored"
            finally:
                if child.poll() is None:
                    child.kill()
    finally:
        os.close(slave)
        os.close(master)


def queue(see, body, count=1):
    see("c", "Private:")
    see(body + "\r", f"{count} unsent")


def queue_reply(see, body, count=1):
    see("r", "Reply:", "Enter queue")
    see(body + "\r", f"{count} unsent")


def enable_recovery(see, *, composing=False):
    if not composing:
        see("V", "Review preview")
    screen = see("\x0b" if composing else "K", "Protect this draft?", "Recovery code:", CONFIRM, sensitive=True)
    match = re.search(r"Recovery code:\s*([A-Za-z0-9_-]{43})", screen)
    assert match, "no recovery code shown"
    see("y", "Saved locally", sensitive=True)
    if not composing:
        see(ESC, "focus")
    return match.group(1)


def unlock(see, code, *markers):
    see("V", "Review preview")
    see("u", "Enter recovery code")
    screen = see("\x1b[200~" + code + "\x1b[201~\r", *markers, sensitive=True)
    assert code not in screen, "recovery code echoed during entry"
    return screen


def restore(see, code, *, rebind=False, pending=False):
    markers = ["Saved locally"]
    if pending:
        markers.append(UNCONFIRMED)
    if rebind:
        unlock(see, code, "Confirm new listener?", CONFIRM)
        return see("y", *markers)
    return unlock(see, code, *markers)


def receipt(see, event):
    # Compare to the public delivery, not just the success banner or cursor.
    markers = [f"Last receipt · cursor {event['cursor']} · {event['submission_id']}",
               "Reviewed revision " + event["revision"]]
    threads = ["Thread #" + c["thread_id"] for c in event["comments"]]
    replies = ["Reply #" + r["message_id"] for r in event.get("replies", [])]
    screen = see("V", "Private, memory only", *markers, *threads, *replies)
    for ids in (threads, replies):
        positions = [screen.index(marker) for marker in ids]
        assert positions == sorted(positions), "receipt IDs out of order"
    see(ESC, "focus")


def retry(see, event):
    action = "finished" if event["event"] == "review.finished" else "sent"
    see("s", f"Review {action} · cursor {event['cursor']}", "0 unsent")
    receipt(see, event)


def send(see):
    see("V", "Review preview", SEND)
    see("s", "Review sent", "0 unsent")


def finish(see):
    see("V", "Review preview", SEND)
    see("f", "Finish review?", CONFIRM)
    see("y", "Review finished · cursor")


def cli(*args):
    return json.loads(subprocess.check_output([DOCT, *args, "--json"], timeout=LIMIT))


def events(*kinds):
    page = cli("feedback", REVIEW_ID)
    assert (page["review_id"], page["document_id"]) == (REVIEW_ID, DOCUMENT_ID), page
    assert page["cursor"] == len(kinds) and page["finished"] == ("finished" in kinds), page
    assert [e["event"] for e in page["events"]] == ["review." + k for k in kinds], page
    ids = set()
    for cursor, event in enumerate(page["events"], 1):
        assert (event["review_id"], event["document_id"], event["cursor"]) == (REVIEW_ID, DOCUMENT_ID, cursor)
        assert event["submission_id"] and event["submission_id"] not in ids, page
        ids.add(event["submission_id"])
        if event["event"] == "review.finished":
            assert event["comments"] == [] and not event.get("note") and "replies" not in event, event
    return page["events"]


def no_plaintext(*bodies, code=None):
    forbidden = [body.encode() for body in bodies]
    if code:
        forbidden.extend((code.encode(), base64.urlsafe_b64decode(code + "=")))
    for file in Path(os.environ["XDG_CONFIG_HOME"]).rglob("*"):
        assert not any(value in os.fsencode(file.name) for value in forbidden), "readable draft filename"
        if file.is_file():
            data = file.read_bytes()
            assert not any(value in data for value in forbidden), "plaintext draft or key in profile"


def private(before, *bodies):
    events()
    assert REVIEW.read_bytes() == before, "private typing modified the shared discussion"
    assert cli("threads", URL)["threads"] == []
    no_plaintext(*bodies)


def check_replies(event, tid, *expected, prior=1):
    replies = event["replies"]
    assert [(r["index"], r["body"]) for r in replies] == list(expected), replies
    messages = cli("thread", URL, tid)["thread"]["messages"]
    assert len(messages) == prior + len(replies), messages
    assert len({r["message_id"] for r in replies}) == len(replies)
    for r, m in zip(replies, messages[-len(replies):]):
        assert r["thread_id"] == tid and not r["stale"]
        assert (m["id"], m["author"], m["body"]) == (r["message_id"], event["author"], r["body"])


def check_worker(event, author, *expected):
    assert (event["author"], event["revision"]) == (author, REVISION), event
    comments = event["comments"]
    assert [(c["start"], c["body"]) for c in comments] == list(expected), comments
    threads = {t["id"]: t for t in cli("threads", URL)["threads"]}
    assert len(threads) == len(comments) == len({c["thread_id"] for c in comments}), threads
    for c in comments:
        start = c["start"]
        assert c["end"] == start + 6 and c["quote"] == "worker" and not c["stale"], c
        assert DOC.read_bytes()[start:c["end"]] == b"worker"
        thread = threads[c["thread_id"]]
        assert thread["location"] == {"state": "attached", "start": start, "end": start + 6}, thread
        message, = thread["messages"]
        assert (message["id"], message["author"], message["body"]) == (c["message_id"], author, c["body"])


def reconsider(see, before):
    removed, original, edited, other = "Discard this", "Question two", "Later worker?", "Earlier worker?"
    note = "Compare both choices"
    for count, (keys, body) in enumerate((("G0vlll", removed), (SECOND, original), (FIRST, other)), 1):
        see(keys, "Selection")
        queue(see, body, count)
    see("A", "Unsent work")
    see("V", "Review preview · 1/3", removed)
    see("n", "Review preview · 2/3")
    see("e", "Private:", original)
    # Neither typed nor pasted shortcuts may send, finish or quit inside an editor.
    see("\x15sf\x1b[200~yq\x1b[201~", "sfyq")
    see("\x15" + edited + "\r", edited)
    see("p", "Review preview · 1/3")
    see("d", "Remove comment?", CONFIRM)
    see("y", "Review preview · 1/2", "2 unsent")
    see("N", "Cover note:")
    see(note + "\r", "2 unsent + note", note)
    see("f", "Unsent work")
    see(ESC, "Document focus")
    see("t", "raw")
    see("t", "rendered")
    private(before, removed, original, edited, other, note)

    # The same reviewer using the same profile in a second process sees nothing
    # private. Keep that process open to observe publication over the event stream.
    with terminal(DOCT, URL, "Jo") as peer:
        initial = peer("", "connected", "0 unsent", "No threads yet")
        assert not any(s in initial for s in (removed, original, edited, other, note))
        preview = see("V", "Review preview", "permanent shared history", edited, other, note, "worker", SEND)
        assert removed not in preview and original not in preview
        see("s", "Review sent", "0 unsent")
        peer("", "Threads 1/2", edited)
        first, = events("submitted")
        assert first["note"] == note
        check_worker(first, "Jo", (25, edited), (14, other))

        # An immediate CLI answer must alert both clients without stealing
        # the other terminal's caret or turning its reply into an immediate post.
        tid = first["comments"][0]["thread_id"]
        peer(SECOND, "Selection")
        peer("c", "Private:")
        peer("Next question\x0aMore", "Next question", "More")
        peer("\x0c", "Focus")
        peer("\x0c", "Reader")
        peer("\x0c", "Review", edited)
        peer("", "Next question", "More", size=(28, 130))
        assert events("submitted") == [first]
        answer = cli("reply", DOC, tid, "--author", "Ada", "--body", "Both are safe")["thread"]
        peer("", "Both are safe", "1 new reply")
        peer("!\r", "1 unsent")
        see("", "1 new reply")
        see("J", "Reply 2/2 · m details")
        see("m", "Messages 2/2", tid, answer["messages"][-1]["id"], "Both are safe")
        see(ESC, "Cancelled")
        shared = REVIEW.read_bytes()
        queue_reply(peer, "Forget this answer", 2)
        queue_reply(peer, "Thanks\nAnd locks?", 3)
        peer("V", "Review preview · 1/3", "Reply to #" + tid)
        peer("n", "Review preview · 2/3")
        peer("d", "Remove reply?", "Forget this answer", CONFIRM)
        peer("y", "Review preview · 2/2", "2 unsent")
        peer("e", "Private:", "Thanks", "And locks?")
        peer("\x15Thanks\nWho locks?\r", "Who locks?", SEND)
        peer("N", "Cover note:")
        peer("Temporary note\r", "2 unsent + note")
        peer("N", "Cover note:", "Temporary note")
        peer("\x15\r", "2 unsent", SEND)
        peer("N", "Cover note:")
        peer("Explain locking\r", "2 unsent + note")
        peer(ESC, "focus")
        drafts = ("Forget this answer", "Thanks", "Who locks?", "Next question", "Temporary note", "Explain locking")
        no_plaintext(*drafts)
        assert events("submitted") == [first] and REVIEW.read_bytes() == shared
        assert [m["body"] for m in cli("thread", URL, tid)["thread"]["messages"]] == [edited, "Both are safe"]
        empty = see("V", "Review preview", "No unsent work")
        assert all(body not in empty for body in drafts)
        see(ESC, "focus")
        preview = peer("V", "Review preview · 1/2", "Explain locking", SEND)
        target = preview.index("Reply to #" + tid)
        assert preview.index(r"Next question\nMore!") < target < preview.index(r"Thanks\nWho locks?")
        assert all(body not in preview for body in ("Forget this answer", "And locks?", "Temporary note"))
        peer("s", "Review sent · cursor 2", "0 unsent")
        one, two = events("submitted", "submitted")
        assert one == first and two["author"] == "Jo" and two["note"] == "Explain locking"
        comment, = two["comments"]
        assert (comment["body"], comment["start"], comment["end"]) == ("Next question\nMore!", 25, 31)
        check_replies(two, tid, (1, "Thanks\nWho locks?"), prior=2)
        assert "new reply" not in see("", "Who locks?"), "reviewer's own reply was announced"
        receipt(peer, two)
        finish(peer)
        # Once the presentation closes, fresh discussion is immediate again.
        # It must not be mistaken for an additional delivery.
        see("", "Review finished", "r reply now")
        see("r", "Reply:", "Immediate", "Enter send")
        see("Ordinary follow-up\r", "Saved reply")
        messages = cli("thread", URL, tid)["thread"]["messages"]
        assert len(messages) == 4 and messages[-1]["body"] == "Ordinary follow-up", messages
        one, two_again, done = events("submitted", "submitted", "finished")
        assert one == first and two_again == two and done["author"] == "Jo"
        assert all(t["status"] == "open" for t in cli("threads", DOC)["threads"])


def from_html(see, before):
    see(SECOND, "Selection")
    body = "Which worker owns the queue?"
    queue(see, body)
    private(before, body)
    send(see)
    first, = events("submitted")
    check_worker(first, "Jo", (DOC.read_bytes().rindex(b"worker"), body))


def from_pipe(see, before):
    see("A", "Reviewer:")
    see("\x15Mira\r", "Reviewer Mira")
    see(SECOND, "Selection")
    queue(see, "Which worker?")
    private(before, "Which worker?")
    send(see)
    first, = events("submitted")
    check_worker(first, "Mira", (25, "Which worker?"))
    see("V", "Review preview", SEND)
    see("s", "Queue a comment or add a cover note")
    see("N", "Cover note:")
    see("Nothing else\r", "Nothing else", SEND)
    see("s", "Review sent · cursor 2")
    _, note = events("submitted", "submitted")
    assert note["note"] == "Nothing else" and note["comments"] == [] and note["author"] == "Mira"


def stale(see, before):
    see(SECOND, "Selection")
    queue(see, "Move this one")
    see(FIRST, "Selection")
    queue(see, "Include the context", 2)
    see("V", "Review preview")
    see("N", "Cover note:")
    see("Consider the move\r", "2 unsent + note")
    see(ESC, "focus")
    changed = DOC.read_bytes() + b"\r\n\r\n# A\r\n\r\nChanged **Paris** and worker."
    saved = DOC.with_suffix(".new")
    saved.write_bytes(changed)
    saved.replace(DOC)
    see("", "Changed Paris and worker.")
    see("V", "Review preview", "Cover note · STALE", SEND)
    see("s", "STALE note")
    see("N", "Cover note:", "Consider the move")
    see("\r", SEND)
    see("s", "STALE #1")
    see("r", "Reselect")
    see(SECOND + "c", "Review preview", "Move this one")
    see("n", "Review preview · 2/2")
    see("s", "STALE #2")
    private(before, "Move this one", "Include the context", "Consider the move")
    see("r", "Reselect")
    see("gvGc", "Review preview", "Include the context", SEND)
    see("s", "Review sent")
    event, = events("submitted")
    assert event["revision"] != REVISION and DOC.read_bytes() == changed
    assert event["note"] == "Consider the move"
    moved, span = event["comments"]
    start = changed.rindex(b"worker")
    assert (moved["start"], moved["end"], moved["quote"], moved["body"]) == (start, start + 6, "worker", "Move this one")
    assert (span["start"], span["end"], span["quote"].encode()) == (2, len(changed), changed[2:]), span
    assert span["section_start"] == 0 and moved["section_start"] == changed.rindex(b"# A")
    assert span["section_id"] != moved["section_id"] and span["heading"] == moved["heading"] == "A"


def finish_elsewhere(see, before):
    see(SECOND, "Selection")
    see("c", "Private:")
    see("Do not send", "Do not send")
    with terminal(DOCT, URL, "Sam") as peer:
        peer("", "connected", "Reviewer Sam", "0 unsent")
        peer("V", "Review preview", SEND)
        # Split the real prompt at every byte. The title alone must not release
        # the next keystroke, even when it arrived in a separate PTY read.
        prompt = peer("f", "Finish review?", read_size=1)
        assert "Ends new batches for everyone. Threads are unchanged." in prompt, prompt
        assert "Does not approve, resolve or delete anything." in prompt, prompt
        assert "Reviewer Sam · Worker study" in prompt, prompt
        # A painted background fills the rest of the footer with spaces.
        assert prompt.rstrip(" ").endswith(CONFIRM), prompt
        peer(ESC, "Review preview", SEND)
        private(before, "Do not send")
        peer("f", "Finish review?", CONFIRM)
        peer("y", "Review finished · cursor 1")
    see("", "Review finished")
    see("\r", "1 unsent")
    see("V", "Review preview", "Do not send")
    # Make the repaint after dismissing the quit prompt exceed the PTY buffer.
    see(ESC, "Document focus", size=(100, 240))
    see("q", "Discard unsent", CONFIRM)
    done, = events("finished")
    assert done["author"] == "Sam" and cli("threads", DOC)["threads"] == []


def restart(see, before):
    see(SECOND, "Selection")
    queue(see, "Never transfer")
    see("V", "Review preview", "Never transfer")
    print("queued", flush=True)  # Go restarts the host only after observing this checkpoint.
    assert "Never transfer" not in see("", "Review changed")
    assert "Never transfer" not in see("q", "Discard unsent", CONFIRM)
    private(before, "Never transfer")


def binding_loss(see, before):
    see(SECOND, "Selection")
    queue(see, "Preserve this draft")
    see("OK", "Baseline: available", "S save")
    see("S", "Save comparison pass?", CONFIRM, sensitive=True)
    other = DOC.with_name("other.md")
    other.write_bytes(DOC.read_bytes())
    cli("init", other)
    Path(str(other) + ".doct.json").replace(REVIEW)
    see("", "Presentation unavailable", "Baseline: missing", sensitive=True)
    see("q", "Discard unsent", CONFIRM)
    see(ESC, "Presentation unavailable")
    REVIEW.write_bytes(before)
    see("", "connected", "1 unsent")
    see("O", "Baseline: missing", "Full current document")
    see(ESC, "Document focus")
    see("V", "Review preview", "Preserve this draft")
    private(before, "Preserve this draft")
    see("q", "Discard unsent", CONFIRM)


def interrupted(see, before):
    finishing = SCENARIO == "lost_finish"
    if not finishing:
        see(SECOND, "Selection")
        queue(see, "Original question")
    see("V", "Review preview", SEND)
    if SCENARIO == "denied":
        see("s", "403")
        private(before, "Original question")
        see("e", "Private:", "Original question")
        see("\x15Updated question\r", "Updated question", SEND)
        see("s", "Review sent")
        event, = events("submitted")
        check_worker(event, "Jo", (25, "Updated question"))
        return

    if finishing:
        see("f", "Finish review?", CONFIRM)
    see("yy" if finishing else "ss", UNCONFIRMED)
    committed = REVIEW.read_bytes()
    kind = "finished" if finishing else "submitted"
    event, = events(kind)
    if not finishing:
        check_worker(event, "Jo", (25, "Original question"))
    see("s", "Review finished · cursor 1" if finishing else "Review sent · cursor 1")
    assert events(kind) == [event] and REVIEW.read_bytes() == committed, "retry duplicated publication"


@contextmanager
def session(quit_keys=b"q"):
    with terminal(DOCT, URL, "Jo", quit_keys=quit_keys) as see:
        host = {"status": ("Host disconnected", REMINDER), "file": ("Manual", REMINDER)}
        see("", "connected", "Worker study", "Presenter Ada", "Reviewer Jo", "0 unsent",
            "Café: worker and worker.", *host.get(SCENARIO, ()))
        yield see


def reject_unlock(code, *private_text, author="Jo"):
    with terminal(DOCT, URL, author, quit_keys=b"\x03") as see:
        screen = see("", "connected", "Reviewer " + author, "0 unsent")
        screen += unlock(see, code, "Cannot unlock")
        screen += see(ESC, "Review preview")
        assert all(body not in screen for body in private_text), "draft exposed without a valid unlock"


def seed_thread():
    return cli("comment", DOC, "--quote", "worker", "--start", "25",
               "--author", "Ada", "--body", "Existing question")["thread"]["id"]


def interrupted_edit():
    tid = seed_thread()
    shared = REVIEW.read_bytes()
    # This ordinary reply belongs to the same reviewer and exact thread, not
    # to the presentation. The two recovery paths must remain independent.
    with terminal(DOCT, DOC, "Jo", quit_keys=b"\x03") as local:
        local("", "Existing question")
        local("rLocal reply", "Reply: Local reply")

    drafts = ("First follow-up", "Earlier passage", "Other follow-up", "Open edit", "Cross-check both")
    with session(quit_keys=None) as see:
        see("", "Document focus", size=(24, 90))
        reply_hints = ("Enter queue", "memory only", "Ctrl+K protect", "PgUp/PgDn draft")
        see("r", "Reply:", "Threads focus", *reply_hints)
        see("", "Reply:", "Threads focus", *reply_hints, size=(16, 52))
        see(drafts[0], "Reply: " + drafts[0])
        see("\r", "1 unsent")
        see("\t", "Document focus", size=(36, 180))
        see(FIRST, "Selection")
        queue(see, drafts[1], 2)
        queue_reply(see, drafts[2], 3)
        see("V", "Review preview · 1/3")
        see("N", "Cover note:")
        see(drafts[4] + "\r", "3 unsent + note")
        see("p", "Review preview · 3/3")
        see("e", "Private:", drafts[2])
        see("\x15Open", "Private: Open")
        code = enable_recovery(see, composing=True)
        see(" edit", "Private: Open edit")
        # Demand a fresh frame. A paint containing the new text alone might
        # still say "Saving", and an unchanged status row need not repaint.
        for size in ((24, 90), (16, 52)):
            screen = see("", "Enter save", "Private: Open edit", "Saved locally", "Ctrl+U clear",
                         "PgUp/PgDn draft", size=size)
            # The recovery banner can also say Saved locally; check the editor prompt.
            prompt = screen[screen.rindex("Enter save"):].split("Private: Open edit", 1)[0]
            assert "Saved locally" in prompt and "Ctrl+K protect" not in prompt, screen
    no_plaintext(*drafts, code=code)
    reject_unlock(code, *drafts, author="jo")
    wrong = ("B" if code[0] == "A" else "A") + code[1:]
    reject_unlock(wrong, *drafts)
    with terminal(DOCT, DOC, "Jo") as local:
        local("", "B drafts")
        screen = local("B", "Saved draft 1/1", "Local reply")
        assert all(body not in screen for body in drafts)
        local("d", "Draft discarded")
    with session() as see:
        screen = restore(see, code)
        assert "Private: Open edit" in screen and "Review preview · 3/3" in screen
        see("!\r", "Open edit!", SEND)
        see(ESC, "focus")
        preview = see("V", drafts[0], drafts[1], "Open edit!", drafts[4], SEND)
        assert preview.index(drafts[0]) < preview.index(drafts[1]) < preview.index("Open edit!")
        assert drafts[2] not in preview and preview.count("Reply to #" + tid) == 2
        assert REVIEW.read_bytes() == shared
        events()
        see("s", "Review sent · cursor 1", "0 unsent")
        event, = events("submitted")
        assert event["author"] == "Jo" and event["note"] == drafts[4]
        comment, = event["comments"]
        assert (comment["start"], comment["quote"], comment["body"]) == (14, "worker", drafts[1])
        check_replies(event, tid, (0, drafts[0]), (2, "Open edit!"))
        receipt(see, event)
    reject_unlock(code, drafts[2])


def answer_reply(see, before):
    see("Pa", "Private answer · cutover")
    see(ESC + "[B \r", "1 unsent")
    send(see)
    first, = events("submitted")
    comment, = first["comments"]
    tid = comment["thread_id"]
    assert comment["answer"]["value"] is False
    see("P", "Current answers: 1")
    see("r", "Threads focus")
    queue_reply(see, "Which requirement?")
    see("V", "Reply to #" + tid, SEND)
    thread = cli("thread", DOC, tid)["thread"]
    opener = thread["messages"][0]
    guard = next(c["guard"] for c in thread["controls"] if c["id"] == opener["id"])
    cli("edit", DOC, opener["id"], "--guard", guard, "--body", "Approved")
    see("", "STALE #1")
    evidence = ("Inspect reply target", "No (false)", '"Jo": "Approved"', CONFIRM,
                "Original question: " + json.dumps(comment["quote"]), REVISION)
    see("r", "Answer · cutover · approve · current", *evidence)
    cli("reattach", DOC, tid, "--quote", "worker", "--start", "14")
    see("", "Thread changed · inspect again", "STALE #1")
    see("r", "Answer · cutover · approve · STALE", "Current bytes [14,20)", *evidence)
    see("y", "Review preview", SEND)
    see("s", "Review sent · cursor 2")
    _, second = events("submitted", "submitted")
    check_replies(second, tid, (0, "Which requirement?"))


def interrupted_guard():
    tid = seed_thread()
    with session(quit_keys=b"y") as see:
        code = enable_recovery(see)
        queue_reply(see, "First query")
        queue_reply(see, "Second query", 2)
        see("", "2 unsent", "Saved locally", size=(40, 160))
        see("q", "Quit and keep saved draft?", CONFIRM)

    # Same Markdown and quote, but a different occurrence and thread guard.
    cli("reattach", DOC, tid, "--quote", "worker", "--start", "14")
    shared = REVIEW.read_bytes()
    with session() as see:
        screen = restore(see, code)
        assert "STALE #1" in screen and "STALE #2" in screen
        for index in (1, 2):
            see("s", f"STALE #{index}")
            assert REVIEW.read_bytes() == shared, "sent a partially rechecked batch"
            events()
            see("r", "Inspect reply target", tid, "Current bytes [14,20)", "Existing question", CONFIRM)
            see("y", "Review preview", SEND)
            if index == 1:
                see("n", "Review preview · 2/2")
        see("s", "Review sent · cursor 1")
        event, = events("submitted")
        assert event["comments"] == []
        check_replies(event, tid, (0, "First query"), (1, "Second query"))


def resume_listener():
    print("queued", flush=True)
    assert sys.stdin.readline() == "resumed\n", "listener was not resumed"


def interrupted_region():
    def digest():
        return hashlib.sha256(DOC.with_name("panel.png").read_bytes()).hexdigest()

    shared = REVIEW.read_bytes()
    original = digest()
    with session(quit_keys=None) as see:
        code = enable_recovery(see)
        see("Y", "panel.png")
        see("R5000,0,5000,5000\r", "Private:")
        see("Upper corner\r", "1 unsent")
        see("V", "5000,0,5000,5000", original)
        see("", "Upper corner", "Saved locally", size=(40, 160))
    resume_listener()
    assert digest() != original
    with session() as see:
        screen = restore(see, code, rebind=True)
        assert "STALE #1" in screen and original in screen and "Upper corner" in screen
        see("s", "STALE #1")
        private(shared, "Upper corner")
        see("r", "Reselect")
        see("Y", "panel.png")
        see("R0,0,5000,5000\r", "Review preview", "Upper corner", digest(), SEND)
        see("s", "Review sent · cursor 1")
        event, = cli("feedback", REVIEW_ID, "--asset", "panel.png")["events"]
        comment, = event["comments"]
        assert event["revision"] == REVISION and comment["body"] == "Upper corner" and not comment["stale"]
        assert comment["target"]["image"]["sha256"] == digest()
        assert comment["target"]["rect"] == dict(x=0, y=0, width=5000, height=5000)


def competing_clients():
    shared = REVIEW.read_bytes()
    with session() as owner:
        code = enable_recovery(owner)
        owner(SECOND, "Selection")
        queue(owner, "Only this occurrence")
        owner("V", "Review preview")
        owner("", "Only this occurrence", "Saved locally", size=(40, 160))
        with session(quit_keys=None) as other:
            assert "Only this occurrence" in restore(other, code)
            owner("N", "Cover note:")
            owner("Newer note\r", "Newer note", SEND)
            owner("", "Newer note", "Saved locally", size=(36, 180))
            other("s", "Unsaved", "conflict")
            private(shared, "Only this occurrence", "Newer note")
        owner("D", "Discard private draft?", CONFIRM)
        owner("y", "Draft discarded")
    reject_unlock(code, "Only this occurrence", "Newer note")
    private(shared, "Only this occurrence", "Newer note")


def interrupted_delivery():
    finishing = SCENARIO != "recover_send"
    if not finishing:
        tid = seed_thread()
    with session(quit_keys=None) as see:
        code = enable_recovery(see)
        if finishing:
            see("V", "Review preview", SEND)
            see("f", "Finish review?", CONFIRM)
            see("y", UNCONFIRMED)
        else:
            queue_reply(see, "Is it durable?")
            see("\t", "Document focus")
            see(FIRST, "Selection")
            queue(see, "What about this one?", 2)
            see("V", "Review preview", "Reply to #" + tid)
            see("N", "Cover note:")
            see("Check both workers\r", SEND)
            see("s", UNCONFIRMED)
    if SCENARIO == "other_finish":
        # We lost a refusal, not a receipt. A different reviewer's finish
        # must not release the frozen intent or be returned as our own.
        events()
        resume_listener()
        done, = events("finished")
        assert done["author"] == "Sam"
        committed = REVIEW.read_bytes()
        with session() as see:
            screen = restore(see, code, rebind=True, pending=True)
            assert "Finish review · " in screen and done["submission_id"] not in screen
            see("s", "HTTP 409", "review submission rejected")
            see("D", "Discard private draft?", CONFIRM)
            see("y", "Draft discarded")
        assert events("finished") == [done] and REVIEW.read_bytes() == committed
        return

    event, = events("finished" if finishing else "submitted")
    assert event["author"] == "Jo"
    if finishing:
        kinds, expected = ("finished",), [event]
    else:
        check_replies(event, tid, (0, "Is it durable?"))
        comment, = event["comments"]
        assert (comment["body"], comment["start"]) == ("What about this one?", 14)
        assert event["note"] == "Check both workers"
        resume_listener()
        kinds = ("submitted", "finished")
        expected = events(*kinds)
        assert expected[0] == event and expected[1]["author"] == "Sam"
    committed = REVIEW.read_bytes()
    no_plaintext(code=code)
    with session() as see:
        pending = restore(see, code, rebind=not finishing, pending=True)
        assert event["submission_id"] in pending and event["revision"] in pending
        see("e", "Unconfirmed · retry unchanged")
        retry(see, event)
    assert REVIEW.read_bytes() == committed, "recovery rewrote the confirmed review"
    assert events(*kinds) == expected
    reject_unlock(code)


def activity(see, before):
    # Supply real listener evidence in discrete steps so that even phases
    # too short to sample with the automatic worker get a complete PTY frame.
    path = DOC.parent / "activity" / (REVIEW_ID + ".json")

    def beat(number, phase, cursor, marker):
        temp = path.with_suffix(".new")
        with temp.open("x") as output:
            os.fchmod(output.fileno(), 0o600)
            json.dump(dict(review_id=REVIEW_ID, document_id=DOCUMENT_ID, instance=INSTANCE,
                           phase=phase, cursor=cursor, beat=number), output)
        temp.replace(path)
        assert REMINDER not in see("", marker)

    beat(1, "waiting", 0, "Host waiting")
    see(SECOND, "Selection")
    queue(see, "Next turn?")
    private(before, "Next turn?")
    see("V", "Review preview", SEND)
    see("s", "Review sent · cursor 1", "Awaiting pickup")
    event, = events("submitted")
    see("Pa", "Private answer · cutover")
    see(ESC + "[B \tWait!" + ESC + "[D", "Wait▏!", "[x] No")
    see("", "Wait▏!", "Memory only", size=(24, 80))
    beat(2, "reviewing", 1, "Host reviewing")
    tid = event["comments"][0]["thread_id"]
    cli("reply", DOC, tid, "--author", "Ada", "--body", "Next week")
    see("", "1 new reply", "J after editing", "Host reviewing")
    beat(3, "responding", 1, "Host responding")
    see("J" + ESC + "[200~VsJ" + ESC + "[201~", "WaitJVsJ▏!")
    see("\r", "Queued privately", "J jump")
    see("J", "Reply 2/2", "Next week")
    see("V", "1 unsent", "No (false)", "WaitJVsJ!")
    see("d", "Remove answer?", CONFIRM)
    see("y", "0 unsent")
    see(ESC, "focus")
    beat(4, "waiting", 1, "Host waiting")
    path.unlink()
    see("", "Host disconnected", REMINDER)
    assert events("submitted") == [event]


if __name__ == "__main__":
    DOCT, SCENARIO, URL, path, REVIEW_ID, DOCUMENT_ID, REVISION, INSTANCE = sys.argv[1:]
    DOC, REVIEW = Path(path), Path(path + ".doct.json")
    source = DOC.read_bytes()
    image = "\r\n\r\n![View](panel.png)" if SCENARIO == "region" else ""
    if SCENARIO not in ("answer_reply", "html"):
        article = source.split(b"\r\n\r\n", 1)[1] if SCENARIO == "status" else source
        assert article == ("# A\r\n\r\nCafé: worker and worker." + image).encode()
    recovery = {"edit": interrupted_edit, "guard": interrupted_guard, "region": interrupted_region,
                "conflict": competing_clients, "recover_send": interrupted_delivery,
                "recover_finish": interrupted_delivery, "other_finish": interrupted_delivery}
    if SCENARIO in recovery:
        recovery[SCENARIO]()
    else:
        scenario = {"file": reconsider, "html": from_html, "stdin": from_pipe, "answer_reply": answer_reply, "stale": stale, "finish": finish_elsewhere,
                    "restart": restart, "binding": binding_loss, "denied": interrupted, "lost_send": interrupted,
                    "lost_finish": interrupted, "status": activity}[SCENARIO]
        with session(quit_keys=b"y" if SCENARIO in ("finish", "restart", "binding") else b"q") as see:
            scenario(see, REVIEW.read_bytes())
    if SCENARIO != "stale":
        assert DOC.read_bytes() == source
