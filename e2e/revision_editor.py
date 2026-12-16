"""Exercise the source editor on a real Linux terminal, including live browser saves."""

import fcntl
import os
import pty
import struct
import subprocess
import sys
import termios
from contextlib import contextmanager
from pathlib import Path

# The browser's editor must use the same profile as its live review. Importing
# tui sets up a fresh profile in the fixture directory for the standalone cases.
browser_env = dict(os.environ, TERM="xterm-256color")
sys.path.insert(0, str(Path(__file__).resolve().parent))
from pty_wait import wait_terminal
from tui import DOC, DOCT, LIMIT, REVIEW, SCENARIO, UNSAFE, cli, launch, receive, terminal


ESC, SAVE, QUIT, COMPARE, RELOAD = "\x1b", "\x13", "\x11", "\x04", "\x12"
DOWN, END, LEFT = "\x1b[B", "\x1b[F", "\x1b[D"


def size(slave, rows, cols):
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))


@contextmanager
def tty():
    master, slave = pty.openpty()
    try:
        size(slave, 32, 150)
        cooked = termios.tcgetattr(slave)
        yield master, slave
        assert termios.tcgetattr(slave) == cooked, "editor did not restore terminal settings"
    finally:
        os.close(slave)
        os.close(master)


@contextmanager
def editor(doc=DOC, exit_key=QUIT, env=None):
    def take_tty():
        fcntl.ioctl(0, termios.TIOCSCTTY, 0)

    def see(keys, *markers, resize=None):
        if resize:
            size(slave, *resize)
        if keys:
            os.write(master, keys.encode())
        receive(master, *markers)

    with tty() as (master, slave), launch("edit", doc, stdin=slave, stdout=slave, stderr=slave,
                                         preexec_fn=take_tty, env=env) as child:
        see("", doc.name, "Markdown", "Clean", "Ctrl+S", "Save keeps private history")
        yield see
        os.write(master, exit_key.encode())
        tail = bytearray()
        status = wait_terminal(child, master, LIMIT, tail)
        assert status == 0, status
        assert UNSAFE.encode() not in tail, "untrusted terminal escape emitted"


def command(*args, error=None, pipe=None):
    # Even with a terminal available, invalid requests and message edits must
    # exit on their own, without entering an interactive source editor.
    with tty() as (_, slave):
        result = subprocess.run([DOCT, "edit", *args], timeout=LIMIT, stderr=subprocess.PIPE,
                                stdin=subprocess.PIPE if pipe == "input" else slave,
                                stdout=subprocess.PIPE if pipe == "output" else slave)
        if error is not None:
            assert result.returncode != 0 and result.stderr, result
            if error:
                assert error.lower() in result.stderr.decode().lower(), result
            assert not result.stdout, result
        else:
            result.check_returncode()


def history(*versions):
    listing = cli("history", DOC)
    entries = listing["entries"]
    assert [entry["kind"] for entry in entries] == [kind for kind, _ in versions], listing
    for entry, (_, expected) in zip(entries, versions):
        view = cli("show", DOC, entry["id"])["version"]
        assert view["markdown"].encode() == expected, view
    if not versions:
        assert not Path(listing["directory"]).exists(), "created private storage without saving"


def dispatch():
    source = b"Keep this paragraph."
    DOC.write_bytes(source)
    command(DOC, error="doct init")
    assert not REVIEW.exists()
    thread = cli("comment", DOC, "--quote", "this", "--body", "Why?")["thread"]
    mid = thread["messages"][0]["id"]
    guard = next(c["guard"] for c in thread["controls"] if c["id"] == mid)
    before = REVIEW.read_bytes()
    for stream in ("input", "output"):
        command(DOC, pipe=stream, error="terminal")
    command("https://127.0.0.1:1/plan.md", error="local")
    command(DOC, "--body", "Missing ID", "--guard", guard, error="MESSAGE_ID")
    command(DOC, mid, "--body", "Stale", "--guard", "invalid", error="")
    assert REVIEW.read_bytes() == before and DOC.read_bytes() == source
    command(DOC, mid, "--guard", guard, "--body", "Why keep this?")
    current = cli("thread", DOC, thread["id"])["thread"]
    assert current["messages"][0]["body"] == "Why keep this?" and DOC.read_bytes() == source
    history()


def correction():
    source = "# Review the queue\r\n\r\nCafé 界: use two worker.\r\n\r\n\tCafe\u0301  \t  \r\nLast line".encode()
    saved = source.replace(b"worker.", b"workers.")
    DOC.write_bytes(source)
    DOC.chmod(0o640)
    tid = cli("comment", DOC, "--quote", "queue", "--body", "Who owns it?")["thread"]["id"]
    with editor() as see:
        see("\x07", "Keyboard help", "Ctrl+D", "Ctrl+R", "Ctrl+Q")
        see(ESC, "Back to editor", "Café 界: use two worker.")
        see(DOWN * 2 + END + LEFT + "s", "Unsaved", "two workers.")
        see(COMPARE, "Disk vs draft", "- Café 界: use two worker.", "+ Café 界: use two workers.")
        assert DOC.read_bytes() == source
        history()
        see(ESC, "Back to editor", "two workers.")
        cli("reply", DOC, tid, "--author", "Sam", "--body", "The client owns it.")
        review = REVIEW.read_bytes()
        see(SAVE, "Saved", "Clean")
    assert DOC.read_bytes() == saved and DOC.stat().st_mode & 0o777 == 0o640
    assert REVIEW.read_bytes() == review
    history(("before", source), ("edit", saved))
    prior = DOC.stat()
    with editor() as see:
        see(SAVE, "No changes")
    assert DOC.stat().st_ino == prior.st_ino and DOC.stat().st_mtime_ns == prior.st_mtime_ns

    # Reopen the very same bytes in the external editor invoked by local review.
    Path("expected").write_bytes(saved)
    program = Path(os.environ["EDITOR"])
    program.write_text(r'''#!/bin/sh
set -eu
test "$#" = 2
cmp expected "$2"
echo "editing $1 $2"
read -r line
printf '\r\n\r\n%s' "$line" >> "$2"
''')
    program.chmod(0o700)
    with terminal(DOC) as (see, _):
        see("", "two workers.", "Who owns it?", "The client owns it.")
        see("Ge", f"editing +6 {DOC.resolve()}", check_cooked=True)
        see("External **change**\r", "External change", "The client owns it.")
    assert DOC.read_bytes() == saved + b"\r\n\r\nExternal **change**" and REVIEW.read_bytes() == review
    history(("before", source), ("edit", saved))


