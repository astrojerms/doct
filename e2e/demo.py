"""Time a first review with an installed doct: python3 -I -B e2e/demo.py /path/to/doct."""

import json
import os
import platform
import re
import select
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from presentation import LIMIT, SEND, queue, terminal


binary, = sys.argv[1:]
binary = Path(binary).resolve(strict=True)
author, quote, body = "Jo", "30 seconds", "Why wait that long?"


def cli(*args):
    return json.loads(subprocess.check_output([binary, *args, "--json"], timeout=LIMIT))


def terminal_url(server):
    # Use the printed command without handing any of its output to a shell.
    deadline = time.monotonic() + LIMIT
    output = bytearray()
    while (left := deadline - time.monotonic()) > 0 and select.select([server.stdout], [], [], left)[0]:
        chunk = os.read(server.stdout.fileno(), 4096)
        if not chunk:
            break
        output.extend(chunk)
        match = re.search(rb"^Terminal: doct tui (http://127\.0\.0\.1:\d+)\n", output, re.MULTILINE)
        if match:
            return match[1].decode()
    raise AssertionError(f"missing terminal command from doct demo: {output!r}")


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve() / "home"
    home.mkdir(mode=0o700)
    os.environ.update(HOME=str(home), XDG_CONFIG_HOME=str(home), XDG_STATE_HOME=str(home))
    for key in ("DOCT_AUTHOR", "DOCT_TOKEN", "DOCT_ORIGIN"):
        os.environ.pop(key, None)
    work = home.parent / "empty"
    work.mkdir(mode=0o700)
    os.chdir(work)

    started = time.monotonic()
    with subprocess.Popen([binary, "demo"], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as server:
        try:
            url = terminal_url(server)
            session, = cli("sessions")["sessions"]
            doc = Path(session["path"])
            source = doc.read_bytes()
            start = source.index(quote.encode())
            end = start + len(quote.encode())
            with terminal(binary, url, "") as see:
                see("", "connected", "0 unsent", "Retry failed jobs after 30 seconds.")
                see("A", "Reviewer:")
                see("\x15" + author + "\r", "Reviewer " + author)
                see("/" + quote + "\r", f"Match 1/1 · bytes [{start},{end})")
                see("v" + "l" * (len(quote) - 1), "Selection")
                queue(see, body)
                see("V", "Review preview", quote, body, SEND)
                assert cli("threads", doc)["threads"] == []
                assert cli("feedback", session["review_id"])["events"] == []

                see("s", "Review sent", "0 unsent")
                feedback = cli("feedback", session["review_id"])
                assert feedback["cursor"] == 1 and not feedback["finished"], feedback
                event, = feedback["events"]
                assert (event["event"], event["author"]) == ("review.submitted", author), event
                comment, = event["comments"]
                assert (comment["quote"], comment["body"]) == (quote, body), comment
                assert not comment["stale"] and (comment["start"], comment["end"]) == (start, end), comment
                elapsed = time.monotonic() - started
        finally:
            server.send_signal(signal.SIGINT)
            try:
                status = server.wait(timeout=LIMIT)
            except subprocess.TimeoutExpired:
                server.kill()
                raise
            assert status == 0, status

    saved = cli("threads", doc)
    assert saved["document_id"] == session["document_id"] and saved["revision"] == event["revision"], saved
    thread, = saved["threads"]
    assert (thread["id"], thread["original_quote"]) == (comment["thread_id"], quote), thread
    assert thread["location"] == dict(state="attached", start=start, end=end), thread
    message, = thread["messages"]
    assert (message["id"], message["author"], message["body"]) == (comment["message_id"], author, body), message
    assert doc.read_bytes() == source, "the review changed the sample Markdown"
    print(f"Automated doct demo → Linux PTY ({platform.machine()}) → first saved inline comment: "
          f"{elapsed:.3f}s (target <60s)")
