"""Authenticated Linux PTY client of the loopback server in access_test.go."""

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


DOCT, DIRECTORY, ROLE = sys.argv[1:]
URL = os.environ["DOCT_ORIGIN"]
TOKEN = os.environ["DOCT_TOKEN"].encode()
MODERATOR = os.environ.pop("TEST_MODERATOR", None)
LIMIT = 8
CSI = re.compile(rb"\x1b\[[0-?]*[ -/]*[@-~]")


def peer_reply():
    # Write directly to the local review so only a working subscription can
    # show the new message while the terminal user is composing a reply.
    env = os.environ.copy()
    del env["DOCT_TOKEN"], env["DOCT_ORIGIN"]
    doc = "draft notes.md"
    data = subprocess.check_output([DOCT, "threads", doc, "--json"], env=env, timeout=LIMIT)
    thread, = json.loads(data)["threads"]
    subprocess.check_call([DOCT, "reply", doc, thread["id"], "--author", "Peer",
                           "--body", "Waiting for tests"], env=env, timeout=LIMIT,
                          stdout=subprocess.DEVNULL)


def withdraw_reply():
    env = dict(os.environ, DOCT_TOKEN=MODERATOR)
    data = subprocess.check_output([DOCT, "threads", URL, "--json"], env=env, timeout=LIMIT)
    thread, = json.loads(data)["threads"]
    mid = thread["messages"][2]["id"]
    data = subprocess.check_output([DOCT, "thread", URL, thread["id"], "--json"], env=env, timeout=LIMIT)
    control = next(c for c in json.loads(data)["thread"]["controls"] if c["id"] == mid)
    subprocess.check_call([DOCT, "delete", URL, mid, "--guard", control["guard"]],
                          env=env, timeout=LIMIT, stdout=subprocess.DEVNULL)
    return mid.encode()


def review(master, child):
    output = bytearray()

    def see(keys, *markers):
        start = len(output)
        if keys:
            os.write(master, keys)
        deadline = time.monotonic() + LIMIT
        while (left := deadline - time.monotonic()) > 0 and select.select([master], [], [], left)[0]:
            output.extend(os.read(master, 16384))
            text = CSI.sub(b"", output[start:])
            if all(marker in text for marker in markers):
                return
        raise AssertionError(f"missing terminal output: {markers!r}")

    if ROLE == "denied":
        assert child.wait(timeout=LIMIT) > 0, "invalid token accepted"
    elif ROLE == "reader":
        see(b"", b"connected", b"as Lee (reader)", b"Ship it now.", b"I will check")
        see(b"x", b"Read-only")
        see(b"mE", b"Not permitted")
        see(b"\x1b", b"Cancelled")
    elif ROLE == "moderated":
        see(b"", b"connected", b"as Mina (commenter)", b"I will check")
        see(b"mnnE", b"Edit: I will check")
        see(b"\x1b[200~ the release\n" + b"unsent notes\n" * 40 + b"final note\x1b[201~", b"final note")
        mid = withdraw_reply()
        see(b"", b"Draft stale", b"[deleted]")
        with open("draft notes.md.doct.json", "rb") as review_file:
            before = review_file.read()
        see(b"\r\x1b", b"Draft kept", b"R read-only")
        see(b"R", b"read-only", mid, b"I will check the release")
        see(b"\rEduG", b"final note")
        see(b"\x1b", b"Cancelled")
        see(b"mnnu", b"No authorized undo")
        see(b"\x1b", b"Cancelled")
        with open("draft notes.md.doct.json", "rb") as review_file:
            assert review_file.read() == before, "recovery changed the moderated review"
    elif ROLE == "editor":
        see(b"", b"connected", b"as Sam (editor)", b"Ship tomorrow?")
        see(b"mP", b"Local path only")
        see(b"\x1b", b"Cancelled")
    else:
        see(b"", b"connected", b"as Mina (commenter)", b"Ship it now.")
        see(b"v$c", b"Comment:")
        see(b"Ship today?\r", b"Saved comment", b"Mina: Ship today?")
        see(b"rI will check", b"Reply:", b"I will check")
        peer_reply()
        see(b"", b"Peer: Waiting for tests")
        see(b"\r", b"Saved reply", b"Mina: I will check")
        see(b"x", b"Only editors")
        see(b"A", b"Not permitted", b"authenticated")
        see(b"D", b"Not permitted", b"editors")
        see(b"mn", b"Messages 2/3")
        see(b"E", b"Not permitted")  # The local peer's reply.
        see(b"\x1b", b"Cancelled")
        see(b"mE", b"Edit: Ship today?")
        see(b"\x15Ship tomorrow?\r", b"Saved edit", b"Ship tomorrow?")
    if ROLE != "denied":
        os.write(master, b"q")
        assert child.wait(timeout=LIMIT) == 0, "failed to quit TUI"
    while select.select([master], [], [], 0)[0]:
        output.extend(os.read(master, 16384))
    assert TOKEN not in output, "terminal disclosed a token"
    if ROLE == "denied":
        assert b"Ship" not in output and b"doct:" in output, "expected only an access error"


os.chdir(DIRECTORY)
master, slave = pty.openpty()
try:
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 140, 0, 0))
    cooked = termios.tcgetattr(slave)
    with subprocess.Popen([DOCT, "tui", URL, "--author", "Sam"], start_new_session=True,
                          stdin=slave, stdout=slave, stderr=slave,
                          preexec_fn=lambda: fcntl.ioctl(0, termios.TIOCSCTTY, 0)) as child:
        try:
            review(master, child)
            assert termios.tcgetattr(slave) == cooked, "terminal settings not restored"
        finally:
            if child.poll() is None:
                child.kill()
finally:
    os.close(slave)
    os.close(master)
