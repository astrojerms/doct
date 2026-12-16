"""Keyboard journeys against a foreground doct presentation, also used by the browser handoff."""

import fcntl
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


LIMIT = 10
CSI = re.compile(rb"\x1b\[[0-?]*[ -/]*[@-~]")
ESC = "\x1b"
SEND = "s Send review · f Finish review · N cover note · ? help · Esc back"
CONFIRM = "y confirm · Esc cancel"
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

    def see(keys, *markers, size=None, read_size=32768):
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
            assert b"\x1b]0;sneaky\x07" not in output, "presentation title emitted a terminal command"
            if not output.endswith(end):
                continue
            text = CSI.sub(b"", output).decode(errors="replace")
            if all(marker in text for marker in markers):
                return text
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
                press(quit_keys, time.monotonic() + LIMIT)
                # The final repaint can fill the PTY and block exit. Watch the
                # child as well: we keep the slave open to check its settings.
                exited = os.pidfd_open(child.pid)
                try:
                    deadline = time.monotonic() + LIMIT
                    while (left := deadline - time.monotonic()) > 0:
                        if master not in select.select([master, exited], [], [], left)[0]:
                            break
                        os.read(master, 32768)
                finally:
                    os.close(exited)
                status = child.wait(timeout=0)
                assert status == 0, status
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
            assert event["comments"] == [] and not event.get("note"), event
    return page["events"]


def private(before, *bodies):
    events()
    assert REVIEW.read_bytes() == before, "private typing modified the shared discussion"
    assert cli("threads", URL)["threads"] == []
    for file in Path(os.environ["XDG_CONFIG_HOME"]).rglob("*"):
        if file.is_file():
            data = file.read_bytes()
            assert not any(b.encode() in data for b in bodies), f"private draft persisted to {file}"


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

        # Preserve a new composition over resize and an external reply. Ordinary
        # replies are immediate even while a separate private batch is pending.
        tid = first["comments"][0]["thread_id"]
        peer(SECOND, "Selection")
        peer("c", "Private:")
        peer("Next question\x0aMore", "Next question", "More")
        peer("\x0c", "Focus")
        peer("\x0c", "Reader")
        peer("\x0c", "Review", edited)
        peer("", "Next question", "More", size=(28, 130))
        assert events("submitted") == [first]
        cli("reply", DOC, tid, "--author", "Ada", "--body", "Both are safe")
        peer("", "Both are safe")
        peer("!\r", "1 unsent")
        peer("r", "Reply:")
        peer("Thanks\r", "Saved reply")
        assert events("submitted") == [first]
        assert [m["body"] for m in cli("thread", DOC, tid)["thread"]["messages"]] == [
            edited, "Both are safe", "Thanks"]
        send(peer)
        finish(peer)
        one, two, done = events("submitted", "submitted", "finished")
        assert one == first and two["author"] == done["author"] == "Jo"
        comment, = two["comments"]
        assert (comment["body"], comment["start"], comment["end"]) == ("Next question\nMore!", 25, 31)
        assert all(t["status"] == "open" for t in cli("threads", DOC)["threads"])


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
    changed = DOC.read_bytes() + b"\r\n\r\n# A\r\n\r\nChanged **Paris** and worker."
    saved = DOC.with_suffix(".new")
    saved.write_bytes(changed)
    saved.replace(DOC)
    see("", "Changed Paris and worker.")
    see("V", "Review preview", "STALE", SEND)
    see("s", "STALE #1")
    see("r", "Reselect")
    see(SECOND + "c", "Review preview", "Move this one")
    see("n", "Review preview · 2/2")
    see("s", "STALE #2")
    private(before, "Move this one", "Include the context")
    see("r", "Reselect")
    see("gvGc", "Review preview", "Include the context", SEND)
    see("s", "Review sent")
    event, = events("submitted")
    assert event["revision"] != REVISION and DOC.read_bytes() == changed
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
    see("yy" if finishing else "ss", "Unconfirmed · s retry exactly · Esc inspect document")
    committed = REVIEW.read_bytes()
    kind = "finished" if finishing else "submitted"
    event, = events(kind)
    if not finishing:
        check_worker(event, "Jo", (25, "Original question"))
    see("s", "Review finished · cursor 1" if finishing else "Review sent · cursor 1")
    assert events(kind) == [event] and REVIEW.read_bytes() == committed, "retry duplicated publication"


if __name__ == "__main__":
    DOCT, SCENARIO, URL, path, REVIEW_ID, DOCUMENT_ID, REVISION = sys.argv[1:]
    DOC, REVIEW = Path(path), Path(path + ".doct.json")
    source = DOC.read_bytes()
    assert source == "# A\r\n\r\nCafé: worker and worker.".encode()
    scenario = {"file": reconsider, "stdin": from_pipe, "stale": stale, "finish": finish_elsewhere,
                "restart": restart, "denied": interrupted, "lost_send": interrupted, "lost_finish": interrupted}[SCENARIO]
    with terminal(DOCT, URL, "Jo", quit_keys=b"y" if SCENARIO in ("finish", "restart") else b"q") as see:
        see("", "connected", "Worker study", "Presenter Ada", "Reviewer Jo", "0 unsent", "Café: worker and worker.")
        scenario(see, REVIEW.read_bytes())
    if SCENARIO != "stale":
        assert DOC.read_bytes() == source
