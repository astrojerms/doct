"""Linux PTY scenarios for the doct binary built by TestMain."""

import fcntl
import hashlib
import json
import os
import pty
import re
import resource
import select
import signal
import struct
import subprocess
import sys
import termios
import time
from contextlib import ExitStack, contextmanager
from pathlib import Path
from urllib.request import urlopen

sys.path.insert(0, str(Path(__file__).resolve().parent))
from pty_wait import draft_quit_code, input_barrier, send_input_prefix, wait_terminal


DOCT, DIRECTORY, SCENARIO = sys.argv[1:4]
DOC = Path("draft notes.md")
REVIEW = Path(f"{DOC}.doct.json")
LIMIT = 8
UNSAFE = "\x1b]0;untrusted title\x07"
CSI = re.compile(rb"\x1b\[[0-?]*[ -/]*[@-~]")
LIGHT = b"\x1b[38;5;234;48;5;231m"
DARK = b"\x1b[38;5;254;48;5;233m"


def profile(name):
    home = Path(name).resolve()
    return dict(HOME=str(home), XDG_CONFIG_HOME=str(home / ".config"),
                XDG_STATE_HOME=str(home / ".local/state"), XDG_DATA_HOME=str(home / ".local/share"),
                XDG_CACHE_HOME=str(home / ".cache"))


def cli(*args):
    return json.loads(subprocess.check_output([DOCT, *args, "--json"], timeout=LIMIT))


def read_source(target):
    return subprocess.check_output([DOCT, "read", target], timeout=LIMIT)


def receive(fd, *markers):
    # Match new output only, including redraws split across multiple reads.
    deadline = time.monotonic() + LIMIT
    data = bytearray()
    text = ""
    while (left := deadline - time.monotonic()) > 0 and select.select([fd], [], [], left)[0]:
        chunk = os.read(fd, 16384)
        if not chunk:
            break
        data.extend(chunk)
        assert UNSAFE.encode() not in data, "untrusted terminal escape emitted"
        text = CSI.sub(b"", data).decode(errors="replace")
        if all(marker.search(text) if isinstance(marker, re.Pattern) else marker in text for marker in markers):
            return text, data
    raise AssertionError(f"waiting for {markers!r}, received {text!r}")


@contextmanager
def launch(*args, **kwargs):
    with subprocess.Popen([DOCT, *args], start_new_session=True, **kwargs) as child:
        try:
            yield child
        finally:
            if child.poll() is None:
                # Also stop a foreground editor if an assertion failed mid-edit.
                os.killpg(child.pid, signal.SIGKILL)
                child.wait(timeout=LIMIT)


@contextmanager
def terminal(*args, columns=140, rows=32, quit_keys=b"q", quit_draft=False, expected_status=0, home=None,
             workspace=None, credentials=None, forbidden=()):
    master, slave = pty.openpty()
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
        cooked = termios.tcgetattr(slave)
        output = bytearray()
        last_frame = b""

        def take_tty():
            fcntl.ioctl(0, termios.TIOCSCTTY, 0)

        def see(keys, *markers, split_at=None, check_cooked=False, resize=None, barrier=False):
            nonlocal last_frame
            if resize:
                fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", *resize, 0, 0))
            if keys:
                keys = keys if isinstance(keys, bytes) else keys.encode()
                if barrier:
                    input_barrier(master, slave, LIMIT)
                if split_at:
                    send_input_prefix(master, slave, keys[:split_at], LIMIT)
                    keys = keys[split_at:]
                os.write(master, keys)
            _, raw = receive(master, *markers)
            last_frame = raw
            if forbidden:
                output.extend(raw)
            if check_cooked:
                assert termios.tcgetattr(slave) == cooked, "editor inherited changed terminal settings"
            return raw

        env = dict(os.environ, **profile(home)) if home else None
        if credentials:
            env = dict(env or os.environ, **credentials)
        command = ("workspace", workspace, "tui") if workspace else ("tui",)
        with launch(*command, *args, stdin=slave, stdout=slave, stderr=slave,
                    preexec_fn=take_tty, env=env) as child:
            yield see, child.pid
            if quit_draft:
                os.write(master, draft_quit_code(CSI.sub(b"", last_frame)))
            elif quit_keys:
                os.write(master, quit_keys)
            status = wait_terminal(child, master, LIMIT, output)
            assert status == expected_status, status
            assert termios.tcgetattr(slave) == cooked, "terminal settings not restored"
            assert UNSAFE.encode() not in output, "untrusted terminal escape emitted"
            if forbidden:
                visible = CSI.sub(b"", output)
                assert not any(text.encode() in visible for text in forbidden), "private output in terminal"
    finally:
        os.close(slave)
        os.close(master)


def shutdown():
    # Quit early in a frame larger than the Linux PTY queue. The privacy
    # check must still see the last line, not just the prefix read by see().
    DOC.write_text("~~~\nStart of paint\n" + ("0123456789" * 5 + "\n") * 110 + "Last visible marker\n~~~\n")
    try:
        with terminal(DOC, columns=180, rows=140, forbidden=("Last visible marker",)) as (see, _):
            assert b"Last visible marker" not in see("", "Start of paint")
    except AssertionError as err:
        if str(err) != "private output in terminal":
            raise
    else:
        raise AssertionError("missed forbidden output while quitting")


def inspect_thread(see, tid):
    see("m", tid)
    see("\x1b", "Cancelled")


def offline():
    source = "é go *go*\r\n\r\nTry **this** next.\r\n\r\n" + "More.\r\n\r\n" * 45 + "Last section"
    DOC.write_bytes(source.encode())
    with terminal(DOC, "--author", "Mira", quit_draft=True) as (see, _):
        see("", "doct", "local", "rendered", DOC.name, "é go go", "Threads")
        see("?", "Keyboard help")
        see("\x1b", "Document")
        see("G", "Last section")
        see("g", "é go go")
        see("t", "raw", "é go *go*")
        see("t", "rendered", "é go go")
        assert not REVIEW.exists()

        # Reverse selection with the left arrow: the second go, not the first.
        see("$v\x1b[Dc", "Comment:")
        see("Why caféX\x7f?\r", "Saved comment", "Mira", "Why café?", "attached")
        first, = cli("threads", DOC)["threads"]
        assert first["anchor"]["quote"] == "go", first
        assert first["location"] == {"state": "attached", "start": 7, "end": 9}, first
        see("\t", "Threads focus")
        see("\t", "Document")
        see("x", "Saved resolve", "resolved")
        assert cli("thread", DOC, first["id"])["thread"]["status"] == "resolved"
        see("x", "Saved reopen", "open")

        see("t", "raw")
        see("gjj0v$H", "Saved highlight")
        see("[r", "Reply:")
        see("Back to go\r", "Saved reply", "Back to go")
        one, two = cli("threads", DOC)["threads"]
        assert one["id"] == first["id"] and one["status"] == "open", one
        assert [(m["author"], m["body"]) for m in one["messages"]] == [
            ("Mira", "Why café?"), ("Mira", "Back to go")
        ], one
        assert two["anchor"]["quote"] == "Try **this** next." and two["messages"] == [], two
        assert DOC.read_bytes() == source.encode()

        # The selected bytes still match, but another editor changed the revision.
        before = REVIEW.read_bytes()
        see("g0v$cHeld locally", "Held locally")
        DOC.write_bytes(source.replace("Try", "Changed elsewhere").encode())
        see("", "Changed elsewhere", "stale")
        see("\r!", "Held locally!")
        see("\x1b", "Draft kept")
        see("q", "Unsaved draft text will be lost.", " to discard")
    assert REVIEW.read_bytes() == before, "posted a stale selection"


def utf8():
    DOC.write_text("Review this.")
    pasted = "A\ufffdB".encode()
    prefix = b"a" * 250 + b"split"
    letter = "क".encode()
    with terminal(DOC) as (see, _):
        see("", "Review this.")
        see("v$H", "Saved highlight")
        see("r", "Reply:")
        see(b"\x1b[200~" + pasted + b"\x1b[201~\r", "Saved reply")

        see("r", "Reply:")
        # Wait for the draft redraw before completing the split UTF-8 character
        # so the terminal cannot read both writes in one batch.
        see(prefix + letter[:1], "split")
        see(letter[1:] + b"\r", "Saved reply")
    thread, = cli("threads", DOC)["threads"]
    bodies = [m["body"].encode() for m in thread["messages"]]
    assert bodies == [pasted, prefix + letter], bodies


def paste():
    DOC.write_text("Review this.")
    with terminal(DOC) as (see, _):
        see("", "Review this.")
        # Only the keys after the paste should run. A standalone Esc must
        # still cancel the resulting draft without waiting for another key.
        see("\x1b[200~vH\x1b[201~vcDiscard", "Comment:", "Discard", split_at=1)
        see("\x1b", "Cancelled")
        assert not REVIEW.exists(), "pasted vH created a highlight"

        # One burst, a read between the Escs, and a split inside the opener.
        # The first Esc cancels; the pasted CR must never submit the draft.
        for split_at in (None, 1, 2):
            see("vcDiscard me", "Comment:", "Discard me")
            see("\x1b\x1b[200~abc\rdef\x1b[201~", "Cancelled", split_at=split_at)
            assert not REVIEW.exists(), "pasted CR submitted a cancelled draft"

            # Wait for a real command after the frame before inspecting disk.
            see("\x1b\x1b[200~vH\x1b[201~t", "local · raw", split_at=split_at)
            assert not REVIEW.exists(), "Esc followed by pasted vH created a highlight"
            see("t", "local · rendered")

        see("vcDraft", "Draft")
        see("\x1b[200~q\x1b[201~", "Draftq", split_at=1)
        see("\r", "Saved comment")
    thread, = cli("threads", DOC)["threads"]
    assert [m["body"] for m in thread["messages"]] == ["Draftq"], thread


def descriptors(pid):
    fds = list(Path(f"/proc/{pid}/fd").iterdir())
    polls = 0
    for fd in fds:
        try:
            if os.readlink(fd) == "anon_inode:[eventpoll]":
                polls += 1
        except FileNotFoundError:
            pass  # The local watcher can close a file during enumeration.
    return len(fds), polls


def prepare_editor():
    DOC.write_text("First paragraph\n\nEdit **here**.")
    # A line-oriented editor needs a real cooked terminal and one intact path.
    program = Path(os.environ["EDITOR"])
    program.write_text("""#!/bin/sh
set -eu
test -t 0
test -t 1
test "$#" = 2
echo "editing $1 $2"
read -r line
if [ "$line" = crash ]; then
    stty raw -echo
    echo "leaving terminal raw"
    exit 7
fi
if [ "$line" = abort ]; then exit 7; fi
printf '%s\\n' "$line" > "$2"
""")
    program.chmod(0o700)
    return program


def reader_failure():
    prepare_editor()
    with terminal(DOC, quit_keys=None, expected_status=1) as (see, pid):
        see("", "Edit here.")
        see("Ge", f"editing +3 {DOC.resolve()}", check_cooked=True)
        # Only doct runs out of descriptors, after the editor has started.
        resource.prlimit(pid, resource.RLIMIT_NOFILE, (3, 3))
        raw = see("abort\r", "too many open files")
        # A failed restart may avoid taking over the display altogether.
        assert raw.rfind(b"\x1b[?25l") <= raw.rfind(b"\x1b[?25h"), "cursor still hidden"
        assert raw.rfind(b"\x1b[?1049h") <= raw.rfind(b"\x1b[?1049l"), "still on alternate screen"
        assert raw.rfind(b"\x1b[?2004h") <= raw.rfind(b"\x1b[?2004l"), "bracketed paste still enabled"


def editor():
    program = prepare_editor()
    path = DOC.resolve()

    def crash(see, doc=DOC):
        see("Ge", f"editing +3 {doc.resolve()}")
        raw = see("crash\r", "leaving terminal raw", "Editor failed:", "local · rendered")
        # A PTY doesn't emulate keyboard modes. Check the recovery commands
        # on the alternate screen, then inject reports still in flight.
        _, alt, resumed = raw.rpartition(b"\x1b[?1049h")
        assert alt and b"\x1b[>4;0m" in resumed, "xterm modifyOtherKeys not reset"
        assert b"\x1b[=0u" in resumed, "kitty keyboard flags not reset"

    # Quit directly after a failed editor leaves the PTY raw. terminal()
    # compares the shell's full settings before launch and after quit.
    with terminal(DOC) as (see, _):
        see("", "Edit here.")
        crash(see)

    # An editor can also leave the emulator sending CSI-u keys. Send Esc
    # alone, then quit from a new draft with Ctrl-C instead of normal-mode q.
    with terminal(DOC, quit_keys=b"\x1b[99;5u") as (see, _):
        see("", "Edit here.")
        crash(see)
        see("vcDraft", "Comment:", "Draft")
        see("\x1b[27u", "Cancelled")
        assert not REVIEW.exists(), "CSI-u Esc submitted the draft"
        see("vcUnsent", "Comment:", "Unsent")
    assert not REVIEW.exists(), "CSI-u Ctrl-C submitted the draft"

    # xterm modifyOtherKeys reports Shift-H and Ctrl-C in a different order
    # than CSI-u. Check the persisted text and quit from a second draft.
    xterm = Path("xterm.md")
    xterm.write_bytes(DOC.read_bytes())
    with terminal(xterm, quit_keys=b"\x1b[27;5;99~") as (see, _):
        see("", "Edit here.")
        crash(see, xterm)
        see("vc\x1b[27;2;72~i\r", "Saved comment")
        saved = cli("threads", xterm)["threads"]
        thread, = saved
        assert [m["body"] for m in thread["messages"]] == ["Hi"], thread
        see("vcUnsent", "Comment:", "Unsent")
    assert cli("threads", xterm)["threads"] == saved, "xterm Ctrl-C posted another comment"

    with terminal(DOC) as (see, pid):
        see("", "Edit here.")
        counts = [descriptors(pid)]
        crash(see)
        for revision, line in enumerate((3, 1, 1, 1), 1):
            editing = f"editing +{line} {path}"
            see("Ge", editing, check_cooked=True)
            see("abort\r", "Editor failed:")
            counts.append(descriptors(pid))

            see("Ge", editing)
            update = f"from editor {revision}"
            see(f"Updated **{update}**\r", f"Updated {update}")
            counts.append(descriptors(pid))

        # Also exercise failure to start, with a real key after each return.
        program.unlink()
        for _ in range(3):
            see("e", "Editor failed:")
            see("t", "local · raw", f"Updated **{update}**")
            see("t", "local · rendered")
            counts.append(descriptors(pid))

    # The watcher and a snapshot read may temporarily open a file each.
    total, polls = counts[0]
    assert all(n <= total + 2 and p <= polls for n, p in counts), f"(fds, epolls): {counts}"
    assert DOC.read_text() == f"Updated **{update}**\n"
    assert not REVIEW.exists()


