"""Immediate keyboard discussions, including a handoff from the browser journey."""

import hashlib
import os
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from tui import CSI, DOC, REVIEW, SCENARIO, cli, terminal


ESC = "\x1b"
ROUTE = "A[Run] --> B[Run]"
CORNER = "6250,0,3750,4000"


def label(target):
    kind = target["kind"]
    if kind == "region":
        coords = ",".join(str(target["rect"][k]) for k in ("x", "y", "width", "height"))
        return f"Target: region {coords}"
    return "Target: " + kind + (" " + target["element"] if "element" in target else "")


def inspect(see, url, tid):
    # The CLI and message panel must agree on the whole binding, not just the label.
    result = cli("thread", url, tid)
    thread = result["thread"]
    where, original = thread["location"], thread["anchor"]
    parent = thread["target"]["artifact"]
    start = original["start"]
    markers = [f'Thread "{tid}"', label(thread["target"]), f"Artifact: {parent['kind']} {parent['key']}",
               f"Original bytes [{start},{start + len(original['quote'].encode())})",
               "Original revision " + original["revision"], "Current revision " + result["revision"],
               "Current: " + where["state"]]
    if image := thread["target"].get("image"):
        markers.extend([image["path"], image["sha256"]])
    if where["state"] == "attached":
        markers.extend([f"Current bytes [{where['start']},{where['end']})", "Around:"])
    else:
        markers.append(where["reason"])
        assert "start" not in where and "end" not in where, where
    details = CSI.sub(b"", see("m", *markers))
    screen = CSI.sub(b"", see(ESC, "Cancelled"))
    if where["state"] != "attached":
        assert b"Current bytes [" not in details and "›".encode() not in screen
        assert not re.search(rb"(?m)^ *\[\d+\] ", screen), screen
    return thread


def reply(see, body):
    see("r", "Reply:")
    see(body + "\r", "Saved reply", body)


def replace_source(source):
    saved = DOC.with_suffix(".new")
    saved.write_text(source)
    saved.replace(DOC)


def discussion(url):
    source = DOC.read_text()
    flow, sequence = cli("artifacts", DOC)["artifacts"]
    choices = [item for parent in (flow, sequence) for item in (parent, *parent["elements"])]
    edge, = [e for e in flow["elements"] if e["kind"] == "edge"]
    node, = [e for e in flow["elements"] if e["kind"] == "node" and e["key"] == "B"]
    worker, = [e for e in sequence["elements"] if e["kind"] == "participant" and e["key"] == "W"]

    def choose(choice):
        # Compare both the identity and the readable direction/alias in the picker.
        for i, item in enumerate(choices, 1):
            see("Y" if i == 1 else "n", f"Targets {i}/{len(choices)}", label(item["target"]), item["description"])
            if item is choice:
                break
        see("\r", "Comment:")

    questions = [(edge, "Which route?"), (node, "Second run?"), (flow, "Whole design?"),
                 (worker, "Which worker?")]
    with terminal(DOC, columns=190, rows=40) as (see, _):
        initial = see("", "local", "Flowchart · t source", "Run", "Sequence diagram · t source", "Worker")
        assert ROUTE.encode() not in CSI.sub(b"", initial)
        see("?", "Keyboard help", "Y", "Targets")
        see(ESC, "Document")
        for choice, body in questions:
            choose(choice)
            if choice is edge:
                assert not REVIEW.exists(), "discovery initialized the review"
            see(body + "\r", "Saved comment", body)
        # The same full line remains independently selectable in raw mode.
        see("t", "local · raw", ROUTE)
        see("g" + "j" * source.splitlines().index(ROUTE) + "0v$c", "Comment:")
        see("Literal spelling?\r", "Saved comment")

    threads = cli("threads", url)["threads"]
    expected = [(choice["target"], body) for choice, body in questions] + [(None, "Literal spelling?")]
    assert [(t.get("target"), t["messages"][0]["body"]) for t in threads] == expected
    first, second, whole, participant, text = threads
    assert first["anchor"]["quote"] == second["anchor"]["quote"] == text["anchor"]["quote"] == ROUTE
    assert "flowchart LR" in whole["anchor"]["quote"] and "participant W" in participant["anchor"]["quote"]
    assert DOC.read_text() == source
    before = REVIEW.read_bytes()
    rerouted = "A[Run] --> B[Again]"
    moved = source.replace("flowchart LR", "flowchart TD").replace(ROUTE, rerouted)
    moved = "# Revised plan\n\n" + moved.replace("%% edge: retry", "B --> Q[Done]\n%% edge: retry")
    with terminal(url, "--author", "Sam", columns=190, rows=40, quit_draft=True) as (see, _):
        see("", "connected", label(edge["target"]), "Which route?")
        for thread in threads[1:4]:
            see("]", label(thread["target"]), thread["messages"][0]["body"])
            inspect(see, url, thread["id"])
        # The text discussion reveals its hidden source; return to the
        # drawing before selecting the edge on the very same statement.
        see("]", "Literal spelling?", "connected · raw", ROUTE)
        see("t", "connected · rendered", "Flowchart · t source")
        see("]", label(edge["target"]), "Which route?")
        choose(edge)
        see("Not reviewed", "Comment: Not reviewed")
        replace_source(moved)
        see("", "stale", "Again", "Done")
        see("\r!", "Not reviewed!")
        see(ESC, "Draft kept")
        assert REVIEW.read_bytes() == before

        see("t", "connected · raw", rerouted)
        # Jump from a different statement, not the node sharing the edge's bytes.
        see("[", "Literal spelling?")
        # The sidebar also quotes the statement. Wait for the complete source row.
        gutter = re.compile(r"(?m)^ *\[1\] +" + re.escape(rerouted) + r" +│")
        see("]", "Which route?", "[1] Threads 1/5", gutter)
        moved_thread = inspect(see, url, first["id"])
        start = moved.encode().index(rerouted.encode())
        assert moved_thread["location"] == dict(state="attached", start=start, end=start + len(rerouted))
        assert moved_thread["anchor"] == first["anchor"] and moved_thread["target"] == edge["target"]
        see("\t", "Threads focus")
        see("", "Threads focus", label(edge["target"]), "Which route?", resize=(18, 42))
        see("rRetry after timeout", "Reply: Retry after timeout")
        see("", "Document", "Reply: Retry after timeout", resize=(40, 190))
        see("\r", "Saved reply", "Retry after timeout")

        # The original statement still occurs verbatim, but only as an example.
        removed = moved.replace("%% edge: retry\n" + rerouted, "Q --> A[Run]") + f"\n~~~text\n{ROUTE}\n~~~\n"
        replace_source(removed)
        see("", "detached", ROUTE)
        detached = inspect(see, url, first["id"])
        assert detached["location"]["state"] == "detached"
        assert detached["anchor"] == first["anchor"] and detached["target"] == edge["target"]
        reply(see, "Route retired")
        see("q", "Unsaved draft text will be lost.", " to discard")
    final = cli("thread", DOC, first["id"])["thread"]
    assert [(m["author"], m["body"]) for m in final["messages"]] == [
        ("Jo", "Which route?"), ("Sam", "Retry after timeout"), ("Sam", "Route retired")]
    assert DOC.read_text() == removed


