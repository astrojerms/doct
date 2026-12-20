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
from contextlib import ExitStack, contextmanager
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from pty_wait import draft_quit_code, wait_terminal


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


def moderate(op):
    env = dict(os.environ, DOCT_TOKEN=MODERATOR)
    data = subprocess.check_output([DOCT, "threads", URL, "--json"], env=env, timeout=LIMIT)
    thread, = json.loads(data)["threads"]
    target = thread["id"] if op == "delete-thread" else thread["messages"][2]["id"]
    data = subprocess.check_output([DOCT, "thread", URL, thread["id"], "--json"], env=env, timeout=LIMIT)
    control = next(c for c in json.loads(data)["thread"]["controls"] if c["id"] == target)
    subprocess.check_call([DOCT, op, URL, target, "--guard", control["guard"]],
                          env=env, timeout=LIMIT, stdout=subprocess.DEVNULL)
    return target.encode()


def check_profile():
    # TestAccessTUI points every user directory at a dedicated empty home.
    assert not any(p.is_file() for p in Path.home().rglob("*")), "protected data persisted to profile"


@contextmanager
def protected_server(addr="127.0.0.1:0"):
    # Restart on the same origin without the commenter's credential.
    args = [DOCT, "serve", "draft notes.md", "--addr", addr, "--access", os.environ["TEST_ACCESS"],
            "--cert", os.environ["TEST_CERT"], "--key", os.environ["TEST_KEY"]]
    with subprocess.Popen(args, stdout=subprocess.PIPE) as proc:
        try:
            assert select.select([proc.stdout], [], [], LIMIT)[0], "protected server did not start"
            origin = proc.stdout.readline().decode().strip()
            assert origin.startswith("https://127.0.0.1:")
            yield origin
        finally:
            if proc.poll() is None:
                proc.terminate()
                assert proc.wait(timeout=LIMIT) == 0