def serve(stack, addr="127.0.0.1:0"):
    server = stack.enter_context(launch("serve", DOC, "--addr", addr, stdout=subprocess.PIPE))
    address, _ = receive(server.stdout.fileno(), "\n")
    base = address.strip()
    assert base.startswith("http://127.0.0.1:"), base
    return server, base


def connected():
    source = "Ship **it** now.\n\nSecond paragraph."
    DOC.write_text(source)
    with ExitStack() as sessions:
        server, url = serve(sessions)
        with terminal(url, columns=54) as (see, _):
            see("", "connected", "rendered", DOC.name, "Ship it now.")
            see("e", "Editor is local only")
            see("v$c", "Comment:")
            see("Ready to ship?\r", "Saved comment")
            see("\t", "Threads focus", "Jo · ", "Ready to ship?")
            thread, = cli("threads", DOC)["threads"]
            assert thread["anchor"]["quote"] == "Ship **it** now.", thread
            see("rPending answerक्त", "Reply:", "Pending answerक्त")
            external = "Peer message" + UNSAFE
            cli("reply", url, thread["id"], "--author", "Sam", "--body", external)
            see("", "Sam", "Peer message")
            # One Backspace removes the whole Indic conjunct, not just its final त.
            see("\x7f\r", "Saved reply", "Pending answer")
            saved = cli("thread", DOC, thread["id"])["thread"]
            assert [m["body"] for m in saved["messages"]] == [
                "Ready to ship?", external, "Pending answer"
            ], saved

            # Same URL, same Markdown and same sidecar. Only the server instance
            # changes. A missed reply must arrive without another key or write.
            see("\t", "Document focus", "Ship it now.")
            see("g0v$cKeep this draft", "Keep this draft")
            see("\t", "Threads focus", "Pending answer")
            server.terminate()
            assert server.wait(timeout=LIMIT) == 0
            see("", "reconnecting")
            cli("reply", DOC, thread["id"], "--body", "During outage")
            before = REVIEW.read_bytes()
            _, restarted = serve(sessions, url.removeprefix("http://"))
            assert restarted == url
            see("", "connected", "During outage", "stale")
            see("\r!", "Keep this draft!")
            see("\x1b", "Draft kept")
            assert REVIEW.read_bytes() == before, "replayed a draft across sessions"
            see("\t", "Document focus", "Ship it now.")
            see("g0v$c", "Comment:", "Keep this draft!")
            see("\r", "Saved comment")
            original, resumed = cli("threads", url)["threads"]
            assert [m["body"] for m in original["messages"]] == [
                "Ready to ship?", external, "Pending answer", "During outage"
            ], original
            assert resumed["author"] == "Jo" and resumed["messages"][0]["body"] == "Keep this draft!", resumed
            assert DOC.read_text() == source
            DOC.write_text("Replacement paragraph.")
            see("", "Replacement paragraph.")
            see("\t", "Threads focus", "detached")
    assert all(t["location"]["state"] == "detached" for t in cli("threads", DOC)["threads"])

    # A restart must not turn a thread-only inbox selection into the first row.
    first, second = original["id"], resumed["id"]
    for tid in (first, second):
        cli("assign", DOC, tid, "--to", "Jo")
    with ExitStack() as sessions:
        server, url = serve(sessions)
        with terminal(url) as (see, _):
            see("", "connected", "Replacement paragraph.")
            see("in", "Inbox 2/2", second)
            see("\r", "Threads focus 2/2", "Keep this draft!")
            inspect_thread(see, second)
            server.terminate()
            assert server.wait(timeout=LIMIT) == 0
            see("", "reconnecting")
            _, restarted = serve(sessions, url.removeprefix("http://"))
            assert restarted == url
            see("", "connected")
            see("-", "Saved unassign")
            assert cli("thread", DOC, first)["thread"].get("assignee") == "Jo"
            assert not cli("thread", DOC, second)["thread"].get("assignee")


def author():
    del os.environ["DOCT_AUTHOR"]
    DOC.write_text("Review this.")
    with terminal(DOC) as (see, _):
        see("", "as local")
        see("A", "Author:")
        see("Mira\r", "Author saved")
    assert not REVIEW.exists()
    assert cli("author")["author"] == "Mira"

    with terminal(DOC) as (see, _):
        see("", "as Mira")
        see("v$cHello\r", "Saved comment")
        before = REVIEW.read_bytes()
        see("A", "Author:")
        see("Ren\r", "Author saved")
    assert REVIEW.read_bytes() == before
    thread, = cli("threads", DOC)["threads"]
    assert thread["messages"][0]["author"] == "Mira"
    reply = cli("reply", DOC, thread["id"], "--body", "Thanks")["thread"]
    assert reply["messages"][-1]["author"] == "Ren"

    os.environ["DOCT_AUTHOR"] = "Sam"
    with terminal(DOC) as (see, _):
        see("", "as Sam")
    with terminal(DOC, "--author", "Jo") as (see, _):
        see("", "as Jo")
    del os.environ["DOCT_AUTHOR"]
    with terminal(DOC) as (see, _):
        see("", "as Ren")
        see("A", "Author:")
        see("\r", "Author cleared")
    assert cli("author")["author"] == ""
    with terminal(DOC) as (see, _):
        see("", "as local")