def region(see, coords, body):
    see("Y", "Targets 1/", "Target: artifact", "id:panel")
    see("R", "x,y,width,height")
    see(coords + "\r", "Comment:")
    see(body + "\r", "Saved comment")


def offline(asset):
    with terminal(DOC, "--asset", asset, columns=48, rows=18) as (see, _):
        see("", "local", "Recover a stalled job")
        region(see, CORNER, "Expiry badge?")
        see("", "Document", "Target: region " + CORNER, "Expiry badge?", resize=(36, 190))
    thread, = cli("threads", DOC, "--asset", asset)["threads"]
    target = thread["target"]
    assert thread["location"]["state"] == "attached" and target["kind"] == "region"
    assert target["rect"] == dict(x=6250, y=0, width=3750, height=4000)
    assert target["image"] == dict(path=asset, sha256=hashlib.sha256(Path(asset).read_bytes()).hexdigest())
    with terminal(DOC) as (see, _):
        see("", label(target), "detached", "unverified", "Expiry badge?")
        inspect(see, DOC, thread["id"])


def commenter(asset):
    url = os.environ["DOCT_ORIGIN"]
    first, = cli("threads", url)["threads"]
    with terminal(url, forbidden=(os.environ["DOCT_TOKEN"],)) as (see, _):
        see("", "as Mina (commenter)", "attached", label(first["target"]), "Expiry badge?")
        inspect(see, url, first["id"])
        reply(see, "Shows remaining time")
        region(see, "5000,0,5000,5000", "This corner?")
    answered, other = cli("threads", url)["threads"]
    assert answered["id"] == first["id"] and answered["target"] == first["target"]
    assert other["target"] == dict(first["target"], rect=dict(x=5000, y=0, width=5000, height=5000))
    assert other["anchor"] == first["anchor"] and other["target"]["image"]["path"] == asset
    assert [(t["messages"][-1]["author"], t["messages"][-1]["body"]) for t in (answered, other)] == [
        ("Mina", "Shows remaining time"), ("Mina", "This corner?")]


def reader(asset):
    url = os.environ["DOCT_ORIGIN"]
    with terminal(url, forbidden=("Comment:", "Reply:", os.environ["DOCT_TOKEN"])) as (see, _):
        see("", "as Lee (reader)", "Target: region " + CORNER, "Shows remaining time")
        see("]", "Target: region 5000,0,5000,5000", "This corner?")
        see("Y", "Targets 1/", "Read-only", asset)
        see("\rn", "Targets 2/")
        see(ESC, "Document")
        see("r", "Read-only")


def answer(url, tid, opener, body):
    with terminal(url, columns=190) as (see, _):
        see("", "connected", "Target: node B", opener)
        thread = inspect(see, url, tid)
        assert thread["messages"][0]["body"] == opener and thread["location"]["state"] == "attached"
        assert thread["target"]["element"] == "B" and "B[Check]" in thread["anchor"]["quote"]
        reply(see, body)


def technical():
    with terminal(DOC, columns=42, rows=16) as (see, _):
        see("", "local", "Café Queue")
        see("Y", "Targets 1/3")
        see("n", "Targets 2/3", "chart-value")
        see("n", "Targets 3/3", "chart-value")
        see("\r", "Comment:")
        see("Check this value\r", "Saved comment")
        see("", "miss,Délai,28", resize=(32, 110))
        see("t", "raw", "miss,Délai,28")


if __name__ == "__main__":
    {"discussion": discussion, "offline": offline, "commenter": commenter, "reader": reader,
     "answer": answer, "technical": technical}[SCENARIO](*sys.argv[4:])
