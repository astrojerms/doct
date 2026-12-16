"""Exercise opt-in presence through a real doct terminal and live listener."""

import os
import select
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from tui import CSI, LIMIT, SCENARIO, terminal


TARGET = sys.argv[4]
ESC = "\x1b"


def confirm(see, name, protected=False):
    markers = () if protected else ("Unverified",)
    return see(":Join presence\r", "Join presence?", "y join", "Name: " + name,
               "Visible to participants", "in this document", *markers)


def join(see, name, *others):
    confirm(see, name)
    return see("y", "Live participants", "Joined", "You: " + name, "Unverified", *others,
               barrier=True)


def consent():
    with terminal(TARGET) as (see, _):
        see("", "connected", "First passage.")
        see("?", "Keyboard help", "Join presence", "y to join")
        see(ESC, "Document")
        confirm(see, "Jo")
        # Auto-repeat, Ctrl+J and a bracketed paste must leave Esc free to cancel.
        see("\r\r\n\x1b[200~y\x1b[201~" + ESC, "Cancelled", split_at=1, barrier=True)
        see("v$cStill reviewing\r", "Saved comment")
    with terminal(TARGET) as (see, _):
        see("", "connected", "Still reviewing")
        see(":Live participants", "No commands")
        see(ESC, "Document")


def local():
    for args, workspace in [((TARGET,), None), ((), ".")]:
        with terminal(*args, workspace=workspace) as (see, _):
            if workspace:
                see("", "Workspace · Tree")
                see("\r", "Keep one worker")
            else:
                see("", "local", "Keep one worker")
            see(":presence", "No commands")
            see(ESC, "Document")


def narrow():
    with terminal(TARGET) as (see, _):
        see("", "connected", "Earlier")
        see("\t", "Threads focus 1/2")
        see("]", "Threads focus 2/2")
        join(see, "Jo", "Peer15")
        # Force a fresh, single-pane frame. Read every row across the two
        # overlapping pages rather than matching names left in wide output.
        first = see("", "Live participants 1/17", "You: Jo", "Unverified", "Peer08", resize=(12, 42))
        last = see("j" * 16, "• You: Eve", "Peer15")
        rows = CSI.sub(b"", first + last).decode(errors="replace")
        assert all(f"Peer{i:02d}" in rows for i in range(1, 16)), rows
        assert "Lee" not in rows, "listed a past author"
        see("k" * 16, "You: Jo")
        see(ESC, "Threads focus 2/2", "Later")
        see(":Live participants\r", "Live participants 1/17", "You: Jo")
        see(ESC, "Threads focus 2/2")
        see(":Leave presence\r", "Left presence")
        see("rSame target", "Reply: Same target")
        see("\r", "Saved reply")


def leave():
    with terminal(TARGET) as (see, _):
        see("", "connected", "Earlier")
        join(see, "Jo")
        see(ESC, "Document focus")
        see("rOnly once\r", "Refresh failed", "F8 leave", ":Leave presence")
        commands = see(":", "Leave presence")
        assert b"Join presence" not in commands and b"Reply" not in commands
        see("\x1b[19~", "Leave unconfirmed", "renewal stopped")


def reconnect():
    with terminal(TARGET) as (see, _):
        see("", "connected", "First passage.")
        join(see, "Jo", "Departing")
        see("", "Disconnected")
        waiting = see("", "Disconnected", resize=(16, 60))
        assert b"Departing" not in waiting, "stale list during outage"
        fresh = see("", "Joined", "Arriving", "You: Jo", "Live participants 1/2")
        assert b"Departing" not in fresh, "departed reviewer restored"
        see(ESC, "First passage.")
        # Quit without explicitly leaving. Go checks the next live list.


def protected():
    revoke = SCENARIO == "revoke"
    exit_args = dict(quit_keys=None, expected_status=1) if revoke else {}
    with terminal(TARGET, "--author", "Alias", forbidden=(os.environ["DOCT_TOKEN"],),
                  **exit_args) as (see, _):
        see("", "connected", "as Mina (commenter)")
        prompt = confirm(see, "Mina", protected=True)
        joined = see("y", "Live participants", "Joined", "You: Mina", barrier=True)
        assert b"Alias" not in prompt + joined and b"Unverified" not in joined
        if revoke:
            access = Path(os.environ["TEST_ACCESS"])
            removed = access.with_suffix(".removed")
            access.rename(removed)
            try:
                see("", "access denied")
            finally:
                removed.rename(access)
        else:
            see(ESC, "Ship it now.")
    assert not any(p.is_file() for p in Path.home().rglob("*")), "protected state persisted"


def browser():
    def sync(state, command):
        print(state, flush=True)
        assert select.select([sys.stdin], [], [], LIMIT * 3)[0], "browser did not respond"
        assert sys.stdin.readline().strip() == command

    name, peer = sys.argv[5:]
    with terminal(TARGET, "--author", name, credentials={"DOCT_ORIGIN": "", "DOCT_TOKEN": ""}) as (see, _):
        see("", "connected", "Lee")
        prompt = confirm(see, name)
        # Scroll back after two separate Enter reads to get a fresh frame
        # proving we're still on the disclosure, not a participant list.
        see("", "j/k scroll", resize=(5, 60))
        see("j", "y join", barrier=True)
        back = see("\r\rk", "Name: " + name, "j/k scroll", split_at=1, barrier=True)
        ready = see("j", "y join", barrier=True)
        assert peer.encode() not in prompt + back + ready, "participant shown before joining"
        sync("unjoined", "join")
        see("y", "Live participants", "Joined", "You: " + name, peer, barrier=True)
        frame = see("", "Live participants 1/2", "You: " + name, peer, resize=(16, 60))
        assert b"Lee" not in frame, "past author shown as present"
        sync("joined", "quit")
        see(ESC, "Document focus")


{"consent": consent, "local": local, "narrow": narrow, "reconnect": reconnect, "leave": leave,
 "revoke": protected, "restore": protected, "browser": browser}[SCENARIO]()