def discussion():
    source = b"Review this passage.\r\n"
    DOC.write_bytes(source)
    tid = cli("comment", DOC, "--quote", "this passage", "--body", "Opening question")["thread"]["id"]
    for _ in range(2):
        cli("reply", DOC, tid, "--author", "Sam", "--body", "Same answer")
    cli("highlight", DOC, "--quote", "this")
    _, other = cli("threads", DOC)["threads"]
    snapshot = cli("thread", DOC, tid)
    opener, sibling, reply = snapshot["thread"]["messages"]
    mid = reply["id"]
    fragment = f"#message?document={snapshot['document_id']}&id={mid}&thread={tid}"

    with ExitStack() as sessions:
        target = serve(sessions)[1] if SCENARIO == "live_discussion" else DOC
        link = fragment if target == DOC else target + "/" + fragment
        before = REVIEW.read_bytes()
        with terminal(target, columns=220) as (see, _):
            see("", "Opening question", "Same answer")
            see("m", "Messages 1/3", opener["id"])
            see("nn", "Messages 3/3", mid)
            raw = see("L", "Copy link", link)
            assert str(DOC.resolve()).encode() not in raw
            if target == DOC:
                assert b"http" not in raw
            see("\x1b", "Messages 3/3")
            see("E", "Edit: Same answer")
            see("\x15Discard", "Edit: Discard")
            see("\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before

            see("mnnE", "Edit: Same answer")
            see("\x15Corrected\r", "Saved edit", "edited", "Corrected")
            messages = cli("thread", DOC, tid)["thread"]["messages"]
            assert messages[:2] == [opener, sibling]
            edited = messages[2]
            assert all(edited[k] == reply[k] for k in ("id", "author", "created_at"))
            assert edited["body"] == "Corrected" and edited["edited_at"] and edited["edited_by"]
            see("mnn", "Messages 3/3", f"edited {edited['edited_at']} by {edited['edited_by']}")
            if target != DOC:
                see("P", "Local path only")
            see("u", "Undo message edit", mid)
            see("y", "Saved undo")
            assert cli("thread", DOC, tid)["thread"]["messages"] == [opener, sibling, reply]

            before = REVIEW.read_bytes()
            see("md", "Delete comment", opener["id"], "retained")
            see("\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before
            see("md", "Delete comment")
            see("y", "Saved delete", "[deleted]")
            see("mnnd", "Delete reply", mid, "retained")
            see("y", "Saved delete")
            first, second, third = cli("thread", DOC, tid)["thread"]["messages"]
            assert second == sibling
            for withdrawn, original in ((first, opener), (third, reply)):
                assert withdrawn["id"] == original["id"] and withdrawn["deleted"] and not withdrawn["body"]

        # Recovery is by message ID, not the last operation or an old whole-thread snapshot.
        later = cli("reply", DOC, tid, "--body", "New evidence")["thread"]["messages"][-1]
        with terminal(target) as (see, _):
            raw = see("", "New evidence", "[deleted]")
            assert b"Opening question" not in raw
            see("mu", "Undo message deletion", opener["id"])
            see("y", "Saved undo", "Opening question")
            restored = [opener, sibling, third, later]
            assert cli("thread", DOC, tid)["thread"]["messages"] == restored
            see("U", "Remove highlight", tid)
            see("y", "Saved unhighlight", "highlight removed")
            one, two = cli("threads", DOC)["threads"]
            assert one["id"] == tid and one["unhighlighted"] and one["location"]["state"] == "attached"
            assert two == other
            before = REVIEW.read_bytes()
            see("D", "Delete thread", tid, "all 4 messages", "retained")
            see("\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before
            see("D", "Delete thread")
            see("y", "Saved delete-thread")
            assert cli("threads", DOC)["threads"] == [other]

        with terminal(target) as (see, _):
            assert b"Opening question" not in see("", "attached")
            assert b"Opening question" not in see("m", "Thread details", other["id"])
            see("\x1b", "Cancelled")
            assert b"Opening question" not in see("T", "Trash", tid)
            see("u", "Undo thread deletion", tid)
            see("y", "Saved undo", "Opening question", "highlight removed")
        one, two = cli("threads", DOC)["threads"]
        assert one["id"] == tid and one["messages"] == restored and one["unhighlighted"]
        assert two == other

        proposal = cli("suggest", DOC, tid, "--with", "another passage")["suggestion"]
        with terminal(target) as (see, _):
            see("", "Opening question", "highlight removed")
            before = REVIEW.read_bytes()
            see("D", "Decide pending suggestion")
            assert REVIEW.read_bytes() == before
            # Restoring the thread consumed its undo; it cannot expose an older one.
            see("u", "No authorized undo", "doct reattach")
            assert REVIEW.read_bytes() == before

        cli("reattach", target, tid, "--quote", "this passage")
        with terminal(target) as (see, _):
            see("", "Opening question", "attached")
            see("U", "Remove highlight", tid)
            see("y", "Saved unhighlight", "highlight removed")
            unmarked = cli("thread", DOC, tid)["thread"]
            assert unmarked["unhighlighted"] and unmarked["suggestions"] == [proposal]
            see("u", "Undo highlight removal", tid)
            see("y", "Saved undo")
        marked = cli("thread", DOC, tid)["thread"]
        assert not marked.get("unhighlighted") and marked["suggestions"] == [proposal]
    assert DOC.read_bytes() == source


def comparison_view():
    DOC.write_text("Ship the old plan.\n\nKeep this.\n\nSome *text* here.\n")
    guard = cli("round", DOC, "--as", "Jo")["guard"]
    cli("round", DOC, "--as", "Jo", "--mark-reviewed", guard)
    DOC.write_text("Ship the plan.\n\nKeep this.\n\nSome **text** here.\n")
    with terminal(DOC, credentials={"NO_COLOR": "1"}) as (see, _):
        see("", "Ship the plan.", "Document focus")
        frame = see("O", "Comparison · Change 1/2", "removed · not in current source",
                    "- Ship the old plan.", "Change 2/2 · source change", "t raw")
        assert b"\x1b[9mold \x1b[0m" in frame and frame.count(b"\x1b[9m") == 1
        assert b"38;5;" not in frame and b"48;5;" not in frame
        see("n", "Comparison · Change 2/2")
        see("F", "Full current document")
        see("F", "Comparison · Change 2/2")
        see("t", "Some *text* here.", "Some **text** here.")
        see("\r", "Change 2/2 · changed", "O back to comparison")
        see("O", "Comparison · Change 2/2", "Some *text* here.")
        see("\x1b", "Document focus")

        # History and passes are private: neither change invalidates the document view.
        previous = cli("round", DOC, "--as", "Jo")
        history = Path(previous["history_directory"])
        aside = history.rename(history.with_suffix(".aside"))
        see("O", "Baseline: unavailable", "Full current document", "Ship the plan.", "Remaining work")
        see("\x1b", "Document focus")
        aside.rename(history)
        see("O", "Baseline: available", "Comparison · Change 1/2")
        see("\x1b", "Document focus")
        guard = cli("round", DOC, "--as", "Jo")["guard"]
        cli("round", DOC, "--as", "Jo", "--mark-reviewed", guard)
        see("O", "Baseline: available", "No source changes since the pass")
        see("\x1b", "Document focus")
        replacement = DOC.with_suffix(".new")
        replacement.write_text("Publish the plan.\n\nKeep this.\n\nSome **text** here.\n")
        replacement.replace(DOC)
        see("O", "Comparison · Change 1/1", "Publish the plan.")

    # Match the offline comparison: equivalent link text, real prose change.
    DOC.write_text("[1&#46;2&#46;3](hidden)\n\n# Heading\n\n1&#46;2&#46;3\n")
    guard = cli("round", DOC, "--as", "Jo")["guard"]
    cli("round", DOC, "--as", "Jo", "--mark-reviewed", guard)
    DOC.write_text("[1.2.3](hidden)\n\n# Heading\n\n1.9.3\n")
    with terminal(DOC, credentials={"NO_COLOR": "1"}) as (see, _):
        see("", "1.9.3", "Document focus")
        frame = see("O", "Change 1/2 · source change", "rendered position not shown",
                    "1.2.3", "Heading", "Change 2/2 · changed", "- 1.2.3", "~ 1.9.3")
        assert b"\x1b[9m.2.\x1b[0m" in frame and frame.count(b"\x1b[9m") == 1
        see("t", '- bytes 2–13 "&#46;2&#46;"', '+ bytes 2–5 ".2."')
        see("t", "rendered position not shown")
        see("n", "Comparison · Change 2/2")
        see("\r", "Change 2/2 · changed", "O back to comparison")

    # A closing fence has no text cell; the removal still belongs to Go.
    DOC.write_text("```go\nkeep\nold\n```\n```python\nnext\n```\n")
    guard = cli("round", DOC, "--as", "Jo")["guard"]
    cli("round", DOC, "--as", "Jo", "--mark-reviewed", guard)
    DOC.write_text("```go\nkeep\n```\n```python\nnext\n```\n")
    with terminal(DOC) as (see, _):
        see("", "│ next", "Document focus")
        frame = see("O", "Comparison · Change 1/1", "removed · not in current source",
                    "│ keep", "- │ old", "╭─ python", "│ next")
        shown = CSI.sub(b"", frame).decode(errors="replace")
        assert shown.index("│ keep") < shown.index("- │ old") < shown.index("╭─ python"), shown
        see("t", r'- bytes 11–15 "old\n"', '+ bytes 11–11 ""', r'+ line 3 "```\n"')


def evidence_ranges():
    DOC.write_text("[Read](old.pdf).\n\nSee the plan.")
    change = cli("comment", DOC, "--quote", "old.pdf", "--body", "Fix destination")["thread"]
    cli("suggest", DOC, change["id"], "--with", "new.pdf")
    with terminal(DOC, credentials={"NO_COLOR": "1"}) as (see, _):
        see("", "Read.", "Fix destination")
        see("p", "a Accept")
        see("a", "Accept proposal?", "y confirm", barrier=True)
        see("y", "Saved accept", barrier=True)
        see("p", "> applied change", "applied at")
        frame = see(">", "local · raw", "[Read](new.pdf).", "Applied change · bytes [7,14)")
        assert b"\x1b[7;3mnew.pdf\x1b[0m" in frame
        see("<", "local · rendered", "Threads focus 1/1", "Thread is detached")

    question = cli("comment", DOC, "--quote", "See", "--body", "Check the link")["thread"]
    tid = question["id"]
    for start, end in [(7, 16), (9, 9)]:
        current = cli("thread", DOC, tid)
        guard = next(c["guard"] for c in current["thread"]["controls"] if c["id"] == tid)
        cli("address", DOC, tid, "--message", question["messages"][0]["id"], "--body", "Checked",
            "--start", str(start), "--end", str(end), "--revision", current["revision"], "--guard", guard)
    before = REVIEW.read_bytes()
    with terminal(DOC, credentials={"NO_COLOR": "1"}) as (see, _):
        see("", "Read.", "Fix destination")
        see("]", "Check the link")
        see(">n", "Evidence 2/3", "Links bytes [7,16)")
        frame = see("\r", "local · raw", "[Read](new.pdf).", "Linked range · bytes [7,16)")
        assert b"\x1b[7;3mnew.pdf).\x1b[0m" in frame
        see("<", "local · rendered", "Threads focus 2/2")
        see(">p", "Evidence 3/3", "Links bytes [9,9)")
        see("\r", "local · raw", "bytes [9,9)", 'ne"▏"w.pdf)')
        see("<", "local · rendered", "Threads focus 2/2")
    assert REVIEW.read_bytes() == before and DOC.read_text() == "[Read](new.pdf).\n\nSee the plan."


def live_pass():
    DOC.write_text("Keep this version.")
    cli("init", DOC)
    with ExitStack() as sessions:
        server, url = serve(sessions)
        with terminal(url) as (see, _):
            see("", "connected", "Keep this version.")
            raw = see("OKS", "Pass code:", "y confirm")
            code = re.search(rb"Pass code: ([A-Za-z0-9_-]{43})", CSI.sub(b"", raw))[1]
            raw = see("y", "Pass saved encrypted", barrier=True)
            saved = re.search(rb"saved encrypted locally .*?(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ)", CSI.sub(b"", raw))[1]
            see("uF", "Full current document")
            server.terminate()
            assert server.wait(timeout=LIMIT) == 0
            see("", "reconnecting")
            see("RX", "Reconnect before restoring")
        DOC.write_text("Newer version.")
        _, url = serve(sessions)
        with terminal(url, forbidden=(code.decode(),)) as (see, _):
            see("", "connected", "Newer version.")
            see(b"OR" + code + b"\r", "Restore comparison pass?", saved.decode(), "another listener", "y confirm")
            see("y", "Pass: restored", "Change 1/1", barrier=True)
            see("X", "Pass discarded", "Baseline: missing")
    assert not any((Path.home() / ".config/doct/passes").iterdir())


def comparison_draft():
    DOC.write_text("Review this.")
    tid = cli("comment", DOC, "--quote", "this", "--body", "Question")["thread"]["id"]
    before = REVIEW.read_bytes()
    f6 = "\x1b[17~"
    with terminal(DOC) as (see, _):
        see("", "Question")
        see("rUnsent", "Reply: Unsent")
        see(f6, "Comparison", "Baseline: missing", "Remaining work", split_at=3)
        see("w\r", "draft")
        see("My", "Mark reviewed?", "y confirm", "visible discussion records")
        assert cli("round", DOC, "--as", "Jo")["baseline"]["state"] == "missing"
        see("y", "Marked reviewed", barrier=True)
        see(f6, "Reply: Unsent")
        assert REVIEW.read_bytes() == before
        see(" reply\r", "Saved reply")
    assert [m["body"] for m in cli("thread", DOC, tid)["thread"]["messages"]] == ["Question", "Unsent reply"]


def proposals():
    settings = Path(os.environ["XDG_CONFIG_HOME"]) / "doct/settings.json"
    settings.parent.mkdir(parents=True)
    settings.write_text(json.dumps(dict(confirm=False)))
    prefix = "# Notes\r\n\r\nKeep **café**. Remove "
    quote, suffix = "**café**", " here.  \r\nEnd"
    source = (prefix + quote + suffix).encode()
    DOC.write_bytes(source)
    start = len(prefix.encode())
    initial = cli("comment", DOC, "--quote", quote, "--start", str(start), "--body", "Second copy?")
    thread = initial["thread"]
    tid = thread["id"]
    # The other proposal is longer than the viewport and contains terminal controls.
    other = cli("suggest", DOC, tid, "--author", "Sam", "--with",
                "<b>first</b>\n" + UNSAFE + "123456789 " * 140 + "Middle-" * 12
                + "abcde" * 300 + "Last-" * 5)["suggestion"]
    with terminal(DOC, columns=48) as (see, _):
        see("", "Notes")
        before = REVIEW.read_bytes()
        see("+", "Replacement:")
        see("\r", "y propose deletion")
        assert REVIEW.read_bytes() == before, "empty input published a deletion"
        see("y", "Saved suggest")
        first, deletion = cli("thread", DOC, tid)["thread"]["suggestions"]
        assert first == other and deletion["replacement"] == "" and deletion["status"] == "pending"
        assert deletion["anchor"]["start"] == start and deletion["anchor"]["quote"] == quote
        assert deletion["anchor"]["revision"] == initial["revision"]
        before = REVIEW.read_bytes()
        see("p", "Proposal 1/2", other["id"], "Sam", "Space next page", '<b>first</b>\\n')
        see("G", "Last-")
        # Jumping over unseen pages is not inspecting the full change.
        see("a", "Read the entire diff first")
        see(" ", "Middle-")
        see(" ", "Last-", "a Accept")
        see("\x1b", "Cancelled")
        assert REVIEW.read_bytes() == before and DOC.read_bytes() == source

        see("pn", "Proposal 2/2", tid, deletion["id"], f"bytes [{start},{start+len(quote.encode())})",
            r'- "**caf\u00e9**"', '+ "" (deletion)', "a Accept")
        see("a", "Accept proposal?", "y confirm")
        see("\x1b[200~y\x1b[201~\x1b", "Cancelled")
        assert REVIEW.read_bytes() == before and DOC.read_bytes() == source
        see("pn", deletion["id"], "a Accept")
        see("a", "Accept proposal?", "y confirm")
        see("y", "Saved accept")

    expected = (prefix + suffix).encode()
    assert read_source(DOC) == DOC.read_bytes() == expected
    saved = cli("thread", DOC, tid)["thread"]
    revision = "sha256:" + hashlib.sha256(expected).hexdigest()
    assert saved["suggestions"] == [other, dict(deletion, status="accepted", applied_revision=revision)]
    assert saved["messages"] == thread["messages"] and saved["status"] == "open"


def proposal_frames():
    source = b"Review this."
    DOC.write_bytes(source)
    tid = cli("highlight", DOC, "--quote", "this")["thread"]["id"]
    proposal = cli("suggest", DOC, tid, "--with", "hidden replacement")["suggestion"]
    before = REVIEW.read_bytes()
    with terminal(DOC, columns=100, rows=11) as (see, _):
        see("", "Review this.", "Tab threads")
        see("\t", "Threads focus", "p Proposals: 1")
        # Seven rows fit; only the added text is below the fold.
        first = see("p", proposal["id"], '- "this"', "Space next page")
        assert b"hidden replacement" not in first

        # Down and a arrive together. Wait for either the action hint or a
        # premature Accept prompt, then send y in its own read. Esc returns
        # to the document, giving us an output boundary even when y is inert.
        attempt = see("\x1b[Ba", "Accept")
        back = see("y\x1b", "q quit", split_at=1)
        assert DOC.read_bytes() == source and REVIEW.read_bytes() == before
        assert cli("thread", DOC, tid)["thread"]["suggestions"] == [proposal]
        assert b"Accept proposal?" not in attempt + back

        see("p", proposal["id"], '- "this"', "Space next page")
        see("\x1b[B", '+ "hidden replacement"', "a Accept")
        see("a", "Accept proposal?", "y confirm")
        assert DOC.read_bytes() == source and REVIEW.read_bytes() == before
        see("y", "Saved accept")
    expected = b"Review hidden replacement."
    assert DOC.read_bytes() == expected
    revision = "sha256:" + hashlib.sha256(expected).hexdigest()
    assert cli("thread", DOC, tid)["thread"]["suggestions"] == [
        dict(proposal, status="accepted", applied_revision=revision)]


def decision_races():
    source = b"Same and Same.\r\nEnd"
    DOC.write_bytes(source)
    tid = cli("comment", DOC, "--quote", "Same", "--start", "9", "--body", "Repeated")["thread"]["id"]
    old = cli("suggest", DOC, tid, "--with", "Different")["suggestion"]

    def stale(see):
        before = REVIEW.read_bytes(), DOC.read_bytes()
        see("", "Action stale")
        see("y\x1b", "Cancelled")
        assert (REVIEW.read_bytes(), DOC.read_bytes()) == before, "stale confirmation wrote files"

    with terminal(DOC) as (see, _):
        see("", "Repeated")
        see("p", old["id"], "bytes [9,13)", "a Accept")
        see("a", "Accept proposal?")
        cli("reattach", DOC, tid, "--quote", "Same", "--start", "0")
        stale(see)
        see("p", old["id"], "stale: moved", "bytes [9,13)", "r Reject")
        see("a", "Cannot accept stale")
        see("r", "Reject proposal?")
        cli("reject", DOC, old["id"])
        stale(see)

    fresh = cli("suggest", DOC, tid, "--with", "First")["suggestion"]
    edited = source + b"\r\nHuman edit"
    with terminal(DOC) as (see, _):
        see("", "Repeated")
        see("pn", fresh["id"], "bytes [0,4)", "a Accept")
        see("a", "Accept proposal?")
        DOC.write_bytes(edited)
        stale(see)
        see("pn", fresh["id"], "stale: unplaced", "r Reject")
        see("r", "Reject proposal?", "y confirm")
        see("y", "Saved reject")
    saved = cli("thread", DOC, tid)["thread"]
    assert saved["suggestions"] == [dict(old, status="rejected"), dict(fresh, status="rejected")]
    assert DOC.read_bytes() == edited


def collaboration():
    source = "First topic. Other topic."
    DOC.write_text(source)
    cli("comment", DOC, "--quote", "First", "--body", "Unrelated")
    tid = cli("comment", DOC, "--quote", "Other", "--author", "Sam",
              "--body", "Check @Jo, please")["thread"]["id"]
    with ExitStack() as sessions:
        _, url = serve(sessions)
        with terminal(url, columns=54) as (see, _):
            see("", "connected", source)
            see("\t", "Threads focus", "Unrelated")
            see("i", "Inbox 1/1", "mention", tid)
            see("\r", "Threads focus 2/2", "Check @Jo")
            see("=Jo\r", "Saved assign", "Assigned to Jo")
            see("I", "Notifications", "assignment", tid)
            see("n", "mention")
            see("\x1b", "Cancelled")
            see("", "Check @Jo", resize=(32, 140))
            see("-", "Saved unassign")
            assert not cli("thread", DOC, tid)["thread"].get("assignee")
            see("QJo\r", "Question:")
            see("Which tests?\r", "Saved request")
            thread = cli("reply", DOC, tid, "--body", "Approved")["thread"]
            _, request, reply = thread["messages"]
            assert request["request"]["to"] == "Jo" and "response" not in reply
            see("", "Approved")
            see("QJo\r", "Question:")
            see("Which checks?\r", "Saved request")
            second = cli("thread", DOC, tid)["thread"]["messages"][-1]
            see("Inn", "Notifications 3/3", second["id"], "Which checks?")
            see("\r", "Threads focus 2/2")
            cli("comment", DOC, "--quote", "First topic.", "--body", "Another discussion")
            see("", "Threads focus 2/3")
            see("m", "Messages 4/4", second["id"], "a Approve")
            see("aChecks passed\r", "Saved approve")
            approval = cli("thread", DOC, tid)["thread"]["messages"][-1]
            assert approval["response"] == {"request_id": second["id"], "outcome": "approve"}
            see("S", "Summary 1/2", "outstanding", request["id"])
            see("\r", "Threads focus 2/3")
            see("m", "Request to Jo", "c Complete", request["id"])
            see("c", "Complete:")
            see("Unit tests passed\r", "Saved complete")
            see("+Better\r", "Saved suggest")
            saved = cli("thread", DOC, tid)["thread"]
            evidence = saved["messages"][-1]
            assert evidence["response"] == {"request_id": request["id"], "outcome": "complete"}
            assert evidence["body"] == "Unit tests passed" and saved["status"] == "open"
            proposal, = saved["suggestions"]
            see("S", "complete", request["id"], evidence["id"])
            see("n", "approve", second["id"], approval["id"])
            see("n", "pending", proposal["id"])
            see("\r", "Proposal 1/1", "local editor", '- "Other"', '+ "Better"', "r Reject")
            before = REVIEW.read_bytes()
            see("a", "Not permitted")
            see("y\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before and DOC.read_text() == source

            see("p", proposal["id"], "r Reject")
            see("r", "Reject proposal?", "y confirm")
            cli("reply", DOC, tid, "--author", "Sam", "--body", "Wait")
            before = REVIEW.read_bytes()
            see("", "Action stale")
            see("y\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before, "rejected on a changed discussion"
            see("p", proposal["id"], "r Reject")
            see("r", "Reject proposal?")
            see("y", "Saved reject")
        assert read_source(url) == DOC.read_bytes() == source.encode()
        final = cli("thread", DOC, tid)["thread"]
        assert final["suggestions"] == [dict(proposal, status="rejected")]
        assert final["messages"][:-1] == saved["messages"] and final["messages"][-1]["body"] == "Wait"


def compact_request():
    long_handle = "Mira.QA-" + "".join(f"team-{i:02}-" for i in range(20)) + "west"
    for columns, rows, handle in (
        (90, 24, "Mira.QA-2"),
        (52, 16, "Mira.QA-" + "team-" * 6 + "west"),
        (52, 16, long_handle),
    ):
        doc = Path(f"request-{columns}-{len(handle)}.md")
        doc.write_text("Unrelated topic. Review passage.")
        other = cli("comment", doc, "--quote", "Unrelated", "--body", "Other discussion")["thread"]
        thread = cli("comment", doc, "--quote", "Review passage", "--body", "Review opening")["thread"]
        reply = "```\n" + "".join(f"Context line {i:02}\n" for i in range(40)) + "Last prior reply\n```"
        thread = cli("reply", doc, thread["id"], "--body", reply)["thread"]
        sidecar = Path(f"{doc}.doct.json")
        before = sidecar.read_bytes()
        question = "Which checks passed?"
        with terminal(doc, columns=columns, rows=rows) as (see, _):
            see("", "Review passage.")
            see("]", "Threads focus 2/2", "Review opening")
            see("G", "Last prior reply")
            see("Q", "Enter continue", "Request to:")
            see("mira\r", "Enter send to mira", "Question:")
            see("Do not send", "Question: Do not send▏")
            see("\x1b", "Cancelled", "q quit")
            see("k", "Context line 39")  # Still at the end, not the opening.
            assert sidecar.read_bytes() == before, "cancel published a request"

            see("Q", "Enter continue", "Request to:")
            controls = ("Enter send", "Esc cancel", "Ctrl+J newline", "PgUp/PgDn draft")
            send_question = handle + "\r" + question
            if handle != long_handle:
                frame = see(send_question, *controls, "to " + handle, "Question: " + question + "▏")
                rendered = CSI.sub(b"", frame).decode()
                assert rendered.index("Enter send") < rendered.index("to " + handle) < rendered.index("PgUp/PgDn draft")
            else:
                caret = "Question: " + question[:-1] + "▏" + question[-1]
                frame = see(send_question + "\x1b[D", *controls, "Ctrl+T recipient", caret)
                rendered = CSI.sub(b"", frame).decode()
                abbreviated = re.search(r"to ([A-Za-z0-9.-]+)…", rendered)
                assert abbreviated and handle.startswith(abbreviated[1]) and abbreviated[1] != handle, rendered
                assert rendered.index("Enter send") < abbreviated.start() < rendered.index("Ctrl+T recipient")
                assert sidecar.read_bytes() == before, "composing published a request"

                def inspect(keys, start, *, width=columns, resize=None, opening=False):
                    end = start + width
                    controls = ("Request recipient", "Esc close", "Left/Right", "Home/End", "PgUp/PgDn")
                    see(keys, *(controls if opening or resize else ()),
                        f"{start + 1}-{end} of {len(handle)}", handle[start:end], resize=resize)

                inspect("\x14", 0, opening=True)
                inspect("\rx\x1b[C", 1)  # Enter must not send; printable input must not alter the draft.
                assert sidecar.read_bytes() == before, "inspection published a request"
                inspect("\x1b[D", 0)
                inspect("\x1b[6~", columns)
                inspect("\x1b[6~", 2 * columns)
                inspect("\x1b[F", len(handle) - columns)
                inspect("", len(handle) - 90, width=90, resize=(24, 90))
                inspect("\x1b[H", 0, width=90)
                inspect("", 0, resize=(rows, columns))
                see("", "Request recipient", "←/→ move", "Esc close", handle[:20], resize=(14, 20))
                see("\x1b[C", f"2-21 of {len(handle)}", handle[1:21])
                see("\x1b[F", f"{len(handle) - 19}-{len(handle)} of {len(handle)}", handle[-20:])
                inspect("", len(handle) - columns, resize=(rows, columns))
                see("\x1b", *controls, "Ctrl+T recipient", caret)
                question = question[:-1] + ", exactly?"
                see(", exactly", "Question: " + question[:-1] + "▏" + question[-1])
                assert sidecar.read_bytes() == before, "returning to the composer published a request"
            see("\r", "Saved request")
        messages = cli("thread", doc, thread["id"])["thread"]["messages"]
        assert messages[:-1] == thread["messages"]
        assert messages[-1]["request"]["to"] == handle and messages[-1]["body"] == question
        assert cli("thread", doc, other["id"])["thread"]["messages"] == other["messages"]


def approval_target():
    # On a highlight both messages can be answered, including the first.
    DOC.write_text("Review this.")
    tid = cli("highlight", DOC, "--quote", "this")["thread"]["id"]
    for question in ("Who tested?", "Which checks?"):
        cli("request", DOC, tid, "--author", "Sam", "--to", "Jo", "--body", question)
    first, second = cli("thread", DOC, tid)["thread"]["messages"]
    reopen = SCENARIO == "reopen_approval"
    with ExitStack() as sessions:
        if reopen:
            cli("resolve", DOC, tid)
            target = DOC
        else:
            _, target = serve(sessions)
        with terminal(target) as (see, _):
            see("", "resolved" if reopen else "connected", "Which checks?")
            see("Sn", "Summary 2/2", "resolved" if reopen else "outstanding", second["id"])
            see("\r", "Threads focus 1/1")
            if reopen:
                see("x", "Saved reopen")
            else:
                see("s", "Status: open", "1 matches")
            see("maChecks passed\r", "Saved approve")
    saved = cli("thread", DOC, tid)["thread"]
    assert saved["status"] == "open" and saved["messages"][:-1] == [first, second]
    approval = saved["messages"][-1]
    assert approval["author"] == "Jo" and approval["body"] == "Checks passed", approval
    assert approval["response"] == {"request_id": second["id"], "outcome": "approve"}, saved


def denied_suggestion():
    DOC.write_text("Review this.")
    tid = cli("highlight", DOC, "--quote", "this")["thread"]["id"]
    cli("assign", DOC, tid, "--to", "Jo")
    with ExitStack() as sessions:
        _, url = serve(sessions)
        with terminal(url) as (see, _):
            see("", "connected", "Assigned to Jo")
            inspect_thread(see, tid)
            cli("resolve", url, tid)
            see("", "resolved · attached")
            before = REVIEW.read_bytes()
            # One write: the bullet is replacement text, not the unassign key.
            see("+- item", "Requires an open, attached thread")
            saved = cli("thread", url, tid)["thread"]
            assert saved["id"] == tid and saved["status"] == "resolved" and saved.get("assignee") == "Jo", saved
            assert REVIEW.read_bytes() == before and DOC.read_text() == "Review this."
            see("-", "Saved unassign")
        saved = cli("thread", DOC, tid)["thread"]
        assert saved["status"] == "resolved" and not saved.get("assignee"), saved


def denied_request():
    source = b"Review this."
    DOC.write_bytes(source)
    tid = cli("highlight", DOC, "--quote", "this")["thread"]["id"]
    cli("assign", DOC, tid, "--to", "Jo")
    cli("resolve", DOC, tid)
    before = REVIEW.read_bytes()
    with terminal(DOC) as (see, _):
        see("", "resolved · attached", "Assigned to Jo")
        inspect_thread(see, tid)
        # The recipient, Enter and entire question are in the refused Q read.
        see("QJo\r- item\r", "Requires an open, attached thread")
        saved = cli("thread", DOC, tid)["thread"]
        assert saved["status"] == "resolved" and saved.get("assignee") == "Jo", saved
        assert REVIEW.read_bytes() == before and DOC.read_bytes() == source
        see("-", "Saved unassign")
    saved = cli("thread", DOC, tid)["thread"]
    assert saved["status"] == "resolved" and not saved.get("assignee"), saved


def peer(op, tid, mid, *args):
    thread = cli("thread", DOC, tid)["thread"]
    control = next(c for c in thread["controls"] if c["id"] == mid)
    if op == "undo":
        args = ("--undo", control["undo"])
    cli(op, DOC, mid, "--guard", control["guard"], *args)


def stale():
    DOC.write_text("Same revision.")
    thread = cli("comment", DOC, "--quote", "Same", "--body", "Original")["thread"]
    tid, mid = thread["id"], thread["messages"][0]["id"]
    with ExitStack() as sessions:
        server, url = serve(sessions)
        with terminal(url) as (see, _):
            see("", "Original")
            see("mE", "Edit: Original")
            see("\x15My correction", "Edit: My correction")
            peer("edit", tid, mid, "--body", "Peer correction" + UNSAFE)
            before = REVIEW.read_bytes()
            see("", "Peer correction", "Draft stale")
            see("\r!", "My correction!")
            see("\x1b", "Draft kept")
            see("mE", "Edit: My correction!")
            see("\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before, "stale edit replaced peer correction"

            see("D", "Delete thread")
            cli("reply", DOC, tid, "--body", "Intervening reply")
            before = REVIEW.read_bytes()
            see("", "Action stale")
            see("y\x1b", "Cancelled")
            assert REVIEW.read_bytes() == before, "confirmed deletion on a newer thread"

            server.terminate()
            assert server.wait(timeout=LIMIT) == 0
            see("", "reconnecting")
            peer("delete", tid, mid)
            _, restarted = serve(sessions, url.removeprefix("http://"))
            assert restarted == url
            raw = see("", "connected", "[deleted]")
            assert b"Peer correction" not in raw
            peer("undo", tid, mid)
            see("", "Peer correction")
    assert DOC.read_text() == "Same revision."


def purge():
    DOC.write_text("Review this.")
    tid = cli("comment", DOC, "--quote", "Review", "--body", "prior-secret")["thread"]["id"]
    thread = cli("reply", DOC, tid, "--body", "withdrawn-secret")["thread"]
    mid, rid = (m["id"] for m in thread["messages"])
    peer("edit", tid, mid, "--body", "current-version")
    peer("delete", tid, rid)
    other = cli("comment", DOC, "--quote", "this", "--body", "unrelated-secret")["thread"]
    peer("delete", other["id"], other["messages"][0]["id"])
    before = REVIEW.read_bytes()
    assert b"prior-secret" in before and b"withdrawn-secret" in before
    warning = ("Irreversible purge", "undo", "Git", "branches", "backups", "archives", "exports", "copies")
    with terminal(DOC) as (see, _):
        raw = see("", "current-version", "[deleted]")
        raw += see("mnP", rid, *warning)
        assert b"withdrawn-secret" not in raw and b"prior-secret" not in raw
        see("y\x1b", "Cancelled")  # Ordinary deletion's confirmation must not purge.
        assert REVIEW.read_bytes() == before

        see("mnP", rid, *warning)
        peer("undo", tid, rid)
        before = REVIEW.read_bytes()
        see("", "Action stale")
        see("Y\x1b", "Cancelled")
        assert REVIEW.read_bytes() == before
        see("mnd", "Delete reply")
        see("y", "Saved delete")
        see("mP", mid, *warning)
        see("Y", "Saved purge")
        data = REVIEW.read_bytes()
        assert b"prior-secret" not in data and b"current-version" in data and b"withdrawn-secret" in data
        see("mnP", rid, *warning)
        see("Y", "Saved purge")
        assert b"withdrawn-secret" not in REVIEW.read_bytes()
        see("mnu", "No authorized undo")
        see("\x1b", "Cancelled")

        see("D", "Delete thread")
        see("y", "Saved delete-thread")
        raw = see("TP", tid, *warning)
        assert b"current-version" not in raw
        see("Y", "Saved purge")
    data = REVIEW.read_bytes()
    assert b"current-version" not in data and b"unrelated-secret" in data
    with terminal(DOC) as (see, _):
        see("", "[deleted]")
        see("T", "Trash empty")
        see("mu", "Undo message deletion")
        see("y", "Saved undo", "unrelated-secret")
    assert DOC.read_text() == "Review this."


def navigate():
    source = ("# Repeat\n\nFirst needle.\n\n" + "More.\n\n" * 40
              + "Approaching second.\n\n# Repeat\n\nSecond needle.")
    DOC.write_text(source)
    with terminal(DOC, columns=52) as (see, _):
        see("", "First needle.")
        see("?", "command palette")
        see("\x1b", "Document")
        see("o", "Outline 1/2", "Repeat")
        see("j", "Outline 2/2")
        see("\r", "Approaching second.")
        see(":", "Commands:")
        # Even a pasted Enter cannot dispatch a palette command.
        see("\x1b[200~qvHDy\r\x1b[201~", "Commands: qvHDy", split_at=2)
        see("\x15search", "Commands: search", "Search")
        see("\r", "Search:")
        see("NEEDLE\r", "Match 1/2", "First needle.")
        see("n", "Match 2/2", "Second needle.")
        see("N", "Match 1/2", "First needle.")
        see("/\x15missing\r", "No matches")
        see(":", "Commands:")
        see("\x1b", "Document", "First needle.")
    assert DOC.read_text() == source and not REVIEW.exists()


def filters():
    DOC.write_text("Needs tests: wrong person, other team, finished, unrelated, intended.")
    for quote, author, assignee in [
            ("wrong person", "Kai", "Pat"), ("other team", "Jo", "Sam"),
            ("finished", "Jo", "Pat"), ("unrelated", "Jo", "Pat"), ("intended", "Jo", "Pat")]:
        thread = cli("comment", DOC, "--quote", quote, "--author", "Mira", "--body", "Question")["thread"]
        tid = thread["id"]
        body = "Different topic" if quote == "unrelated" else f"Needs tests for {quote}"
        cli("reply", DOC, tid, "--author", author, "--body", body)
        cli("assign", DOC, tid, "--to", assignee)
        if quote == "finished":
            cli("resolve", DOC, tid)

    def find(see, *markers):
        see("", "connected", "Question")
        see("aPat\rs", "Status: open", "3 matches")
        see("fJo\rw", "Unread: on")
        see("/", "Search:")
        see("needs tests\r", *markers)

    before = REVIEW.read_bytes()
    with ExitStack() as sessions:
        _, url = serve(sessions)
        with terminal(url) as (see, _):
            find(see, "Match 1/1", "Needs tests for intended")
            inspect_thread(see, tid)
            see("z", "No unread")
            assert REVIEW.read_bytes() == before
            cli("reply", url, tid, "--author", "Mira", "--body", "Fresh evidence")
            see("", "Fresh evidence")
            # Neither the event nor changing layout acknowledges the reply.
            before = REVIEW.read_bytes()
            see("\x0c", "Focus")
            see("\x0c", "Reader")
            see("\x0c", "Review", "Fresh evidence")
            see("z", "Unread", "attached")
            inspect_thread(see, tid)
            see("z", "No unread")
        with terminal(url) as (see, _):
            find(see, "No matches")
        with terminal(url, home="second-profile") as (see, _):
            find(see, "Match 1/1", "Fresh evidence")
            inspect_thread(see, tid)
    assert REVIEW.read_bytes() == before, "personal read state changed the discussion"


def detached():
    source = "Start here.\n\nOriginal anchor.\n\n" + "More.\n\n" * 44 + "Stray anchor.\n\nBottom."
    DOC.write_text(source)
    first = cli("comment", DOC, "--quote", "Start", "--body", "Follow first")["thread"]["id"]
    tid = cli("comment", DOC, "--quote", "anchor", "--start", str(source.index("anchor")),
              "--body", "Follow selected")["thread"]["id"]
    other = cli("comment", DOC, "--quote", "Bottom", "--body", "Neighbor")["thread"]["id"]
    with terminal(DOC, quit_draft=True) as (see, _):
        see("", "Follow first")
        see("/follow\r", "Match 1/2")
        see("n", "Match 2/2", "Follow selected")
        inspect_thread(see, tid)
        peer("delete-thread", first, first)
        see("", "Threads focus 1/2")
        DOC.write_text(source.replace("Original anchor.", "Edited."))
        see("", "detached")
        see("m", tid, "Follow selected")
        see("\x1b", "Cancelled")
        see("\tG", "Bottom.")
        see("g", "Start here.")
        see("n", "Match 1/1", "detached")
        see("?", "Keyboard help")
        # The remaining copy far below the cursor isn't relocation evidence.
        see("\x1b", "Document 1/", "Follow selected", "Start here.")
        inspect_thread(see, tid)
        see("rStay here", "Reply: Stay here")
        peer("delete-thread", tid, tid)
        see("", "Draft stale")
        before = REVIEW.read_bytes()
        see("\r!", "Stay here!")
        see("\x1b", "Draft kept")
        see("q", "Unsaved draft text will be lost.", " to discard")
    assert REVIEW.read_bytes() == before
    remaining, = cli("threads", DOC)["threads"]
    assert remaining["id"] == other and len(remaining["messages"]) == 1


def narrow():
    DOC.write_text("Exact passage.")
    tid = cli("comment", DOC, "--quote", "Exact", "--body", "A long discussion. " * 60)["thread"]["id"]
    cli("reply", DOC, tid, "--body", "Last answer")
    with terminal(DOC) as (see, _):
        see("", "Exact passage.")
        see("\t", "Threads focus")
        see("", "attached", "Threads focus", resize=(8, 34))
        inspect_thread(see, tid)
        see("G", "Last answer")
        see("rCancel", "Reply: Cancel", "Esc cancel")
        see("", "Reply: Cancel", "Enter send", "Ctrl+J newline", "Esc cancel", resize=(8, 24))
        see("\t", "Document focus", "Exact passage.")
        see("\t", "Last answer")
        see("\x1b", "Cancelled")
        see("rq:/nD", "Reply: q:/nD", "Enter send")
        raw = see("", "Threads focus", "Reply: q:/nD", resize=(12, 42))
        assert b"Exact passage." not in CSI.sub(b"", raw), "collapsed Review showed both panes"
        cli("reply", DOC, tid, "--author", "Peer", "--body", "Just arrived")
        see("", "Just arrived")
        see("\x1b[H", "attached")
        see("\x1b[F", "Just arrived")
        see("!", "Reply: q:/nD!")
        see("\r", "Saved reply", "q:/nD!")
        see("\t", "Document focus")
    messages = cli("thread", DOC, tid)["thread"]["messages"]
    assert [m["body"] for m in messages[1:]] == ["Last answer", "Just arrived", "q:/nD!"]


def rich_document():
    url = os.environ["TEST_ORIGIN"]
    source, before = DOC.read_bytes(), REVIEW.read_bytes()
    markers = ("Sequence diagram · t source", "Allocate", "Ready",
               "Sequence diagram · source", "sequenceDiagram", "A->>B: Café",
               "[Image] Search panel", "Mermaid · source", "unknownDiagram", "A -->",
               "untrusted title", "╭─ go", "fmt.Println", "End of design.")
    with terminal(url, columns=128, rows=44, forbidden=(UNSAFE,)) as (see, _):
        rendered = CSI.sub(b"", see("", "Storage design", "Preview: unavailable over URL", *markers))
        assert b"mock.png" not in rendered and b"A->>B: Allocate" not in rendered
        see("t", "raw", "~~~mermaid", "A->>B: Allocate", "![Search panel](mock.png)", "```go")
        see("t", "rendered", "Sequence diagram · t source", "Allocate")
    assert REVIEW.read_bytes() == before

    cases = [("one database per worker", "Why per worker?"),
             ("retry after timeout", "How long?")]
    with terminal(DOC, columns=52, rows=44, forbidden=(UNSAFE,)) as (see, _):
        initial = CSI.sub(b"", see("", *markers))
        for quote, body in cases:
            # Only the second copy crosses a wrap. Move down to its end
            # without counting generated continuation rails as characters.
            assert (quote + "; ").encode() in initial and (quote + "; " + quote).encode() not in initial, initial
            see("/" + quote + "\r", "Match 1/2")
            start = source.rindex(quote.encode())
            see("n", "Match 2/2", f"bytes [{start},{start + len(quote)})")
            suffix = '")' if quote == cases[-1][0] else ""
            see("Cvj$" + "h" * len(suffix), "Selection")
            if quote == cases[-1][0]:
                see("", "Selection", "Threads", quote + "; " + quote, resize=(32, 150))
            see("c" + body + "\r", "Saved comment")

    assert read_source(url) == source == DOC.read_bytes()
    for target in (DOC, url):
        threads = cli("threads", target)["threads"]
        assert len(threads) == len(cases), threads
        for thread, (quote, body) in zip(threads, cases):
            start = source.rindex(quote.encode())
            exact_text(thread, quote, start)
            message, = thread["messages"]
            assert message["body"] == body, thread


def exact_text(thread, quote, start):
    assert "target" not in thread, thread
    assert (thread["anchor"]["quote"], thread["anchor"]["start"]) == (quote, start), thread
    assert thread["location"] == dict(state="attached", start=start, end=start + len(quote.encode())), thread


def structure():
    doc = Path("Operator " + "workflow " * 16 + "notes.md")
    source = ("# Café\r\n\r\n## Claim #42\r\n\r\n> Follow the [runbook](guide.md).\r\n\r\n"
              "- Claim\r\n  - Verify\r\n\r\n| Signal | Next action | Actor |\r\n"
              "| --- | --- | --- |\r\n| Retry |   | Queue |\r\n| Finish | Save | Worker |\r\n").encode()
    doc.write_bytes(source)
    with terminal(doc, columns=128, rows=44, credentials={"NO_COLOR": "1"}) as (see, _):
        initial = see("", "local · rendered", "Review", "Document focus", "No threads yet",
                      "Café", "Claim #42", "Follow the runbook.", "Verify", "Next action", "Worker")
        assert b"38;5;" not in initial and b"48;5;" not in initial
        text = CSI.sub(b"", initial)
        assert all(hidden not in text for hidden in (b"# Caf", b"## Claim", b"guide.md", b"| --- |"))
        narrow = see("", "Review", "Document focus", "local", "Tab threads", "Claim #42", resize=(24, 80))
        assert b"No threads yet" not in CSI.sub(b"", narrow)
        discussion = see("\t", "Threads focus", "No threads yet", "Tab document")
        assert b"Claim #42" not in CSI.sub(b"", discussion)
        see("\x0c", "Focus", "Threads focus")
        see("\x0c", "Reader", "Document focus", "Claim #42")
        see("\x0c", "Review", "Document focus")
        see("?", "Keyboard help", "Ctrl+L", "Tab")
        see("\x1b", "Document focus")
        see("t", "local · raw", "# Café", "## Claim #42", "[runbook](guide.md)")
        see("t", "local · rendered", "Claim #42", "Follow the runbook.")
        see("oj", "Outline 2/2", "Claim #42")
        see("\r", "Claim #42")
        see("v$H", "Saved highlight")
        see("\t", "Threads focus", "attached", "Claim #42", "Highlight by")
        see("\t", "Document focus")
        see("/Retry\r", "Match 1/1")
        see("Cv$", "Selection")
        see("", "Selection", "Columns", "Row 1", "Queue", resize=(44, 18))
        see("", "Selection", "Signal", "Next action", "Actor", "Retry", "Queue", resize=(44, 128))
        see("cMissing step?\r", "Saved comment", "Missing step?")
    heading, row = cli("threads", doc)["threads"]
    exact_text(heading, "Claim #42", source.index(b"Claim #42"))
    assert not heading["messages"]
    exact_text(row, "Retry |   | Queue", source.index(b"Retry"))
    assert [m["body"] for m in row["messages"]] == ["Missing step?"]
    assert doc.read_bytes() == source


def guard():
    source = DOC.read_bytes()
    quote = "return false"
    first, second = source.index(quote.encode()), source.rindex(quote.encode())
    with terminal(DOC, columns=80, rows=24) as (see, _):
        see("", "Recover a stalled job")
        see("/Discard its result\r", "Match 1/1", "Discard its result", "Queue")
        see("", "Signal", "Next action", "Who acts?", "Discard its result", resize=(44, 128))
        see("C/return false\r", f"Match 1/2 · bytes [{first},{first + len(quote)})", "╭─ go")
        see("n", f"Match 2/2 · bytes [{second},{second + len(quote)})", 'if current == ""')
        see("Cv" + "l" * (len(quote) - 1), "Selection")
        see("", "Selection", "╭─ go", "        return false", resize=(24, 80))
        see("", "Selection", "╭─ go", "        return false", "No threads yet", resize=(44, 128))
        see("cMissing token?\r", "Saved comment", "Missing token?", "open · attached")
        selected, = cli("threads", DOC)["threads"]
        exact_text(selected, quote, second)
        cli("comment", DOC, "--quote", quote, "--start", str(first), "--body", "Expired?")
        see("", "[1] Threads 1/2")
        see("[", "Expired?", "[2] Threads 2/2", "return false")
        see("]", "Missing token?", "[1] Threads 1/2", "return false")
        before = REVIEW.read_bytes()
        see("rYes.\x1b[D", "Draft", "Reply: Yes▏.")
        see("\t", "Threads focus")
        see("\x0c", "Focus", "Missing token?")
        see("", "Focus", "Threads focus", "Yes▏.", resize=(24, 80))
        see("\x0c", "Reader", "Document focus", "return false")
        see("\x0c", "Review", "Document focus")
        assert REVIEW.read_bytes() == before
        see(" indeed\r", "Saved reply")
    saved, other = cli("threads", DOC)["threads"]
    exact_text(saved, quote, second)
    exact_text(other, quote, first)
    assert saved["id"] == selected["id"]
    assert [m["body"] for m in saved["messages"]] == ["Missing token?", "Yes indeed."]
    assert [m["body"] for m in other["messages"]] == ["Expired?"]


def reading():
    phrase = "one database per worker"
    line = f"Café {phrase}; {phrase}."
    source = (line + "\n\n# Storage\n\n## Costs\n\n| Unit | Count |\n| --- | --- |\n| DB | 2 |\n\n"
              "```\n  connect()\n```\n\n" + "More detail.\n\n" * 40 + "Closing question.")
    DOC.write_bytes(source.encode())
    with terminal(DOC, columns=44, rows=18) as (see, _):
        initial = see("", "Review", f"Café {phrase}; one", "worker.", "Storage")
        assert DARK in initial
        # Only the second copy should cross a screen row. Navigate by visible
        # graphemes, not bytes or rendered row coordinates, and select backwards.
        assert line.encode() not in CSI.sub(b"", initial)
        see("l" * (len(line) - 2) + "v" + "h" * (len(phrase) - 1), "Selection")
        see("", line, "Threads", "Selection", resize=(32, 150))
        see(":density", "* Density: automatic")
        see(": comfortable\r", "Selection", "Density: comfortable")
        see(":theme", "* Theme: dark")
        assert LIGHT in see(": light\r", "Selection", "Theme: light")
        see(":theme", "* Theme: light")
        assert DARK in see(": dark\r", "Selection", "Theme: dark")
        see(":density", "* Density: comfortable")
        see(": compact\r", "Selection", "Density: compact")
        see(":theme", "* Theme: dark")
        plain = see(": system\r", "Selection", "Theme: system")
        assert b"\x1b[7m" in plain and b"\x1b[7;1;4m" in plain
        see(":view: reader", "View: Reader")
        see("\r", "Reader", "Selection")
        see("\x0c", "Review", "Threads")
        assert not REVIEW.exists(), "reading controls initialized a review"
        see("cWho coordinates writes?\r", "Saved comment", "Who coordinates writes?")
        thread, = cli("threads", DOC)["threads"]
        assert thread["anchor"]["quote"] == phrase, thread
        assert thread["location"] == {"state": "attached", "start": 31, "end": 54}, thread
        opener, = thread["messages"]

        # Follow the first mark from a different discussion at the other end.
        see("G0v$H", "Saved highlight", "Closing question.")
        followed = see("[", "[1] " + line, "[1] Threads 1/2", "Who coordinates writes?", "Jo · ", "UTC")
        assert all(value.encode() not in CSI.sub(b"", followed) for value in (thread["id"], opener["id"]))
        see("m", "Messages 1/1", thread["id"], opener["id"])
        see("\x1b", "Cancelled")
        before = REVIEW.read_bytes()
        see("rOK.\x0aGo.\x1b[D", "Draft", "Reply: OK.", "Go▏.")
        see("\x10", "OK▏.")
        see("\x0e", "Go▏.")
        see("\x0c", "Focus", "Threads focus")
        see("\x0c", "Reader", line)
        see("\x0c", "Review", "Who coordinates writes?")
        collapsed = see("", "Document focus", "Go▏.", resize=(14, 48))
        assert b"Who coordinates writes?" not in CSI.sub(b"", collapsed)
        see("\t", "Threads focus", "Who coordinates writes?")
        see("\t", "Document focus", "Café")
        see("\t", "Threads focus", "Who coordinates writes?")
        assert REVIEW.read_bytes() == before, "newline or pane change submitted a draft"
        cli("reply", DOC, thread["id"], "--author", "Mira", "--body", "I can help")
        see("", "I can help")
        see("", line, "↳ Mira · ", "I can help", "OK.", "Go▏.", resize=(32, 150))
        see(" now", "Go now▏.")
        see("\r", "Saved reply", "Go now.")
    saved, other = cli("threads", DOC)["threads"]
    assert saved["id"] == thread["id"] and saved["anchor"] == thread["anchor"]
    assert [(m["author"], m["body"]) for m in saved["messages"]] == [
        ("Jo", "Who coordinates writes?"), ("Mira", "I can help"), ("Jo", "OK.\nGo now.")
    ]
    assert other["anchor"]["quote"] == "Closing question." and not other["messages"]
    assert DOC.read_bytes() == source.encode()


def reading_discovery():
    pgup, pgdown, down = b"\x1b[5~", b"\x1b[6~", b"\x1b[B"
    for columns, rows, resized, doc_later, reply_later in (
        (52, 16, (24, 80), "Doc line 17", "Reply line 14"),
        (80, 24, (16, 52), "Doc line 27", "Reply line 24"),
    ):
        doc = Path(f"paging-{columns}.md")
        source = "Intro.\n\n```\n" + "".join(f"Doc line {i:02}\n" for i in range(60)) + "```\n\nNeighbor."
        doc.write_text(source)
        tid = cli("comment", doc, "--quote", "Intro.", "--body", "Opening question")["thread"]["id"]
        reply = "```\n" + "".join(f"Reply line {i:02}\n" for i in range(60)) + "```"
        cli("reply", doc, tid, "--body", reply)
        other = cli("comment", doc, "--quote", "Neighbor.", "--body", "Other thread")["thread"]["id"]
        sidecar = Path(f"{doc}.doct.json")
        before = sidecar.read_bytes()
        draft = [f"Draft row {i:02}" for i in range(14)]
        with terminal(doc, columns=columns, rows=rows, credentials={"NO_COLOR": "1"}) as (see, _):
            initial = see("", "> Review · Document focus", "Focus: Document · [1] open/attached",
                          "[1] Intro.", "PgUp/PgDn page", ": commands", "q quit", "r reply", "? help")
            assert b"38;5;" not in initial and b"48;5;" not in initial
            seen = see(":settings", "Commands: settings", "View: Reader", "Density: compact", "Theme: light")
            options = CSI.sub(b"", seen).decode().splitlines()
            # Select an actual preference from the alias results, not a second query.
            first = next(i for i, text in enumerate(options) if "> A Save display author" in text)
            light = next(i for i, text in enumerate(options) if "Theme: light" in text)
            applied = see(down * (light - first) + b"\r", "Theme: light", "Document focus", "PgUp/PgDn page")
            assert b"38;5;" not in applied and b"48;5;" not in applied
            see(pgdown, doc_later)
            see(pgup, "Intro.")
            see(pgdown, doc_later)
            see("\t", "> Review · Threads focus 1/2 [1]", "Focus: Threads · [1] open/attached", "Opening question")
            see(pgdown, reply_later)
            see(pgup, "Opening question")
            see(pgdown, reply_later)
            see("\t", "Document focus", doc_later)
            see("\t", "Threads focus", reply_later)
            assert sidecar.read_bytes() == before, "reading changed the discussion"

            paste = "\x1b[200~" + "\n".join(draft) + "\x1b[201~"
            see("r" + paste, "PgUp/PgDn draft", "Tab panes", "Draft row 13▏")
            see(pgup, "Draft row 09▏")
            see(pgdown, "Draft row 13▏")
            see(pgup, "Draft row 09▏")
            see("", "Draft row 09▏", resize=resized)
            see("\t", "Document focus")
            see("!", "Draft row 09!▏")
            assert sidecar.read_bytes() == before, "paging, resizing or typing published a reply"
            see("\r", "Saved reply")
        draft[9] += "!"
        saved = cli("thread", doc, tid)["thread"]
        assert [m["body"] for m in saved["messages"]] == ["Opening question", reply, "\n".join(draft)]
        assert [m["body"] for m in cli("thread", doc, other)["thread"]["messages"]] == ["Other thread"]
        assert doc.read_text() == source


def settings():
    DOC.write_text("01234567890123456789more\n\nOld and current.")
    closed = cli("comment", DOC, "--quote", "Old", "--body", "Past question")["thread"]["id"]
    cli("resolve", DOC, closed)
    current = cli("comment", DOC, "--quote", "current", "--body", "Active question")["thread"]["id"]
    settings = Path(os.environ["XDG_CONFIG_HOME"]) / "doct/settings.json"
    settings.parent.mkdir(parents=True)
    before = REVIEW.read_bytes()
    for theme in (None, "system"):
        prefs = {"width": 20}
        if theme:
            prefs["theme"] = theme
        settings.write_text(json.dumps(prefs))
        with terminal(DOC) as (see, _):
            raw = see("", "01234567890123456789", "more", "Past question")
            assert b"01234567890123456789more" not in CSI.sub(b"", raw)
            if theme:
                assert b"38;5;" not in raw and b"48;5;" not in raw
            else:
                assert DARK in raw
            see(":theme", "* Theme: " + (theme or "dark"))
            see("\x1b", "Past question")
        assert json.loads(settings.read_bytes()) == prefs
    assert REVIEW.read_bytes() == before
    settings.write_text(json.dumps(dict(theme="light", width=20, hide_resolved=True, confirm=True)))
    with terminal(DOC) as (see, _):
        raw = see("", "Active question", "01234567890123456789")
        assert LIGHT in raw and b"01234567890123456789more" not in CSI.sub(b"", raw)
        assert b"Past question" not in raw
        see("s]", "Past question")
        see("s", "Status: any")
        see("]", "Active question")
        see("rCheck me\r", "y send")
        see("\x1b[200~y\r\x1b[201~\x1b", "Enter send")
        assert REVIEW.read_bytes() == before
        see("\r", "y send")
        see("y", "Saved reply", "Check me")

    settings.write_text(json.dumps(dict(theme="dark", density="compact", hide_resolved=True, confirm=False)))
    profile_before = settings.read_bytes()
    before = REVIEW.read_bytes()
    with terminal(DOC) as (see, _):
        assert DARK in see("", "Active question", "Check me")
        see(":density", "* Density: compact")
        see(": comfortable\r", "Density: comfortable", "Active question")
        see(":theme", "* Theme: dark")
        assert LIGHT in see(": light\r", "Theme: light", "Active question")
    assert settings.read_bytes() == profile_before
    with terminal(DOC) as (see, _):
        assert DARK in see("", "Active question", "Check me")
        see(":density", "* Density: compact")
        see("\x1b", "Active question")
        see(":delete thread\r", "Delete thread", current, "retained")
        see("\x1b[200~y\x1b[201~\x1b", "Cancelled")
    with terminal(DOC, home="defaults") as (see, _):
        see("", "Past question", "01234567890123456789more")
    assert REVIEW.read_bytes() == before


def formatting():
    DOC.write_text("Discuss.")
    body = "**ready** `build` <script>literal</script> " + UNSAFE
    tid = cli("comment", DOC, "--quote", "Discuss", "--body", body)["thread"]["id"]
    with terminal(DOC, columns=200) as (see, _):
        raw = see("", "ready build", "<script>literal</script>")
        assert b"\x1b[1mready" in raw and b"\x1b[1;3mbuild" in raw
        assert cli("thread", DOC, tid)["thread"]["messages"][0]["body"] == body
        see("mE", "Edit: **ready** `build` <script>literal</script>")
        see("\x15**later** `ship`\r", "Saved edit", "edited", "later ship")
        assert cli("thread", DOC, tid)["thread"]["messages"][0]["body"] == "**later** `ship`"
        see("md", "Delete comment")
        see("y", "Saved delete", "[deleted]")
        see("/ready\r", "No matches")
        see("/", "Search:")
        see("\x15later\r", "No matches")


def no_drafts(target, *args, home=None):
    with terminal(target, *args, home=home) as (see, _):
        raw = see("", "Document focus")
        raw += see("B", "No saved drafts")
        assert b"Private answer" not in raw


def recovery():
    source = "é go *go*\r\n"
    DOC.write_bytes(source.encode())
    with ExitStack() as sessions:
        target = DOC
        if SCENARIO == "live_recovery":
            server, target = serve(sessions)
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "é go go")
            see("$v\x1b[DcSecond occurrence", "Comment: Second occurrence")
        assert not REVIEW.exists()
        with terminal(target) as (see, _):
            see("", "B drafts")
            see("B", "Saved draft", "Second occurrence")
            see("r", "Comment: Second occurrence")
            assert not REVIEW.exists()
            see("\r", "Saved comment")
            see("B", "No saved drafts")
        first, = cli("threads", DOC)["threads"]
        assert first["location"] == {"state": "attached", "start": 7, "end": 9}
        assert first["anchor"]["quote"] == "go"
        second = cli("comment", DOC, "--quote", "é", "--body", "Question")["thread"]["id"]
        before = REVIEW.read_bytes()
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "Second occurrence")
            see("]rPrivate answer", "Reply: Private answer", "Question")
        assert REVIEW.read_bytes() == before
        cli("reply", DOC, second, "--author", "Peer", "--body", "Anything else?")
        before = REVIEW.read_bytes()
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "Second occurrence")
            see("rSeparate note", "Reply: Separate note")
        with terminal(target) as (see, _):
            see("", "B drafts")
            # Neither a particular listing order nor the initially active
            # thread should determine which reply gets restored.
            raw = see("B", "Saved draft 1/2", "r restore")
            if b"Separate note" in raw:
                see("n", "Private answer")
            see("r", "Reply: Private answer", "Question", "Anything else?")
            assert REVIEW.read_bytes() == before
            see("!\r", "Saved reply")
        with terminal(target) as (see, _):
            see("", "B drafts")
            see("B", "Saved draft 1/1", "Separate note")
            see("d", "Draft discarded")
        no_drafts(target)
        one, two = cli("threads", DOC)["threads"]
        assert one == first and two["id"] == second
        assert [m["body"] for m in two["messages"]] == ["Question", "Anything else?", "Private answer!"]
        assert DOC.read_bytes() == source.encode()

        if target != DOC:
            with terminal(target, quit_keys=b"\x03") as (see, _):
                see("", "Second occurrence")
                see("rInstance-bound note", "Reply: Instance-bound note")
            before = REVIEW.read_bytes()
            server.terminate()
            assert server.wait(timeout=LIMIT) == 0
            _, restarted = serve(sessions, target.removeprefix("http://"))
            assert restarted == target
            no_drafts(target)
            assert REVIEW.read_bytes() == before


def initialized():
    DOC.write_text("é go *go*")
    with ExitStack() as sessions:
        _, target = serve(sessions)
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "é go go")
            see("$vhc", "Comment:")
            cli("comment", DOC, "--quote", "é", "--author", "Peer", "--body", "First comment")
            see("", "Peer · ", "First comment")
            see("Typed after initialization", "Comment: Typed after initialization")
        before = REVIEW.read_bytes()
        with terminal(target) as (see, _):
            see("", "Peer · ", "First comment")
            see("B", "Saved draft", "byte 7", "Typed after initialization")
            see("r", "Comment: Typed after initialization")
            assert REVIEW.read_bytes() == before, "restoring a draft changed the review"
            see("\r", "Saved comment")
        no_drafts(target)
        first, second = cli("threads", DOC)["threads"]
        assert first["author"] == "Peer" and second["anchor"]["quote"] == "go"
        assert second["location"] == {"state": "attached", "start": 7, "end": 9}
        assert second["messages"][0]["body"] == "Typed after initialization"


def draft_scope():
    DOC.write_text("Original passage.")
    with terminal(DOC, quit_keys=b"\x03") as (see, _):
        see("", "Original passage.")
        see("v$cOriginal question", "Comment: Original question")
    DOC.write_text("Original passage.\n\nChanged elsewhere.")
    no_drafts(DOC)
    assert not REVIEW.exists()

    tid = cli("comment", DOC, "--quote", "Original", "--body", "Question")["thread"]["id"]
    before = REVIEW.read_bytes()
    del os.environ["DOCT_AUTHOR"]
    with terminal(DOC, quit_keys=b"\x03") as (see, _):
        see("", "as local", "Question")
        see("rPrivate answer", "Reply: Private answer")
    no_drafts(DOC, "--author", "Other")
    no_drafts(DOC, home="other-profile")
    twin = Path("copy") / DOC
    twin.parent.mkdir()
    twin.write_bytes(DOC.read_bytes())
    (twin.parent / REVIEW).write_bytes(before)
    no_drafts(twin)
    replacement = json.loads(before)
    replacement["document_id"] = "other-review"
    REVIEW.write_text(json.dumps(replacement))
    no_drafts(DOC)
    REVIEW.write_bytes(before)
    with terminal(DOC) as (see, _):
        see("", "B drafts")
        see("AOther\r", "Author saved", "as Other")
        see("B", "No saved drafts")
        see("A\r", "Author cleared", "as local")
        see("B", "Saved draft", "Private answer")
        see("d", "Draft discarded")
    no_drafts(DOC)
    assert REVIEW.read_bytes() == before

    with terminal(DOC, quit_keys=b"\x03") as (see, _):
        see("", "Question")
        see("rPrivate answer", "Reply: Private answer")
    cli("resolve", DOC, tid)
    before = REVIEW.read_bytes()
    no_drafts(DOC)
    assert REVIEW.read_bytes() == before


def unavailable():
    blocker = Path(os.environ["XDG_CONFIG_HOME"]) / "doct/terminal"
    blocker.parent.mkdir(parents=True)
    blocker.touch()
    DOC.write_text("Local only.")
    with terminal(DOC) as (see, _):
        see("", "Memory only", "Local only.")
        see("v$cIn memory", "Comment: In memory")
        see("!", "Comment: In memory!")
        see("\r", "Saved comment")
    thread, = cli("threads", DOC)["threads"]
    assert [m["body"] for m in thread["messages"]] == ["In memory!"]


def compact_draft_quit():
    DOC.write_text("Review this passage.")
    home = Path(os.environ["XDG_CONFIG_HOME"]) / "doct"
    home.mkdir(parents=True)
    home.chmod(0o775)  # Unsafe even when running as root.
    warning = ("Unsaved draft text will be lost.", "Esc Cancel", " to discard")
    with terminal(DOC, columns=52, rows=16, quit_keys=b"\x03") as (see, _):
        see("", "Memory only", "Review this passage.")
        see("vc", "Comment:")
    with terminal(DOC, columns=52, rows=16, quit_draft=True) as (see, _):
        see("", "Review this passage.")
        see("vcab\x1b[D", "Comment: a▏b")
        raw = see("\x03", *warning)
        code = draft_quit_code(CSI.sub(b"", raw))
        # Even the exact answer cannot confirm when pasted.
        see(b"\x1b[200~" + code + b"\x1b[201~\x03q\r\x1b", "Comment: a▏b")
        see("\x03", *warning)
    assert not REVIEW.exists(), "quit wrote an unsent comment"

    cli("comment", DOC, "--quote", "passage", "--body", "Opening")
    before = REVIEW.read_bytes()
    with terminal(DOC, columns=52, rows=16, quit_draft=True) as (see, _):
        see("", "Review this passage.")
        see("rab\x1b[D", "Reply: a▏b")
        see("\x03", *warning)
        see("\x1b", "Reply: a▏b", "Opening")
        see("q", "Reply: aq▏b")
        see("\x03", *warning)
    assert REVIEW.read_bytes() == before, "quit wrote an unsent reply"
    with terminal(DOC, columns=52, rows=16, quit_draft=True) as (see, _):
        see("", "Review this passage.")
        see("rKept for copying", "Reply: Kept for copying")
        thread, = cli("threads", DOC)["threads"]
        cli("resolve", DOC, thread["id"])
        see("", "Draft stale")
        see("\x1b", "Draft kept", "R read-only")
        see("q", *warning)
        see("\x1b", "R read-only")
        see("R", "Kept for copying", "read-only")
        see("\x03", *warning)
    assert [m["body"] for m in cli("threads", DOC)["threads"][0]["messages"]] == ["Opening"]
    assert not (home / "terminal").exists(), "unsafe storage accepted a draft"


def draft_quit_before_invalidation():
    target = os.environ["TEST_ORIGIN"]
    thread, = cli("threads", DOC)["threads"]
    with terminal(target, quit_draft=True) as (see, _):
        see("", "connected", "Opening")
        see("rUnsent answer", "Reply: Unsent answer")
        cli("resolve", DOC, thread["id"])
        before = REVIEW.read_bytes()
        # The fixture's live stream never reports the write. Ctrl+C must
        # fetch the resolved thread rather than trust the pictured draft.
        see("\x03", "Unsaved draft text will be lost.", " to discard")
    assert REVIEW.read_bytes() == before, "quit wrote an unsent reply"
    no_drafts(target)


def draft_quit_waits_for_receipt():
    target = os.environ["TEST_ORIGIN"]
    with terminal(target, quit_keys=b"") as (see, _):
        see("", "Opening")
        see("rCommitted once", "Reply: Committed once")
        see("\r", "Saving")
        with urlopen(target + "/test/committed", timeout=LIMIT):
            raw = see("\x03", "Waiting for receipt", "Esc Cancel")
        assert b"to discard" not in raw
        with urlopen(target + "/test/release", timeout=LIMIT):
            pass
    thread, = cli("threads", DOC)["threads"]
    assert [m["body"] for m in thread["messages"]] == ["Opening", "Committed once"]
    no_drafts(target)


def interrupted_post():
    target = os.environ["TEST_ORIGIN"]
    if SCENARIO in ("replace_reject", "lost_reject"):
        thread, = cli("threads", DOC)["threads"]
        proposal, = thread["suggestions"]
        with terminal(target) as (see, _):
            see("", "Original")
            see("p", proposal["id"], "r Reject")
            see("r", "Reject proposal?", "y confirm")
            see("y", "Action stale")
            see("y\x1b", "Cancelled")
        status = "rejected" if SCENARIO == "lost_reject" else "pending"
        assert cli("thread", DOC, thread["id"])["thread"]["suggestions"] == [dict(proposal, status=status)]
        return
    if SCENARIO == "restored_reply":
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "Original")
            see("rGuard me", "Reply: Guard me")
    lost = SCENARIO == "lost_response"
    with terminal(target, quit_keys=b"\x03", quit_draft=not lost) as (see, _):
        see("", "Stable source.")
        if SCENARIO == "restored_reply":
            see("B", "Saved draft", "Guard me")
            see("r", "Reply: Guard me")
        elif lost:
            see("rOnly once", "Reply: Only once")
        else:
            see("v$cGuard me", "Comment: Guard me")
        if lost:
            see("\r", "Unconfirmed", "before retry")
            see("\r!", "Only once!")
        else:
            see("\r", "Unconfirmed", "Guard me")
            see("\r!", "Guard me!")
            see("\x03", "Unsaved draft text will be lost.", " to discard")
    if lost:
        with terminal(target, quit_keys=b"\x03") as (see, _):
            see("", "Only once")
            see("B", "Unconfirmed", "Only once!")
            see("r", "Unconfirmed", "Reply: Only once!")
            see("\r?", "Only once!?")
        thread, = cli("threads", DOC)["threads"]
        assert [m["body"] for m in thread["messages"]] == ["Original", "Only once"]


# The tree heading appears before its query has populated selectable rows.
ALPHA_SELECTED = ("Workspace · Tree", "> a/notes.md", "#alpha · 1 open / 1 total")


def workspace_split_paste():
    with terminal(workspace=".") as (see, _):
        see("", *ALPHA_SELECTED)
        # Send nothing beyond the opener until a new program owns the PTY.
        see("\r\x1b[200~", "a/notes.md", "Ask @bot", "local · rendered")
        see("x\x1b[201~t", "local · raw")
        see("t", "local · rendered")


def workspace_memory():
    # A file in place of the state directory also fails under root.
    blocker = Path(os.environ["XDG_CONFIG_HOME"]) / "doct/workspaces"
    blocker.parent.mkdir(parents=True)
    blocker.touch()
    with terminal(workspace=".", quit_draft=True) as (see, _):
        see("", *ALPHA_SELECTED)
        see("\r", "a/notes.md", "Ask @bot")
        see("rLocal draft", "Reply: Local draft")
        # Force a full redraw while composing, not just the initial banner.
        see("", "Memory only", "Reply: Local draft", resize=(30, 120))
        see("\x17", "Workspace · Tree")
        see("q", "Drafts elsewhere may be lost.", "to discard")


def workspace_interrupted_edit():
    source = Path("a/notes.md")
    with terminal(workspace=".") as (see, _):
        see("", *ALPHA_SELECTED)
        see("\r", "a/notes.md", "Ask @bot")
        see("mE Private change", "Edit: Ask @bot and @bot Private change")
        moved = source.rename("away.md")
        see("", "Workspace · Tree", "Unavailable")
        moved.rename(source)
        see("F", "Follow link:")
        see("#document?document=alpha\r", "a/notes.md", "Ask @bot")
        raw = see("R", "Kept draft 1/1", "read-only", "Private change")
        assert b"Ask @bot and @bot Private change" not in raw, "included message prefill"
        see("\r\x1b", "Cancelled")
        see("mE", "Edit: Ask @bot and @bot")
        see("\x1b", "Cancelled")


def workspace_interrupted_reply():
    source = Path("a/notes.md")
    with terminal(workspace=".") as (see, _):
        see("", *ALPHA_SELECTED)
        see("\r", "a/notes.md", "Ask @bot")
        see("rPrivate reply", "Reply: Private reply")
        moved = source.rename("away.md")
        see("", "Workspace · Tree", "Unavailable")
        source.write_text("Changed while away.\n")
        see("F", "Follow link:")
        see("#document?document=alpha\r", "a/notes.md", "Changed while away.")
        see("R", "Kept draft 1/1", "read-only", "Private reply")
        see("\x1b", "Cancelled")
        moved.replace(source)
        see("B", "Saved draft 1/1", "Private reply")
        see("d", "Draft discarded")
        see("R", "No kept drafts")


def workspace_kept_replies():
    source = Path("a/notes.md")
    original = source.read_bytes()
    local = ("workspace", ".", "doc", "alpha")
    thread, = cli(*local, "threads")["threads"]
    tid = thread["id"]

    def restore_first(see):
        # Pick by text, not the order of the two same-thread checkpoints.
        raw = see("B", "Saved draft 1/2", "r restore")
        if b"Second thought" in raw:
            see("n", "Saved draft 2/2", "First idea")
        see("r", "Reply: First idea")

    with terminal("--author", "Sam", workspace=".") as (see, _):
        see("", *ALPHA_SELECTED)
        see("\r", "a/notes.md", "Ask @bot")
        see("rFirst idea", "Reply: First idea")
        see("\x17", *ALPHA_SELECTED)
        see("\r", "a/notes.md", "Ask @bot", "B drafts")
        see("rSecond thought", "Reply: Second thought")
        cli(*local, "resolve", tid)
        see("", "Draft stale", "resolved")
        see("\x1b", "Draft kept")
        see("W", "Workspace · Tree", "> a/notes.md", "#alpha · 0 open / 1 total")
        cli(*local, "reopen", tid)
        see("", "#alpha · 1 open / 1 total")
        see("\r", "a/notes.md", "Ask @bot", "B drafts")
        restore_first(see)

        # Neither checkpoint is eligible on the changed revision. Both
        # replies must still be readable, including the one kept earlier.
        source.write_bytes(original + b"Later edit.\n")
        see("", "Later edit.", "Draft stale")
        see("\r\x1b", "Draft kept")
        see("B", "No saved drafts")
        # R opens on the last entry. Enter cannot post from this viewer.
        see("R", "Kept draft 2/2", "read-only", "First idea")
        see("\rp", "Kept draft 1/2", "Second thought")
        see("n", "Kept draft 2/2", "First idea")
        see("\x1b", "Cancelled")

        source.write_bytes(original)
        restore_first(see)
        assert cli(*local, "thread", tid)["thread"]["messages"] == thread["messages"]
        see("\r", "Saved reply")
        see("R", "Kept draft 1/1", "Second thought")
        see("\x1b", "Cancelled")
        see("B", "Saved draft 1/1", "Second thought")
        see("d", "Draft discarded")
        see("R", "No kept drafts")
        see("B", "No saved drafts")
    saved, = cli(*local, "threads")["threads"]
    assert saved["id"] == tid and saved["messages"][:-1] == thread["messages"]
    assert (saved["messages"][-1]["author"], saved["messages"][-1]["body"]) == ("Sam", "First idea")


def workspace_reconnect():
    origin = os.environ.pop("DOCT_ORIGIN")
    credentials = dict(DOCT_ORIGIN=origin, DOCT_TOKEN=os.environ.pop("DOCT_TOKEN"))
    local = ("workspace", ".", "doc", "alpha")
    thread, = cli(*local, "threads")["threads"]
    with terminal(workspace=origin, credentials=credentials,
                  forbidden=(credentials["DOCT_TOKEN"],)) as (see, _):
        see("", *ALPHA_SELECTED)
        see("\r", "a/notes.md", " · connected · ", "Ask @bot")
        see("rPrivate draft", "Reply: Private draft")
        print("drop", flush=True)
        see("", "reconnecting")
        see("\r!", "Reply: Private draft!")
        cli(*local, "reply", thread["id"], "--body", "During outage")
        print("resume", flush=True)
        see("", " · connected · ", "During outage")
        see("?", "Reply: Private draft!?")
        assert not any(p.is_file() for p in Path.home().rglob("*")), "protected draft persisted"
        see("\r", "Saved reply")
    saved = cli(*local, "thread", thread["id"])["thread"]
    assert [(m["author"], m["body"]) for m in saved["messages"][1:]] == [
        ("Jo", "During outage"), ("Sam", "Private draft!?")
    ]


def workspace():
    protected = SCENARIO == "workspace_protected"
    delayed = SCENARIO == "workspace_open"
    origin = os.environ["TEST_ORIGIN"] if delayed else "."
    credentials = {}
    forbidden = ["unlisted.md", "unlisted-source", "vault/", "restricted-source", "restricted-message"]
    if protected:
        # Only the PTY is signed in. The other client is an independent local
        # reviewer working through the public workspace commands.
        origin = os.environ.pop("DOCT_ORIGIN")
        credentials = dict(DOCT_ORIGIN=origin, DOCT_TOKEN=os.environ.pop("DOCT_TOKEN"))
        forbidden.append(credentials["DOCT_TOKEN"])

    def review(*args, **kwargs):
        return terminal("--author", "Sam", *args, workspace=origin, credentials=credentials,
                        forbidden=forbidden, **kwargs)

    manifest = json.loads(Path("doct.workspace.json").read_bytes())
    design, plan = manifest["documents"][:2]
    a, b = design["document_id"], plan["document_id"]
    missing = manifest["documents"][2]["document_id"] if protected else "missing"
    tree = "Workspace · Tree"

    def doc(document, *args):
        result = cli("workspace", ".", "doc", document["document_id"], *args)
        assert (result["path"], result["document_id"]) == (document["path"], document["document_id"])
        return result

    original = doc(design, "threads")
    first, = original["threads"]
    tid, mid = first["id"], first["messages"][0]["id"]
    other, = doc(plan, "threads")["threads"]
    assert (other["id"], other["messages"][0]["id"]) == (tid, mid)
    message = doc(design, "link", mid)["link"]
    thread = doc(plan, "link", "--thread", tid)["link"]
    source = Path(design["path"])
    start = source.read_bytes().rindex(b"worker")
    end = start + len(b"worker")
    passage = doc(design, "link", "--revision", original["revision"],
                  "--start", str(start), "--end", str(end))["link"]
    exact = f"Passage bytes [{start},{end})"

    with review(columns=200, quit_draft=not protected) as (see, _):
        see("", tree + " 1/2", design["path"], plan["path"], "#" + a, "#" + b, "1 open / 1 total")
        # Distinguish the current mode from the footer's toggle shortcut.
        see("\r", design["path"], "Design check", " · rendered", "Café worker or worker.")
        if protected:
            see("\t", "Threads focus")
            see("W", tree + " 1/2", design["path"])
            see("\r", design["path"], "Design check")
            see("z", "No unread discussions")
        see("t", " · raw", "Café *worker* or worker.")
        see("t", " · rendered", "Café worker or worker.")
        see("L", "Copy link", "#document?document=" + a)
        see("\x1b", "Design check")
        see("m", "Messages 1/1", mid, a)
        see("L", "Copy link", message)
        see("\x1b", "Messages 1/1")
        see("\x1b", "Design check")
        doc(plan, "reply", tid, "--body", message)

        # Same thread ID and revision: a draft from design cannot follow
        # the switch, and the plan message opens design only on request.
        see("rDesign draft", "Reply: Design draft")
        see("\x17", tree, plan["path"])
        raw = see("G\r", plan["path"], "Plan check", "W tree · L link")
        assert b"Design draft" not in raw and b"Design check" not in raw
        see("mn", "Messages 2/2", message, b)
        see("F", "Follow link:", message)
        see("\r", "Message #" + mid, design["path"], "Design check")
        see("rDesign answer", "Reply: Design answer")
        doc(plan, "reply", tid, "--body", "Plan only")
        doc(design, "reply", tid, "--body", "Live question")
        assert b"Plan only" not in see("", "Live question")
        if delayed:
            see("\r", "Saving reply")
            assert select.select([sys.stdin], [], [], LIMIT)[0], "no write receipt"
            assert sys.stdin.buffer.read(1) == b"\x01"
            see("\x17", tree)
        else:
            see("\r", "Saved reply")
            see("W", tree)
        see("R", "Recent 1/2", design["path"], plan["path"])
        raw = see("G\r", plan["path"], "Plan only", "W tree · L link")
        assert b"Design answer" not in raw and b"Live question" not in raw
        saved = doc(design, "thread", tid)["thread"]
        assert [(m["author"], m["body"]) for m in saved["messages"][1:]] == [
            ("Jo", "Live question"), ("Sam", "Design answer")
        ]
        assert [m["body"] for m in doc(plan, "thread", tid)["thread"]["messages"]] == [
            "Plan check", message, "Plan only"
        ]

        # Documents can independently add work while the combined panel is
        # open. Select the request-only row, not the same-ID mention.
        see("W", tree)
        see("i", "Inbox 1/1", "mention", design["path"])
        question = doc(plan, "request", tid, "--to", "Sam", "--body", "Check route?")
        request_id = question["thread"]["messages"][-1]["id"]
        see("", "Inbox 1/2", plan["path"], "request")
        see("G\r", "Thread #" + tid, plan["path"], "Check route?")
        see("b", "Bookmarked thread")
        see("L", "Copy link", thread)
        see("\x1b", "Check route?")
        see("mp", "Messages 4/4", request_id, "c Complete")
        see("cRoute verified\r", "Saved complete")
        answer = doc(plan, "thread", tid)["thread"]["messages"][-1]
        assert answer["author"] == "Sam" and answer["body"] == "Route verified"
        assert answer["response"] == {"request_id": request_id, "outcome": "complete"}

        see("W", tree)
        see("/", "Search:")
        see("WoRkEr\r", "Search 1/4", design["path"], plan["path"])
        see("j\r", exact, design["path"])
        see("L", "Copy link", passage)
        see("\x1b", "Selection")
        see("b", "Bookmarked passage")
        see("W", tree)
        see("b", "Bookmarks 1/2", design["path"], plan["path"])
        see("\r", exact, design["path"])
        see("cSecond copy\r", "Saved comment")
        unchanged, selected = doc(design, "threads")["threads"]
        assert unchanged == saved
        assert selected["location"] == {"state": "attached", "start": start, "end": end}
        assert selected["messages"][0]["body"] == "Second copy"
        before = doc(plan, "threads")["threads"]
        assert len(before) == 1
        see("W", tree, "2 open / 2 total")
        see("b", "Bookmarks 1/2", design["path"], plan["path"])

        # Both copies still exist at exactly the same offsets in both
        # documents. Refresh the bookmark while idle, then try to follow it.
        source.write_bytes(source.read_bytes() + b"Later edit.\n")
        see("", "Stale passage")
        see("\r", tree, "Stale passage")
        see("b", "Bookmarks 1/2", "Stale passage")
        see("d", "Bookmarks 1/1", plan["path"])
        see("\r", "Thread #" + tid, plan["path"], "Route verified")
        see("W", tree)
        see("b", "Bookmarks 1/1", plan["path"])
        see("d", "No bookmarks")
        see("W", tree)

        # Explicit paste must use the same evidence as the bookmark.
        see("F", "Follow link:")
        see("\x1b[200~" + passage + "\x1b[201~", passage)
        raw = see("\r", tree, "Stale passage")
        assert exact.encode() not in raw and b"Selection" not in raw
        see("F", "Follow link:")
        see("#document?document=" + missing + "\r", "Unavailable", tree)
        current = doc(design, "thread", tid)["thread"]
        assert current["messages"] == saved["messages"]
        # Withdrawing the addressed message cannot make the link select
        # plan's still-visible message with exactly the same IDs instead.
        guard = next(c["guard"] for c in current["controls"] if c["id"] == mid)
        see("F", "Follow link:")
        see(message + "\r", "Message #" + mid, "Design check")
        see("mE Private correction", "Edit: Design check @Sam Private correction")
        doc(design, "delete", mid, "--guard", guard)
        see("", "Draft stale")
        see("\x1b", "Draft kept", "R read-only")
        see("W", tree)
        see("F", "Follow link:")
        see(message + "\r", "Unavailable", tree)
        see("F", "Follow link:")
        see(thread + "\r", plan["path"], "Thread #" + tid)
        see("R", "No kept drafts")
        see("W", tree, design["path"])
        see("\r", design["path"], "[deleted]")
        # The source edit also made the parked replies ineligible for B.
        # Protected switches abandon them; only the open save lost its receipt.
        kept = [("Private correction",)]
        if not protected:
            kept.append(("Design draft",))
        if delayed:
            kept.insert(1, ("Design answer", "Unconfirmed · check review before retry"))
        for index in range(len(kept), 0, -1):
            raw = see("R" if index == len(kept) else "p", f"Kept draft {index}/{len(kept)}",
                      "read-only", *kept[index - 1])
            assert b"Design check" not in raw, "recovered withdrawn prefill"
        see("W", tree)
        assert not any(b"Private correction" in p.read_bytes()
                       for p in Path.home().rglob("*") if p.is_file()), "edit persisted"
        after_delete = doc(design, "thread", tid)["thread"]["messages"]
        assert after_delete[0]["deleted"] and not after_delete[0]["body"]
        assert doc(plan, "threads")["threads"] == before
        if not protected:
            see("q", "Drafts elsewhere may be lost.", "to discard")

    # Follow a CLI link on a narrow terminal. The authenticated reviewer
    # then loses access while idle in a populated history panel.
    exit_args = dict(quit_keys=None, expected_status=1) if protected else {}
    with review("--link", thread, columns=64, **exit_args) as (see, _):
        see("", plan["path"], "Thread #" + tid)
        see("rNarrow reply\r", "Saved reply")
        assert doc(plan, "thread", tid)["thread"]["messages"][-1]["body"] == "Narrow reply"
        assert doc(design, "thread", tid)["thread"]["messages"] == after_delete
        if protected:
            see("b", "Bookmarked thread")
            see("W", tree)
            see("R", "Recent 1/1", plan["path"])
            Path(os.environ["TEST_ACCESS"]).unlink()
            see("", "Workspace access lost")
    if protected:
        assert not any(p.is_file() for p in Path.home().rglob("*")), "protected state persisted"


os.chdir(DIRECTORY)
os.environ.pop("NO_COLOR", None)
os.environ.pop("COLORTERM", None)
os.environ.update(TERM="xterm-256color", LC_ALL="C.UTF-8", DOCT_AUTHOR="Jo", EDITOR=str(Path("editor").resolve()),
                  **profile("home"))
if __name__ == "__main__":
    {"offline": offline, "utf8": utf8, "paste": paste, "editor": editor,
     "reader_failure": reader_failure, "shutdown": shutdown, "connected": connected, "author": author,
     "discussion": discussion, "live_discussion": discussion, "stale": stale, "purge": purge,
     "navigate": navigate, "filters": filters, "detached": detached, "narrow": narrow, "reading": reading,
     "structure": structure, "guard": guard, "rich_document": rich_document,
     "settings": settings, "reading_discovery": reading_discovery,
     "formatting": formatting, "recovery": recovery, "live_recovery": recovery,
     "initialized": initialized,
     "draft_scope": draft_scope, "unavailable": unavailable, "compact_draft_quit": compact_draft_quit,
     "draft_quit_before_invalidation": draft_quit_before_invalidation,
     "draft_quit_waits_for_receipt": draft_quit_waits_for_receipt,
     "first_comment": interrupted_post,
     "restored_reply": interrupted_post, "lost_response": interrupted_post,
     "replace_reject": interrupted_post, "lost_reject": interrupted_post,
     "proposals": proposals, "proposal_frames": proposal_frames, "comparison_draft": comparison_draft,
     "comparison_view": comparison_view, "live_pass": live_pass,
     "decision_races": decision_races,
     "evidence_ranges": evidence_ranges,
     "collaboration": collaboration, "compact_request": compact_request,
     "reopen_approval": approval_target, "filter_approval": approval_target,
     "denied_suggestion": denied_suggestion, "denied_request": denied_request,
     "workspace_split_paste": workspace_split_paste, "workspace_memory": workspace_memory,
     "workspace_reconnect": workspace_reconnect, "workspace_interrupted_edit": workspace_interrupted_edit,
     "workspace_interrupted_reply": workspace_interrupted_reply, "workspace_kept_replies": workspace_kept_replies,
     "workspace_local": workspace, "workspace_open": workspace, "workspace_protected": workspace}[SCENARIO]()
