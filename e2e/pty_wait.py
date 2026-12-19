"""Shutdown for Linux PTY fixtures that keep the slave open to verify termios."""

import os
import re
import select
import subprocess
import time


def send_input_prefix(master, slave, prefix, timeout):
    os.write(master, prefix)
    # Wait until the raw slave's input queue has been read.
    deadline = time.monotonic() + timeout
    while select.select([slave], [], [], 0)[0]:
        if time.monotonic() >= deadline:
            raise AssertionError("terminal did not read input prefix")
        os.sched_yield()


def input_barrier(master, slave, timeout):
    # Dispatch two inert events in separate reads after receiving a decision
    # frame, so the renderer can finish publishing its output receipt.
    for _ in range(2):
        send_input_prefix(master, slave, b"\x07", timeout)


def draft_quit_code(text):
    match = re.search(rb"Type ([0-9]{6}) to discard", text)
    assert match, f"missing discard code in {text!r}"
    return match[1]


def wait_terminal(child, master, timeout, output):
    # A pending repaint can exceed the PTY queue and block the child on write.
    # Watch its exit too: with our copy of the slave open we won't get EOF.
    deadline = time.monotonic() + timeout
    exited = os.pidfd_open(child.pid)
    try:
        while (left := deadline - time.monotonic()) > 0:
            ready = select.select([master, exited], [], [], left)[0]
            if not ready:
                break
            # Check once more after observing exit, including when both fds fired.
            if exited in ready and not select.select([master], [], [], 0)[0]:
                return child.wait(timeout=0)
            output.extend(os.read(master, 32768))
        raise subprocess.TimeoutExpired(child.args, timeout)
    finally:
        os.close(exited)
