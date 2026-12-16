"""Run doct on a controlling PTY. Forward its bytes unchanged to xterm.js."""

import errno
import fcntl
import json
import os
import select
import signal
import struct
import sys
import termios


def resize(fd, cols, rows):
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack('HHHH', rows, cols, 0, 0))


def relay(master):
    pending = b''
    while True:
        ready, _, _ = select.select([master, 0], [], [])
        if master in ready:
            try:
                output = os.read(master, 65536)
            except OSError as err:
                if err.errno != errno.EIO:
                    raise
                return  # Linux PTY hangup.
            if not output:
                return
            sys.stdout.buffer.write(output)
            sys.stdout.buffer.flush()
        if 0 in ready:
            data = os.read(0, 65536)
            if not data:
                os.kill(pid, signal.SIGKILL)  # Parent closed before normal quit.
                return
            commands = (pending + data).split(b'\n')
            pending = commands.pop()
            for command in commands:
                value = json.loads(command)
                if isinstance(value, list):
                    resize(master, *value)
                else:
                    keys = value.encode()
                    while keys:
                        keys = keys[os.write(master, keys):]


cols, rows, *argv = sys.argv[1:]
master, slave = os.openpty()
resize(slave, int(cols), int(rows))
pid = os.fork()
if not pid:
    os.close(master)
    os.setsid()
    fcntl.ioctl(slave, termios.TIOCSCTTY, 0)
    for fd in range(3):
        os.dup2(slave, fd)
    os.close(slave)
    os.execv(argv[0], argv)
os.close(slave)
try:
    relay(master)
finally:
    os.close(master)
    _, status = os.waitpid(pid, 0)
sys.exit(os.waitstatus_to_exitcode(status))
