"""Read real drawings and inspect the resulting selections outside the terminal."""

import hashlib
import os
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import presentation
from artifact_tui import label, region, reply
from tui import CSI, DOC, DOCT, REVIEW, SCENARIO, cli, terminal


EXAMPLES = HERE.parent / "docs/examples"
QUEUE = (EXAMPLES / "queue.md").read_text()
ASSET = Path("img/queue.svg")
GRAPHICS = ("\x1b_G", "\x1b]1337;File=", "\x1bP")


def check_thread(thread, source, start, quote, target, body):
    end = start + len(quote.encode())
    assert source[start:end] == quote.encode()
    assert thread.get("target") == target, thread
    assert thread["location"] == dict(state="attached", start=start, end=end), thread
    assert (thread["anchor"]["start"], thread["anchor"]["quote"]) == (start, quote), thread
    message, = thread["messages"]
    assert (message["author"], message["body"]) == ("Jo", body), thread


def drawings():
    # Put each actual example at the top, independent of spacing above the fence.
    blocks = re.findall(r"```mermaid\n.*?\n```", QUEUE, re.S)
    cues = [("Check A", "Check B", "Current", "yes", "no", "Save", "Discard"),
            ("Worker", "Queue", "Claim", "Start timer", "Saved", "→", "←"),
            ("Queued", "In progress", "timeout", "finish"),
            ("QUEUE", "JOB", "contains", "0..*", "PK", "FK")]
    assert len(blocks) == len(cues)
    for block, words in zip(blocks, cues):
        DOC.write_text(block)
        with terminal(DOC, columns=80, rows=24) as (see, _):
            for resize in (None, (44, 128)):
                screen = CSI.sub(b"", see("", "· t source", "─", *words, resize=resize))
                assert block.splitlines()[1].encode() not in screen, screen
            see("gv", "Select mapped text")
            see("t", "```mermaid", *block.splitlines()[1:-1])
            see("t", "· t source", *words)
    assert not REVIEW.exists()


def checks():
    # Same node names, far enough apart that the two fences cannot both be visible.
    earlier = "~~~mermaid\ngraph RL\n%% id: earlier\nA[Check] --> B[Check]\n~~~\n\n"
    verify = re.search(r"```mermaid\nflowchart LR.*?\n```", QUEUE, re.S).group()
    source = (earlier + "Café.\n\n" * 48 + verify).replace("\n", "\r\n").encode()
    DOC.write_bytes(source)
    _, flow = cli("artifacts", DOC)["artifacts"]
    assert flow["key"] == "id:verify"
    choices = [flow, *flow["elements"]]
    node, = [c for c in choices if c["key"] == "B"]
    edge, = [c for c in choices if c["key"] == "id:compare"]
    statement = "A[Check] --> B[Check]"
    questions = [(node, "Token absent?"), (edge, "Skip if expired?")]
    with terminal(DOC, columns=128, rows=44) as (see, _):
        see("", "Check", "· t source")
        see("G", "Discard", "Save")
        see("t", "%% id: verify", "%% edge: compare", statement)
        see("t", "Discard", "Save")
        see("/edge: compare\r", "Match 1/1", "%% edge: compare", statement)
        see("Ct", "Discard", "Save")
        for item, body in questions:
            see("Y]" + "n" * choices.index(item), label(item["target"]), "id:verify", statement)
            see("\r" + body, "Comment:", body)
            see("", body, resize=(24, 80))
            see("", body, "Discard", resize=(44, 128))
            see("\r", "Saved comment", body)
        # t on the active edge goes to the statement, not the top of the fence.
        see("t", "%% edge: compare", statement)
        see("$hvhhhh", "Selection")
        see("", "Selection", statement, resize=(24, 80))
        see("cRename this one?\r", "Saved comment")
        see("", "Rename this one?", resize=(44, 128))
        see("[", "Skip if expired?")
        see("t", "Discard", "Save")
        see("]", "Rename this one?", statement)
    first, second, text = cli("threads", DOC)["threads"]
    for thread, (item, body) in zip((first, second), questions):
        check_thread(thread, source, source.rindex(statement.encode()), statement, item["target"], body)
    check_thread(text, source, source.rindex(b"Check"), "Check", None, "Rename this one?")
    assert DOC.read_bytes() == source


