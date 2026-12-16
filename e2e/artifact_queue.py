"""Submit mixed artifact feedback through a real presentation terminal."""

import hashlib
import json
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from presentation import LIMIT, SEND, queue, terminal


binary, url, path, review_id, revision = sys.argv[1:]
doc = Path(path)
sidecar = Path(path + ".doct.json")
source = doc.read_bytes()
before = sidecar.read_bytes()


def cli(*args):
    return json.loads(subprocess.check_output([binary, *args, "--json"], timeout=LIMIT))


def feedback():
    page = cli("feedback", review_id, "--asset", "panel.png")
    assert page["cursor"] == 1 and not page["finished"], page
    event, = page["events"]
    assert (event["author"], event["revision"]) == ("Jo", revision), event
    return event


sequence, image = cli("artifacts", url)["artifacts"]
worker = sequence["elements"][0]
assert worker["kind"] == "participant" and worker["target"]["element"] == "W", worker
region = dict(kind="region", artifact=image["target"]["artifact"], image=image["image"],
              rect=dict(x=5000, y=0, width=5000, height=5000))
digest = hashlib.sha256(doc.with_name("panel.png").read_bytes()).hexdigest()
assert region["image"] == dict(path="panel.png", sha256=digest)

with terminal(binary, url, "Jo") as see:
    see("", "connected", "Reviewer Jo", "0 unsent")
    see("Y", "Targets 1/")
    see("n", "Targets 2/", "participant W")
    see("\r", "Private:")
    see("Which worker?\r", "1 unsent")
    see("Y", "Targets 1/")
    see("p", "panel.png")
    see("R5000,0,5001,5000\r", "Invalid region")
    see("\x155000,0,5000,5000\r", "Private:")
    see("Top right?\r", "2 unsent")
    see("G0vllll", "Selection")
    queue(see, "Check wording", 3)
    see("", "3 unsent", size=(35, 60))
    see("V", "Review preview", "Target: participant W", "5000,0,5000,5000",
        "Which worker?", "Top right?", "Check wording")
    see("n", "Review preview · 2/3")
    see("e", "Private:", "Top right?")
    see("\x15Top corner?\r", "Top corner?")
    see("", SEND, "Top corner?", size=(36, 180))
    assert sidecar.read_bytes() == before
    assert cli("feedback", review_id)["events"] == [] and cli("threads", url)["threads"] == []

    see("s", "Unconfirmed · s retry exactly")
    committed = sidecar.read_bytes()
    first = feedback()
    comments = first["comments"]
    assert [c["body"] for c in comments] == ["Which worker?", "Top corner?", "Check wording"], comments
    assert len({c["thread_id"] for c in comments}) == 3
    assert [c.get("target") for c in comments] == [worker["target"], region, None], comments
    assert comments[-1]["quote"] == "Check" and "target" not in comments[-1]
    for c in comments:
        assert not c["stale"] and c["quote"].encode() == source[c["start"]:c["end"]], c
    for c, entry in zip(comments, (worker, image)):
        assert (c["start"], c["end"]) == (entry["start"], entry["end"]), c
        assert c["current_revision"] == revision and c["location"]["state"] == "attached", c

    prefix = b"Moved.\n\n"
    changed = doc.with_suffix(".new")
    changed.write_bytes(prefix + source)
    changed.replace(doc)
    see("", "STALE", "Selected revision")
    see("s", "Review sent · cursor 1", "0 unsent")
    assert sidecar.read_bytes() == committed, "retry changed a committed submission"
    moved = feedback()
    assert moved["submission_id"] == first["submission_id"]
    assert len(moved["comments"]) == len(comments)
    for old, current in zip(comments[:2], moved["comments"]):
        assert current["stale"] and current["current_revision"] != revision, current
        assert current["target"] == old["target"] and current["thread_id"] == old["thread_id"], current
        assert current["location"]["start"] == old["start"] + len(prefix), current

    tid = comments[0]["thread_id"]
    cli("reply", doc, tid, "--author", "Ada", "--body", "The lease holder")
    thread = cli("thread", url, tid)["thread"]
    assert thread["target"] == worker["target"] and thread["messages"][-1]["body"] == "The lease holder", thread
    assert feedback() == moved and doc.read_bytes() == prefix + source