def review(master, child):
    output = bytearray()
    quit_key = b"q"

    def see(keys, *markers):
        start = len(output)
        if keys:
            os.write(master, keys)
        deadline = time.monotonic() + LIMIT
        while (left := deadline - time.monotonic()) > 0 and select.select([master], [], [], left)[0]:
            output.extend(os.read(master, 16384))
            text = CSI.sub(b"", output[start:])
            if all(marker in text for marker in markers):
                return text
        raise AssertionError(f"missing terminal output: {markers!r}")

    if ROLE == "denied":
        assert wait_terminal(child, master, LIMIT, output) > 0, "invalid token accepted"
    elif ROLE == "reader":
        see(b"", b"connected", b"as Lee (reader)", b"Ship it now.", b"I will check")
        see(b":reply", b"No commands")
        see(b"\x1b", b"Document")
        see(b":search\r", b"Search:")
        see(b"tomorrow\r", b"Match 1/1")
        see(b"x", b"Read-only")
        see(b"mE", b"Not permitted")
        see(b"\x1b", b"Cancelled")
    elif ROLE == "questions":
        see(b"", b"as Sam (editor)", b"@bot")
        see(b"=bot\r", b"Saved assign", b"Assigned to bot")
        see(b"Qbot\r", b"Question:")
        see(b"Which tests?\r", b"Saved request")
        see(b"QMina\r", b"Question:")
        see(b"Ready now?\r", b"Saved request")
    elif ROLE == "answer":
        see(b"", b"as Mina (commenter)", b"Tests passed")
        see(b"I", b"Notifications", b"request", b"Ready now?")
        see(b"\r", b"Threads focus")
        see(b"m", b"Request to Mina", b"a Approve")
        see(b"a", b"Approve:")
        see(b"Timing checked\r", b"Saved approve")
        see(b"+later\r", b"Saved suggest")
    elif ROLE in ("inspect", "handoff"):
        reader = ROLE == "inspect"
        see(b"", b"as Lee (reader)" if reader else b"as Sam (editor)", b"Timing checked")
        if not reader:
            see(b"I", b"reply", b"Approved")
            see(b"n", b"response", b"complete", b"Tests passed")
            see(b"n", b"approve", b"Timing checked")
            see(b"\x1b", b"Cancelled")
        # Following evidence is read-only for every role and returns to the card.
        see(b">", b"Evidence 1/", b"original comment")
        see(b"n", b"pending")
        see(b"<", b"Threads focus", b"Timing checked")
        view = see(b"p", b"Proposal 1/2", "pending · ".encode(), b"Proposed by [agent] bot", b"local editor", b'+ "**this**"', b"Enter thread")
        assert b"a Accept" not in view
        assert (b"r Reject" in view) == (not reader)
        see(b"a", b"Not permitted")
        see(b"y\x1b", b"Cancelled")
        see(b"pn", b"Proposal 2/2", b"Proposed by Mina", b'+ "later"')
        see(b"r", b"Not permitted" if reader else b"Reject proposal?")
        see(b"\x1b", b"Cancelled")
    elif ROLE == "publish":
        see(b"", b"as Jo (editor)", b"Timing checked")
        see(b"S", b"Summary 1/4", b"complete", b"[agent] bot", b"Tests passed")
        see(b"n", b"approve", b"Timing checked")
        see(b"n", b"pending", b"Proposed by [agent] bot")
        see(b"\r", b"Proposal 1/2", b"bytes [5,11)", b'- "**it**"', b'+ "**this**"', b"a Accept")
        see(b"a", b"Accept proposal?", b"y confirm")
        see(b"y", b"Saved accept")
    elif ROLE == "lose-write":
        see(b"", b"as Jo (editor)", b"Timing?")
        see(b"p", b"a Accept", b'+ "Delay"')
        see(b"a", b"Accept proposal?", b"y confirm")
        Path(os.environ["TEST_ACCESS"]).unlink()
        see(b"y", b"doct:", b"access denied")
        assert wait_terminal(child, master, LIMIT, output) > 0, "revoked editor stayed connected"
    elif ROLE == "first-highlight":
        see(b"", b"connected", b"as Mina (commenter)", b"No threads yet")
        see(b"v$cPrivate before init", b"Comment: Private before init")
        Path("draft notes.md").write_text("Same words: Ship **it** now.\n")
        see(b"", b"Draft stale")
        see(b"\x1b", b"Draft kept")
        see(b"g0vH", b"Saved highlight")
        before = Path("draft notes.md.doct.json").read_bytes()
        see(b"R", b"read-only", b"Private before init")
        see(b"\rrEduy\x1b", b"Cancelled")
        see(b"g0vc\r", b"Message cannot be blank")
        see(b"\x1b", b"Cancelled")
        see(b"r\r", b"Message cannot be blank")
        see(b"\x1b", b"Cancelled")
        see(b"B", b"No saved drafts")
        see(b":read kept\r", b"read-only", b"Private before init")
        see(b"\x1b", b"Cancelled")
        assert Path("draft notes.md.doct.json").read_bytes() == before, "kept comment changed the review"
        warning = see(b"q", b"Unsaved draft text will be lost.", b" to discard")
        quit_key = draft_quit_code(warning)
    elif ROLE == "after-highlight":
        see(b"", b"connected", b"as Mina (commenter)", b"attached")
        see(b"R", b"No kept drafts")
        see(b"B", b"No saved drafts")
    elif ROLE in ("removed", "replaced", "revoked"):
        see(b"", b"connected", b"as Mina (commenter)", b"Opening")
        see(b"rPrivate first line", b"Reply: Private first line")
        see(b"\x1b[200~\n" + b"reply notes\n" * 40 + b"private last line\x1b[201~", b"private last line")
        sidecar = Path("draft notes.md.doct.json")
        original = sidecar.read_bytes()
        if ROLE == "removed":
            sidecar.unlink()
            see(b"", b"No threads yet", b"Draft stale", b"Esc read-only")
        else:
            replacement = json.loads(original)
            replacement["document_id"] += "-replacement"
            incoming = sidecar.with_suffix(".incoming")
            incoming.write_text(json.dumps(replacement))
            incoming.replace(sidecar)
            see(b"", b"Draft stale", b"Esc read-only")
        see(b"\r\x1b", b"read-only", b"Private first line", b"Esc dismiss")
        see(b"\rrEudyPG", b"private last line")
        check_profile()
        if ROLE == "revoked":
            servers.close()
            access = Path(os.environ["TEST_ACCESS"])
            policy = access.read_bytes()
            users = json.loads(policy)["users"]
            access.write_text(json.dumps({"users": [u for u in users if u["role"] != "commenter"]}))
            restarted = servers.enter_context(protected_server(URL.removeprefix("https://")))
            assert restarted == URL
            see(b"", b"doct:", b"access denied")
            assert wait_terminal(child, master, LIMIT, output) > 0, "terminal survived credential rejection"
            servers.close()
            access.write_bytes(policy)
        else:
            see(b"g", b"Private first line")
            see(b"\x1b", b"Dismissed")
            see(b"R", b"No kept drafts")
            see(b"B", b"No saved drafts")
            see(b"vc\r" if ROLE == "removed" else b"]r\r", b"Message cannot be blank")
            see(b"\x1b", b"Cancelled")
            if ROLE == "removed":
                assert not sidecar.exists(), "inspection initialized a review"
                sidecar.write_bytes(original)
            else:
                assert json.loads(sidecar.read_bytes()) == replacement, "inspection changed the review"
    elif ROLE == "after-loss":
        see(b"", b"connected", b"as Mina (commenter)", b"Opening")
        see(b"R", b"No kept drafts")
        see(b"B", b"No saved drafts")
    elif ROLE == "private":
        see(b"", b"as Mina (commenter)", b"I will check")
        see(b"rVolatile response", b"Reply: Volatile response")
        check_profile()
        warning = see(b"\x03", b"Unsaved draft text will be lost.", b" to discard")
        quit_key = draft_quit_code(warning)
    elif ROLE == "returning":
        see(b"", b"as Mina (commenter)", b"I will check")
        see(b"B", b"No saved drafts")
        see(b"rAnother", b"Reply: Another")
        see(b"\x1b", b"Cancelled")
    elif ROLE == "moderated":
        see(b"", b"connected", b"as Mina (commenter)", b"I will check")
        see(b"mnnE", b"Edit: I will check")
        # Insert between two parts of the prefill, then hide the discussion.
        see(b"\x1b[D" * 5 + b"\x1b[200~the release\n" + b"unsent notes\n" * 40 +
            b"final note\x1b[201~", "final note▏check".encode())
        see(b"\x0c", b"Focus")
        see(b"\x0c", b"Reader")
        mid = moderate("delete")
        see(b"", b"Draft stale")
        withdrawn = len(output)
        see(b"\x0c", b"Review", b"[deleted]")
        with open("draft notes.md.doct.json", "rb") as review_file:
            before = review_file.read()
        see(b"\r\x1b", b"Draft kept", b"R read-only")
        see(b"R", b"read-only", mid, b"the release")
        see(b"\rEduG", b"final note")
        see(b"\x1b", b"Cancelled")
        see(b"mnnu", b"No authorized undo")
        see(b"\x1b", b"Cancelled")
        with open("draft notes.md.doct.json", "rb") as review_file:
            assert review_file.read() == before, "recovery changed the moderated review"
        see(b"rPrivate beginning", b"Reply: Private beginning")
        see(b"\x1b[200~\n" + b"reply notes\n" * 40 + b"private end\x1b[201~", b"private end")
        tid = moderate("delete-thread")
        see(b"", b"Draft stale", b"No threads yet")
        before = Path("draft notes.md.doct.json").read_bytes()
        see(b"\r\x1b", b"Draft kept", b"R read-only")
        see(b"R", b"read-only", tid, b"Private beginning")
        see(b"\rrEduG", b"private end")
        see(b"p", mid, b"the release")
        see(b"n", b"Private beginning")
        see(b"\x1b", b"Cancelled")
        assert Path("draft notes.md.doct.json").read_bytes() == before, "stale reply changed the review"
        warning = see(b"q", b"Unsaved draft text will be lost.", b" to discard")
        quit_key = draft_quit_code(warning)
    elif ROLE == "reconnected":
        see(b"", b"as Mina (commenter)", b"No threads yet")
        see(b"R", b"No kept drafts")
        see(b"B", b"No saved drafts")
    elif ROLE == "editor":
        see(b"", b"connected", b"as Sam (editor)", b"Ship tomorrow?")
        see(b"mP", b"Local path only")
        see(b"\x1b", b"Cancelled")
    else:
        see(b"", b"connected", b"as Mina (commenter)", b"Ship it now.")
        see(b"v$c", b"Comment:")
        see(b"Ship today?\r", b"Saved comment", "Mina · ".encode(), b"Ship today?")
        see(b"rI will check", b"Reply:", b"I will check")
        peer_reply()
        see(b"", "Peer · ".encode(), b"Waiting for tests")
        see(b"\r", b"Saved reply", "Mina · ".encode(), b"I will check")
        see(b"x", b"Only editors")
        see(b"A", b"Not permitted", b"signed-in account")
        see(b"D", b"Not permitted", b"editors")
        see(b"mn", b"Messages 2/3")
        see(b"E", b"Not permitted")  # The local peer's reply.
        see(b"\x1b", b"Cancelled")
        see(b"mE", b"Edit: Ship today?")
        see(b"\x15Ship tomorrow?\r", b"Saved edit", b"Ship tomorrow?")
    if ROLE not in ("denied", "revoked", "lose-write"):
        os.write(master, quit_key)
        assert wait_terminal(child, master, LIMIT, output) == 0, "failed to quit TUI"
    assert TOKEN not in output, "terminal disclosed a token"
    check_profile()
    if ROLE != "private":
        assert b"Volatile response" not in output, "another login inherited a protected draft"
    if ROLE == "after-highlight":
        assert b"Private before init" not in output, "new login inherited kept text"
    if ROLE == "after-loss":
        assert b"Private first line" not in output and b"private last line" not in output
    if ROLE == "moderated":
        recovered = CSI.sub(b"", output[withdrawn:]).replace("▏".encode(), b"")
        assert b"I will" not in recovered and b"final notecheck" not in recovered, "withdrawn prefill recovered"
    if ROLE == "reconnected":
        assert b"Private beginning" not in output and b"private end" not in output
    if ROLE == "denied":
        assert b"Ship" not in output and b"doct:" in output, "expected only an access error"


os.chdir(DIRECTORY)
master, slave = pty.openpty()
servers = ExitStack()
try:
    if ROLE == "revoked":
        URL = os.environ["DOCT_ORIGIN"] = servers.enter_context(protected_server())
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
    servers.close()
    os.close(slave)
    os.close(master)
