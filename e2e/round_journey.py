"""Review rounds in a real Linux terminal, driven step by step by the Go and browser journeys.

Each request is one JSON line on stdin naming a step. A step may stop at a
checkpoint, printing {"stage": ...} and waiting for one JSON line before it
continues, so the driver can act from another client at exactly that moment.
Every step ends by printing {"done": STEP}.
"""

import json
import os
import sys
from contextlib import contextmanager
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
# Importing tui enters the fixture directory and sets its own profile. Keep
# the driver's profile so the CLI, MCP, browser and terminal share one
# revision history and pass store.
PROFILE = ("HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME")
inherited = {key: os.environ.get(key) for key in PROFILE}
from tui import CSI, terminal as pty_terminal  # noqa: E402

for key, value in inherited.items():
    if value is None:
        os.environ.pop(key, None)
    else:
        os.environ[key] = value

DOC = Path(sys.argv[4])
REVIEW = Path(f"{DOC}.doct.json")
COLUMNS, ROWS = 160, 44
FRAME_END = f"\x1b[{ROWS};H".encode()
CONFIRM = "y confirm · Esc cancel"
REMOVED = "removed · not in current source"


def checkpoint(stage, **data):
    print(json.dumps(dict(stage=stage, **data)), flush=True)
    return json.loads(sys.stdin.readline())


def text(raw):
    return CSI.sub(b"", raw).decode(errors="replace")


def files():
    return DOC.read_bytes(), REVIEW.read_bytes()


@contextmanager
def terminal(*args):
    with pty_terminal(*args, columns=COLUMNS, rows=ROWS) as (read, _):
        def see(keys, *markers):
            # A proposal ID can arrive before the diff. Drain the matching
            # paint through Bubble Tea's final cursor move, even when the
            # next proposal has the same footer and it isn't repainted.
            # The input barrier synchronizes the display receipt with
            # the next guarded decision or confirmation.
            raw = read(keys, *markers, barrier=keys in ("a", "r", "y", "y\x1b"))
            while not raw.endswith(FRAME_END):
                raw.extend(read(""))
            return raw

        yield see


def changes(see, keys, *markers, at=None):
    """Open or redraw the comparison with markers, then visit every change.

    Step by the panel title: change rows also name "Change i/N". A redraw
    that keeps the title (such as t) passes the known position as at.
    """
    title = "Comparison · Change "
    if at:
        shown = text(see(keys, *markers))
        index, total = at
    else:
        shown = text(see(keys, title, *markers))
        index, total = map(int, shown.split(title, 1)[1].split()[0].split("/"))
    for _ in range(total - 1):
        index = index % total + 1
        shown += text(see("n", f"{title}{index}/{total}"))
    return shown, total


def open_proposal(see, proposal, threads):
    """Cycle threads with ] (it wraps) and their proposals with n until the
    panel shows the proposal; return what the panel showed for it."""
    for _ in range(threads):
        # Either the panel's "Proposal 1/K" or the notice "No proposals on
        # this thread"; a card's "Proposals: N" can arrive first.
        shown = text(see("p", "roposal"))
        if "Proposal 1/" not in shown and "No proposals" not in shown:
            shown = text(see("", "roposal"))
        if "No proposals" not in shown:
            assert "Proposal 1/" in shown, shown
            count = int(shown.split("Proposal 1/", 1)[1].split()[0])
            for i in range(2, count + 2):
                if proposal in shown:
                    return shown
                if i <= count:
                    shown = text(see("n", f"Proposal {i}/{count}"))
            see("\x1b", "Cancelled")
        see("]", "hreads", f"/{threads}")
    raise AssertionError(f"proposal {proposal} not reachable")


def follow(see, proposal, feedback):
    """From the focused comment to its report and proposal, then back."""
    see(">", "Evidence 1/", "original comment", "Reported addressed by", feedback)
    see("n", "Evidence 2/", "reported addressed · not verified")
    see("n", "Evidence 3/", proposal, "pending")
    see("\r", "Proposal", proposal)
    see("<", "Threads focus", feedback)


def first_pass(request):
    """A reviewer without a pass marks one, after a refused stale mark."""
    name = request["author"]
    with terminal(DOC, "--author", name) as see:
        see("", "Queue design", "Threads")
        see("O", "Comparison", "Baseline: missing", "Full current document", "Remaining work")
        see("M", "Mark reviewed?", "As " + name, "visible discussion records", CONFIRM)
        # The driver changes the inspected state: the guard shown is stale.
        checkpoint("confirming")
        before = files()
        # The watcher invalidates the inspected count rather than replacing
        # it with a count from a different observation.
        see("", "Outdated")
        see("y", "u to inspect the new state")
        assert files() == before, "refused mark wrote the source or review"
        # The header keeps "Baseline: missing"; the revision line repaints.
        see("u", "Full current document")
        see("M", "Mark reviewed?", "As " + name, CONFIRM)
        checkpoint("ready")
        see("y", "Marked reviewed")
        see("\x1b", "Threads")


