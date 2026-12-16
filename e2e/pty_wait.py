"""Shutdown for Linux PTY fixtures that keep the slave open to verify termios."""

import os
import select
import subprocess
import time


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