def paste():
    DOC.write_bytes(b"")
    cli("init", DOC)
    before = REVIEW.read_bytes()
    controls = SAVE + COMPARE + RELOAD + QUIT + UNSAFE
    lines = "\n".join(f"Row {i}" for i in range(40))
    text = f"{controls}\n{lines}\n" + "x" * 220 + "界"
    with editor() as see:
        see("Start\r\x1b[200~" + text + "e\u0301\x1b[201~", "Unsaved", "界")
        see("", "Resize", resize=(5, 22))
        see("", "界", resize=(10, 48))
        see("\x7fZ", "Z")
        see("", "Unsaved", "界Z", resize=(32, 150))
        see(COMPARE, "Disk vs draft", r"\x13\x04\x12\x11\x1b]0;untrusted title", "Row 0")
        see(END, "Row 39", "界Z")
        see(ESC, "Back to editor", "界Z")
        assert DOC.read_bytes() == b"" and REVIEW.read_bytes() == before
        history()
        see(SAVE, "Saved")
    expected = ("Start\n" + text + "Z").encode()
    assert DOC.read_bytes() == expected and REVIEW.read_bytes() == before
    history(("before", b""), ("edit", expected))


def discard():
    source = b"Original.\n"
    DOC.write_bytes(source)
    cli("init", DOC)
    before = REVIEW.read_bytes()
    with editor(exit_key="y") as see:
        see("PrivateDraft", "Unsaved", "PrivateDraft")
        see(QUIT, "Discard draft and quit?")
        see(ESC, "Draft kept", "PrivateDraft")
        see("More", "PrivateDraftMore")
        see(QUIT, "Discard draft and quit?")
    assert DOC.read_bytes() == source and REVIEW.read_bytes() == before
    history()
    for path in Path.cwd().rglob("*"):
        if path.is_file():
            assert b"PrivateDraft" not in path.read_bytes(), path


def conflict():
    source = b"Original wording.\r\n\r\n~~~mermaid\r\nflowchart LR\r\nA --> B\r\n~~~"
    external = source.replace(b"Original", b"External")
    saved = external.replace(b"A --> B", b"A --> C\r\nC --> D")
    DOC.write_bytes(source)
    cli("init", DOC)
    review = REVIEW.read_bytes()
    other = DOC.with_suffix(".new")
    change = DOWN * 4 + END + "\x7fC\rC --> D"
    with editor() as see:
        see(change, "C --> D", "Unsaved")
        other.write_bytes(external)
        other.replace(DOC)
        see(SAVE, "Save failed:", "edit conflict", "Ctrl+D", "Ctrl+R")
        see(COMPARE, "Disk vs draft", "Before (-): current", "After (+): draft",
            "- External wording.", "+ Original wording.", "- A --> B", "+ A --> C", "+ C --> D")
        see(ESC, "Back to editor", "C --> D")
        see(SAVE, "Save failed:", "edit conflict")
        see(RELOAD, "Discard draft and reload?")
        see(ESC, "Draft kept", "C --> D")
        assert DOC.read_bytes() == external
        history()

        DOC.rename(other)
        see(COMPARE, "Compare failed:", "C --> D")
        see(RELOAD, "Discard draft and reload?")
        see("y", "Reload failed:", "C --> D", "Unsaved")
        assert not DOC.exists()
        other.rename(DOC)

        def reapply():
            see(RELOAD, "Discard draft and reload?")
            see("y", "Reloaded", "External wording.", "A --> B", "Clean")
            see(change, "C --> D", "Unsaved")

        reapply()
        # Even an identical rename invalidates the *new* pending save.
        other.write_bytes(external)
        other.replace(DOC)
        see(SAVE, "Save failed:", "edit conflict")
        assert DOC.read_bytes() == external
        history()
        reapply()
        see(SAVE, "Saved")
    assert DOC.read_bytes() == saved and REVIEW.read_bytes() == review
    history(("before", external), ("edit", saved))


def publish():
    doc = Path(sys.argv[4])
    with editor(doc, env=browser_env) as see:
        see("Published by editor.\r\r", "Published by editor.", "Unsaved")
        see(SAVE, "Saved")


if SCENARIO == "project":
    command(sys.argv[4], error="project")
else:
    {"dispatch": dispatch, "correction": correction, "paste": paste, "discard": discard,
     "conflict": conflict, "publish": publish}[SCENARIO]()