def panel():
    DOC.write_text(QUEUE)
    original = (EXAMPLES / ASSET).read_bytes()
    ASSET.parent.mkdir()
    ASSET.write_bytes(original)
    digest = hashlib.sha256(original).hexdigest()
    grant = ("--asset", ASSET)
    coords = "7000,3000,3000,3000"
    with terminal(DOC, *grant, columns=128, rows=44, forbidden=(*GRAPHICS, "Changed")) as (see, _):
        see("", "Preview: local snapshot", "Job 42 is running", "▀", "Running", "Attempt 2")
        see(":image previews", "Hide image previews")
        see("\r", "Preview: hidden")
        ASSET.write_bytes(original.replace(b"Running", b"Changed"))
        see("", "Preview: hidden", resize=(32, 80))
        see(":image previews", "Show image previews")
        see("\r", "Preview: local snapshot", "▀", "Running")
        region(see, coords, "Read the count?")
        see("", "Target: region " + coords, "Read the count?", resize=(44, 128))
        see(":image previews\r", "Preview: hidden")
        see("m", "Current: attached", digest, coords)
        see("\x1b", "Cancelled")
    changed, = cli("threads", DOC, *grant)["threads"]
    assert changed["location"]["state"] == "detached", changed
    target = changed["target"]
    assert target["image"] == dict(path=str(ASSET), sha256=digest), target
    assert target["rect"] == dict(x=7000, y=3000, width=3000, height=3000), target

    ASSET.write_bytes(original)
    settings = Path(os.environ["XDG_CONFIG_HOME"]) / "doct/settings.json"
    settings.parent.mkdir(parents=True, exist_ok=True)
    settings.write_text('{"theme":"light"}')
    with terminal(DOC, *grant, rows=44, credentials={"NO_COLOR": "1"},
                  forbidden=(*GRAPHICS, "Running", "Preview: local snapshot")) as (see, _):
        raw = see("", "Job 42 is running", "Preview: needs 256 colors", label(target), "attached")
        raw.extend(see(":theme: dark\r", "Theme: dark"))
        raw.extend(see("rStill legible", "Reply:", "Still legible"))
        raw.extend(see("\r", "Saved reply"))
        for sgr in re.findall(rb"\x1b\[([0-9;:]*)m", raw):
            assert not re.search(rb"(?:^|;)(?:[349][0-9]|10[0-7])(?:;|:|$)", sgr), sgr

    with terminal(DOC, rows=44, forbidden=(*GRAPHICS, "Running")) as (see, _):
        see("", "Preview: needs --asset", "unverified", "Still legible")
        see("Y", "Region unavailable", "image not verified")
        see("R", "Region unavailable · Esc back")
        see("\x1b", "Still legible")
        reply(see, "Without pixels")
        see("Y\rReference only\r", "Saved comment")
    area, whole = cli("threads", DOC, *grant)["threads"]
    assert area["target"] == target and area["location"]["state"] == "attached", area
    assert [m["body"] for m in area["messages"]] == ["Read the count?", "Still legible", "Without pixels"]
    assert whole["target"] == dict(kind="artifact", artifact=target["artifact"]), whole
    assert DOC.read_text() == QUEUE


def inert():
    with terminal(DOC, "--asset", "allowed.png", columns=128, rows=44,
                  forbidden=(*GRAPHICS, "Preview: local snapshot")) as (see, _):
        frame = see("", "Sibling", "Remote", "Preview: needs --asset", "Ordinary link", "Not an image",
                    "A --> B", "B -->", "click A", "Ready", "Done", "· t source", "Still readable.")
        text = CSI.sub(b"", frame)
        assert text.count(b"unsupported or too large") >= 2 and b"A[Ready]" not in text, text
    assert not REVIEW.exists()


def private(url):
    source, before = DOC.read_bytes(), REVIEW.read_bytes()
    seq, image = cli("artifacts", url)["artifacts"]
    assert image["image"]["path"] == "panel.png"
    worker, queue, first, retry = seq["elements"]
    assert [c["key"] for c in seq["elements"]] == ["W", "Q", "id:first", "id:retry"]
    body = "Retry safely?"
    with presentation.terminal(DOCT, url, "Jo", columns=128, rows=44) as see:
        screen = see("", "Sequence diagram · t source", "Worker", "Queue", "Save", "Preview: unavailable over URL")
        assert "Preview: local snapshot" not in screen and "W->>Q" not in screen, screen
        see("Ynnnn", "Targets 5/6", label(retry["target"]))
        see("\r" + body, "Private:", body)
        see("\r", "1 unsent")
        see("t", "%% edge: retry", "W->>Q: Save")
        see("t", "Sequence diagram · t source")
        see("", "cannot", "fit", "W->>Q: Save", size=(36, 24))
        for i, choice in enumerate((worker, queue, first, retry), 2):
            see("Yn" if i == 2 else "n", f"Targets {i}/6", label(choice["target"]))
        see("\x1b", "W->>Q: Save")
        see("", "1 unsent", "Sequence diagram · t source", size=(44, 128))
        see("V", presentation.SEND, label(retry["target"]), body)
        assert REVIEW.read_bytes() == before and cli("threads", url)["threads"] == []
        see("s", "Review sent · cursor 1", "0 unsent")
    thread, = cli("threads", url)["threads"]
    check_thread(thread, source, source.rindex(b"W->>Q: Save"), "W->>Q: Save", retry["target"], body)


os.environ["LC_ALL"] = "C.UTF-8"
{"drawings": drawings, "checks": checks, "panel": panel, "inert": inert, "private": private}[SCENARIO](*sys.argv[4:])