def image_pass(request):
    """Compare with launch evidence, but only mark if the file still matches."""
    before = files()
    with terminal(DOC, "--author", "Jo", "--asset", "map.svg") as see:
        see("", "Map review", "Threads")
        if request.get("stale"):
            checkpoint("launched")
            see("O", "Baseline: available", "Image map.svg · changed", "Remaining work", "needs_response")
        else:
            see("O", "Baseline: missing", "Remaining work")
        see("M", "Mark reviewed?", CONFIRM)
        if request.get("stale"):
            see("y", "Mark refused", "reopen")
        else:
            see("y", "Marked reviewed")
        see("\x1b", "Threads")
        assert files() == before, "image mark wrote the source or review"


def inspect_round(request):
    """Compare since the pass in rendered and raw form, then follow evidence both ways."""
    before = files()
    with terminal(DOC, "--author", request["author"]) as see:
        see("", "Queue design", "Threads")
        rendered, total = changes(see, "O", "Baseline: available", "Pass: durable · doct round")
        for marker in [REMOVED, "· changed", *request["rendered"]]:
            assert marker in rendered, f"comparison lacks {marker!r}: {rendered!r}"
        raw, _ = changes(see, "t", "- bytes ", at=(total, total))
        for marker in ["- bytes ", "+ bytes ", *request["raw"]]:
            assert marker in raw, f"raw comparison lacks {marker!r}: {raw!r}"
        full = text(see("F", request["current"]))
        assert REMOVED not in full, "full document shows removed text"
        see("\x1b", "Threads")

        # The first thread in review order, focused on opening, carries Jo's
        # addressed comment.
        evidence = request["evidence"]
        see("\t", "Threads focus 1/")
        follow(see, evidence["suggestion"], evidence["feedback"])
        see("\x1b", "Threads")
        assert files() == before, "inspection wrote files"


def race_decision(request):
    """Lose an acceptance to an external save, then inspect and decide again."""
    proposal = request["suggestion"]
    with terminal(DOC, "--author", request["author"]) as see:
        see("", "Queue design", "Threads 1/")
        assert "a Accept" in open_proposal(see, proposal, request["threads"])
        see("a", "Accept proposal?", CONFIRM)
        checkpoint("confirming")
        before = files()
        see("", "Action stale")
        see("y\x1b", "Cancelled")
        assert files() == before, "stale acceptance wrote files"
        see("p", proposal, "stale", "r Reject")
        see("r", "Reject proposal?", CONFIRM)
        see("y", "Saved reject")


def browser_decisions(request):
    """Jo marks locally, follows evidence and decides two proposals in one session."""
    with terminal(DOC, "--author", "Jo") as see:
        see("", "Queue design", "Threads")
        see("O", "Comparison", "Baseline: missing", "Full current document", "Remaining work")
        see("M", "Mark reviewed?", "As Jo", CONFIRM)
        see("y", "Marked reviewed")
        see("\x1b", "Threads")
        # Meanwhile the agent proposes two edits on B, then the writer saves C.
        proposals = checkpoint("marked")
        # Reopening compares Jo's durable pass directly with C.
        rendered, _ = changes(see, "O", "Baseline: available")
        for marker in request["rendered"]:
            assert marker in rendered, f"comparison lacks {marker!r}: {rendered!r}"
        see("\x1b", "Threads")
        early, reject = proposals["early"], proposals["reject"]
        see("\t", "Threads focus 1/")
        follow(see, early, request["feedback"])
        # The proposal made before the save stays stale; nothing rebases it.
        assert "stale" in open_proposal(see, early, request["threads"])
        before = files()
        see("a", "Cannot accept stale")
        see("\x1b", "Cancelled")
        assert files() == before, "a stale proposal was applied"
        # After inspection the agent proposes afresh on the current text.
        accept = checkpoint("inspected")["accept"]
        # The focused card counts it once the terminal reloads; the panel
        # below proves its ID.
        see("", "Proposals: 2")
        shown = open_proposal(see, accept, request["threads"])
        assert "pending" in shown and "a Accept" in shown, shown
        see("a", "Accept proposal?", CONFIRM, "Accept · write source")
        see("y", "Saved accept")
        checkpoint("accepted")
        assert "applied at " in open_proposal(see, accept, request["threads"])
        see("\x1b", "Cancelled")
        assert "r Reject" in open_proposal(see, reject, request["threads"])
        see("r", "Reject proposal?", CONFIRM, "Reject · source unchanged")
        see("y", "Saved reject")


STEPS = dict(first_pass=first_pass, inspect_round=inspect_round, race_decision=race_decision,
             browser_decisions=browser_decisions, image_pass=image_pass)

for line in sys.stdin:
    request = json.loads(line)
    STEPS[request["step"]](request)
    print(json.dumps(dict(done=request["step"])), flush=True)
