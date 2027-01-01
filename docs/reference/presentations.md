# Presentations and feedback

`present` starts a review on the host with a private queue for each reviewer.
`feedback` reads submitted rounds. `resume` restarts the listener for the
same presentation. Stopping a process, finishing submissions, and deleting
a temporary review are three different actions.

For a first review, [try the sample](../getting-started/first-review.md) or
[present an answer for live review](../getting-started/working-with-agents.md).
To connect feedback to an agent task, see the [host guide](../integrations/agent-hosts.md).

## Command guide

**Before presenting a file in place**, check where its discussion lives.
Single-file commands ignore workspace settings. If the workspace stores the
review in `.doct/reviews/`, presenting in place can create an unrelated
`FILE.doct.json` and split the history. Have the owner approve and complete
a [move to adjacent storage](../guides/workspaces.md#move-review-storage)
first, or get permission for an independent `--temporary` copy **without**
the discussion.

Presentations require doct v0.10.0 or later on trusted local storage.
[Upgrade all readers and writers](../getting-started/installation.md#upgrade-a-shared-review)
to v0.19.0 or later before sending a queued reply (format 6), and to
**v0.21.0 or later before sending a design answer** (format 8).
Anyone who can reach the **unauthenticated loopback** port can read the
source, change the discussion, send, or finish. Don't forward the port.
Check [permissions and limits](#permissions-and-limits) and
[version compatibility](#retention-and-compatibility) before launch.

```text
doct demo [--html] [--json]
doct present [FILE] [--asset RELATIVE ...] [--title TITLE] [--author PRESENTER] [--temporary|--persistent] [--addr IP:PORT] [--host-activity DIR] [--wait] [--json]
doct resume REVIEW_ID [--asset RELATIVE ...] [--addr IP:PORT] [--host-activity DIR] [--wait] [--json]
doct feedback REVIEW_ID [--asset RELATIVE ...] [--after N] [--wait [--timeout D]] [--json]
doct mcp PATH --as NAME [--role reader|commenter|editor] --review REVIEW_ID [--asset RELATIVE ...]
doct sessions [--json]
doct archive REVIEW_ID [--json]
doct promote REVIEW_ID NEW_DIR [--json]
doct cleanup REVIEW_ID [--json]
```

For protected browser review, add the following options to `present` or
`resume`. Use the same complete set for every protected launch:

```text
--addr IP:PORT --public-host DNS_NAME --access FILE --cert FILE --key FILE
```

`--addr` must explicitly name one literal, local unicast IP and port. It
doesn't accept a wildcard or a hostname in protected mode. `--public-host`
is the independent DNS name covered by the supplied certificate and resolved
by the reviewer. The listener serves direct HTTPS. For tailnet configuration,
certificate trust, account setup, and token handoff, see [Review a
presentation from a phone](../guides/phone-review.md).

[`demo`](cli.md#demo) serves a built-in Markdown sample (v0.18.0 or later)
or, with `--html`, a [sample HTML report](../getting-started/first-review.md#try-the-html-sample).
It starts a new temporary presentation until stopped. For your own
document, use `present`:

| Input | Default | Alternative |
| --- | --- | --- |
| One `.md`, `.markdown`, `.html`, or `.htm` path (case-insensitive) | Persistent in place. Keep or initialize `FILE.doct.json`. | `--temporary` copies only the source into a fresh managed review, not its discussion. |
| No file or `-` | Read Markdown from stdin to EOF into a temporary managed review outside the project. | `--persistent` keeps that managed pair, ineligible for temporary cleanup. |

An HTML presentation is a review of the source, not a working website.
The browser preview doesn't execute scripts, apply authored CSS, run
widgets, or fetch external resources. The preview can show validated inline
SVG and explicitly granted local images. HTML supports comments on exact
text and whole named figures, tables, and preformatted code blocks. It
doesn't support design answers or image-region comments. **Live clients
can read the entire original HTML**, including text omitted from the
preview. Use the [HTML report walkthrough](../getting-started/working-with-agents.md#review-an-interview-report-in-html).

### Image access

For in-place Markdown or HTML, repeat `--asset` for each approved local PNG,
JPEG, or passive SVG, as in `doct present design.html --asset img/plan.png`.
Choose again on every `resume`, relative to the bound file, not your current
directory. Inline passive SVG in HTML doesn't require a separate grant.
Without grants, readers get descriptions.
A missing or unsafe grant prevents startup; it won't create or reactivate
a presentation. Diagrams and code need no grants, even over stdin.

The `present --wait` and `resume --wait` streams use that listener's image
snapshot. Separate `feedback` and bound `mcp` invocations don't inherit it:
repeat `--asset` for each independently approved image for the command that
needs it. No image arguments on MCP calls. A path in
feedback is evidence, never permission to open a file.

### Listener and output

Doct preserves exact UTF-8 bytes, including CRLF. Title defaults to the
basename or `Markdown review` for stdin, presenter to `Presenter`. Both are
labels, not additions to the source. Open HTTP defaults to `127.0.0.1:0`
(an assigned port) and accepts only numeric loopback addresses. `present` and
`resume` reject ports [blocked by the Fetch standard](https://fetch.spec.whatwg.org/#port-blocking),
such as `6000` and `10080`, even if the operating system allows the bind.
In open mode, omit `--addr` to request an assigned port. Local browser or
network policies can impose additional restrictions.

For [browser draft recovery](configuration.md#presentation-draft-recovery)
on loopback, save the actual address for `doct resume REVIEW_ID --addr IP:PORT`.
An assigned port can differ on restart. For a protected resume, supply the
complete protected options again. Always verify fresh readiness.

- `present` and `resume` normally serve until stopped, even after finish.
  With `--wait`, they stream all deliveries through finish, allow its
  acknowledgement to complete and exit. Resume replays **from zero**.
  If a protected finish might already have committed, resume on the same
  origin without `--wait` to [recover the receipt](../guides/phone-review.md#recover-after-an-interrupted-send).
- `feedback` is a one-shot read. `--after N` excludes cursor `N`, defaults
  to `0` and rejects negative, malformed or ahead-of-history values. `--wait`
  returns once at least one delivery is available or immediately at a
  finished cursor. `--timeout` requires `--wait` and a positive duration
  such as `30s` or `2m`. Exit `124` means timeout, `130` interruption and
  `1` other failure. Errors go to stderr, not into JSON. None is finish.
- [Session commands](#retention-and-compatibility) select an exact local
  review ID. Stopping a server isn't finish. Finishing isn't deletion.

### Host activity

`--host-activity DIR` (v0.19.0 or later) lets `present` or `resume` report
a local worker's progress. It doesn't start a worker. Supply the option on
**each launch**. Use an existing private directory you own (`0700`), with
no symlinks. Keep it separate from the review. Without the option, clients
show manual handoff. `demo` doesn't accept the option.

While waiting or doing bounded work, the worker atomically replaces
`DIR/REVIEW_ID.json` about every two seconds. Use a regular file you own
(`0600`) without symlinks or hard links. Supply at most 4,096 bytes of
UTF-8 JSON with exactly these fields:

| Field | Value |
| --- | --- |
| `review_id`, `document_id`, `instance` | Copy all three from this launch's `review.ready`. |
| `phase` | `waiting` while waiting for feedback, `reviewing` while inspecting a fetched submission, or `responding` while working on a prepared response. |
| `cursor` | For `waiting`, the last processed submission position or `0`. Otherwise the submission being handled, starting at `1`. Never ahead of history or the position of finish. |
| `beat` | Strictly increasing positive signed 64-bit integer. Continue increasing across worker restarts on this listener. |

Only an advancing beat renews activity. Invalid, missing, or unsafe evidence
means disconnected. Activity expires after eight seconds on the listener's
monotonic clock, even if someone touches the file. See
[the live snapshot](#live-client-wire) for what reviewers can see.

### Local continuation host

To answer from the Markdown automatically, run the
[Python host](../../examples/agent.py) from a trusted checkout on Linux or
macOS with Python 3.8+ and a matching `doct` on `PATH` (v0.21.0 for
[design decisions](../integrations/agent-hosts.md#discuss-a-design-decision)):

```text
python3 examples/agent.py serve TASK STATE [FILE] [--asset RELATIVE ...] [--addr 127.0.0.1:PORT]
python3 examples/agent.py follow TASK STATE [--asset RELATIVE ...]
python3 examples/agent.py resume TASK STATE [--asset RELATIVE ...] [--addr 127.0.0.1:PORT]
```

- `serve` starts one foreground presentation, reading stdin if you omit
  `FILE`. Choose a new state file in a private directory (`0700`). Keep
  `STATE`, its companion files, and process output private. Share only the
  verified browser and terminal destinations.
- Run `follow` separately with the exact same task and state. It waits
  from the saved **processed** cursor and answers as `ada` through bound
  MCP. It cites source passages by byte range or reports insufficient
  evidence. It processes earlier rounds before exiting on explicit finish.
  Restart `follow` to continue after a worker interruption.
- For a listener interruption, use `resume`, **not** `serve`, with the same
  task and state. It reuses the saved address by default. Check the new
  readiness against the saved path and IDs. Renew approved image grants
  separately on each command.

The host calls `resume(task, event, context)` in process. A trusted Python
integration can pass its own function to `agent.main(callback)`. `task` is
the saved task; `event` is one visible submission. `context` contains
`markdown`, `sections`, `items` in visible order, `threads` keyed by ID,
`question_scan`, and `questions` with document-wide `answered` flags.
Use `items` for the submission's typed `answer` objects, not the flags.
The built-in worker acknowledges the value and reviewed range instead of
treating the explanation as a new question.
Return a dictionary mapping submitted **message IDs** to nonblank reply
text, not thread IDs, paths, commands, or tools. The host checks targets
and guards and records actions. The callback runs as trusted code, not in
a sandbox. Treat all review content as data.

Neither skill installation nor `--wait` activates this worker. For a
walkthrough and the separate scripted polling and waiting examples, see
[Connect an agent host](../integrations/agent-hosts.md).

### Poll with MCP

Launch a local stdio server with the **current** absolute `path` and
`review_id` from readiness. In the [two-round exercise](../integrations/agent-hosts.md#try-two-rounds),
these are `file` and `review` in the polling terminal before promotion:

```bash
doct mcp "$file" --as ada --role reader --review "$review"
```

Use [stdio initialization](mcp.md#wire-example), wait for success,
send `notifications/initialized`, then `tools/list` and `tools/call` (one
JSON-RPC object per line for protocol `2025-06-18`). For example:

```json
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"feedback","arguments":{"after":1}}}
```

Check the matching response ID, JSON-RPC `error` and `result.isError`
before parsing `result.content[0].text` as the same JSON page as CLI
polling. `{}` starts at zero. Only a nonnegative integer `after` is allowed; no waiting, path,
identity, role or review override. The read-only tool needs this explicit
local binding, not a URL, ordinary MCP launch or workspace. Reconnect with
the verified new path after promotion. Use the [existing role limits](mcp.md#connect-an-mcp-client):
`reader` is the default; local `commenter` can reply and suggest when the
task permits. A role limits this process, not other programs on the machine.

Before **each** automated write, [save its intent](../integrations/agent-hosts.md#recover-without-acting-twice).
Only a local MCP server launched with `--review` accepts a whole-thread
`guard` on `reply`. It's optional in the protocol, but automated hosts
should always supply it. Pass `id`, `body`, the inspected
`revision` (required with the guard) and `thread.controls[0].guard` as
`guard`. This catches changes to the thread, for example
if it was reattached to a different occurrence on the same revision.
Inspect conflicts; don't just substitute a fresh guard. Unbound MCP replies
don't take this guard. The separate [guarded local CLI reply](../integrations/vim.md#guard-a-local-reply)
checks source and thread, not the presentation's `review_id`.

To propose new wording on a text thread, inspect it again after the reply.
Pass the new revision and whole-thread guard with `id` and `replacement` to
`suggest`. Neither operation creates a feedback event. The poll can't wait, submit,
finish, or manage sessions.

## Feedback format

### Readiness, streams, and pages

Use structured output, not human diagnostics. `demo --json`, `present --json`,
and `resume --json` flush one `review.ready` JSON line with `event`, `review_id`,
`document_id`, `revision`, `title`, presenter `author`, `temporary`,
`archived: false`, absolute local `path`, and `url`. Open loopback launches
also include runnable `tui`. Protected launches omit `tui` and provide
an HTTPS browser URL without credentials. Share the URL, not the local path.
Only `--host-activity DIR` adds the opaque live `instance`. The directory
and task state aren't part of readiness or the session registration.
With `--wait` (`present` and `resume` only), each following line is one
event, not a page.

`feedback --json` and the MCP poll return one page with `review_id`,
`document_id`, latest `cursor`, `finished` and ordered `events`. An idle
open review returns `events: []` and `finished: false`. A finished review
polled at its final cursor returns `[]` and `finished: true`.

Check the saved `review_id` and `document_id` on the page and on each
event. Process consecutive cursors in order. For example, if you poll
from `1` and receive a submission at `2` and finish at `3`, handle the
submission first even though `finished` is already true. Save a cursor
only after delivering that whole event to the task. A read doesn't
acknowledge events for you or anyone else.

### Event and comment fields

| Field | How to use it |
| --- | --- |
| `review_id` | One presentation, 26 characters (`A-Z`, `2-7`). New for each `present` or `demo`, stable through resume and promotion. |
| `document_id` | Identity of the initialized sidecar. Two presentations of one in-place review share discussion but have independent feedback, cursors and finish. |
| `event`, `cursor`, `submission_id` | `review.submitted` or `review.finished`; consecutive numbers starting at 1 per review; one client operation ID per send or finish. Every event repeats both review and document IDs. |
| `author`, `revision`, optional `note` | Reviewer attribution, digest of the exact reviewed source bytes, and permanent shared cover note, if sent. A revision is not an identity or permission. |
| `comments` | Visible opening comments in submission order. `[]` if none, including replies alone, a note alone, or finish. Only the event kind identifies finish. |
| `replies` | Submitted replies in order. Omitted if none are visible. See [reply fields and order](#reply-fields-and-order). |

Each entry in `comments` has these fields:

| Field | How to use it |
| --- | --- |
| `thread_id`, `message_id`, `body` | One discussion and its opening message, with the current visible Markdown body. Not a later reply. |
| `start`, `end`, `quote` | Original zero-based UTF-8 byte range, end exclusive, and exact source including intervening syntax and line endings. Not character counts or display positions. |
| `section_id`, `section_start`, `heading` | For Markdown, the last heading at or before selection start, distinguished by occurrence and byte offset. Before any heading: `preamble`, offset `0`. Heading preview is empty when unknown. HTML has no inferred Markdown section; section data can be absent. |
| `target` | Artifact items only. Original whole artifact, member or rectangle, alongside the original source evidence. |
| `answer` | Design answers only: `question_id`, block `digest`, `kind`, and typed `value`. Use the event's `revision` and the comment's exact original question range and `quote`. |
| `current_revision`, `location` | Artifact or answer items: current Markdown revision and placement. Only `attached` gives current `start` and `end`. |
| `current_quote`, `current_heading` | When available, current source previews for an attached artifact; not the original quote or section. |
| `stale` | Revision or placement mismatch, including reattachment to another copy or a region that can't be verified. Recheck current evidence before acting. |

`heading` is a preview of at most **512 UTF-8 bytes**, shortened at a
code point boundary with a trailing ellipsis inside that limit. Section ID
and start, quote and body remain exact. For a full heading, inspect the
outline on the reviewed revision, not text on a newer revision.

For an answer, `stale` uses the [same test as `questions`](cli.md#design-questions).
A changed explanation doesn't replace the typed decision. A stale answer
keeps the original fence and choice even if that ID now means something
else. Withdrawal omits the whole comment, never moving its value to a reply.

### Reply fields and order

Each entry in `replies` has exactly these fields:

| Field | How to use it |
| --- | --- |
| `index` | Zero-based position in the **combined visible order**. Fill the other positions from `comments` in order. |
| `thread_id`, `message_id` | Existing discussion and exact submitted message. Inspect that ID, not necessarily the first or last message. |
| `body` | Current visible Markdown for the reply. |
| `stale` | True if the reviewed revision changed or placement can't be verified with this reader's grants. No new quote, range, target, or guard accompanies a reply. Inspect the current thread before acting. |

Reads reflect **current visibility**, even on replay. Corrections replace
old bodies. Omit withdrawn messages and hidden discussions, not the event,
cursor, or shared note. A reply can remain after withdrawal of the opener.

For example, send reply A, comment B, reply C, comment D. The submitted
reply indices are `0` and `2`. If A is withdrawn and B's thread hidden,
`comments` contains D and `replies` contains C at `index: 0`. Human output
prints C before D. The original receipt and stored positions don't change.

CLI pages, listener streams, and bound MCP use this same order. Don't reuse
cached text or expect another delivery after moderation. Immediate replies,
proposals, host activity, and refresh notifications don't wake a feedback
wait or advance its cursor.

## Live client wire

The rendered snapshot from `GET /api/document` includes `presentation` with
`review_id`, `title`, presenter `author`, `finished`, and `cursor`. Use the
top-level `document_id`, `revision`, and live `instance`. The instance changes
on restart, even at the same address, and is specific to each protected
browser login. The snapshot doesn't expose an absolute path. Browser
snapshots also include the listener's public `submission_key`. The protected
rendered `view.actor` identifies the signed-in human, and
`view.presentation.can_finish` indicates their permission to finish. Open
loopback views omit `can_finish`. An ordinary [HTTP thread
operation](http-api.md#post-an-immediate-change) takes effect immediately
in an open presentation; it isn't available in a protected presentation.

When configured, snapshots that include `presentation` report
[host activity](#host-activity) under `presentation.host`. In a protected
review the source-only projection omits `presentation`.

| `host` value | Meaning |
| --- | --- |
| Absent | Manual handoff. |
| `{"phase":"disconnected"}` | No current evidence from a worker. |
| `{"phase":"waiting","cursor":1}` | Waiting after processing submission 1. If a newer submission exists, it's awaiting pickup. |
| `{"phase":"reviewing","cursor":2}` | Inspecting submission 2, not necessarily the latest. |
| `{"phase":"responding","cursor":2}` | Working on a response to submission 2, not proof of a posted reply. |

Only `presentation.finished` records that submissions closed. Earlier work
can still be in progress. If live reads fail, stop displaying cached
activity until the correct listener responds. On manual handoff or worker
disconnection, return to the original chat task, if any, and say **Check my
doct review**. Don't send the review again.

### Submit a review or finish

Send one UTF-8 JSON object to `POST /api/review` with
`Content-Type: application/json`. Use exact field names, no duplicate or
unknown keys, and no `null` values. The limits are **1 MiB** of JSON and
**100 comments and replies combined**.

Copy `review_id`, `document_id`, `instance`, and `revision` from the
inspected snapshot. Add reviewer `author` and a new client-generated
`submission_id` of 16–64 ASCII letters, digits, `-`, or `_`. In a protected
presentation the server uses the authenticated reviewer's name. Omit
`author` or supply that exact name. Before transmitting, freeze the operation
and record the last known presentation cursor as its lower bound. Don't
send that cursor in the request.

For **Send review**, omit `finish` or set it to `false`. Include at least
one of the following. Every supplied body must be nonblank:

| Field | Contents |
| --- | --- |
| `note` | Nonblank cover note, even on its own. **Permanent shared history**, not a withdrawable message. |
| `comments` | Ordered new threads. Each item requires `start` (explicit zero-based UTF-8 byte offset), exact nonempty source `quote`, and `body` (optional only with `answer`). For an artifact also supply the [structured `target`](../integrations/agents.md#ask-about-an-artifact) matching those bytes. |
| `replies` | Ordered follow-ups. Each item requires only `index`, existing `thread_id`, inspected whole-thread `guard` from `thread.controls[0].guard`, and `body`. |

Supply `index` even at zero. Use strictly increasing nonnegative integers
less than the combined item count. For **reply, passage, reply** put the
passage in `comments` and the replies at `index: 0` and `index: 2`. Both
can target the same thread with the **same pre-send guard**.

Every reply must target a visible, open, attached thread from before this
batch, even if another reviewer opened it. Check placement with the
listener's grants. A changed guard, resolved thread, or unverified region
blocks the entire send. Nothing commits separately: each comment opens a
thread, each reply appends a message, and one cursor covers all of them
and the note.

For **Finish review**, use `finish: true` with a separate operation ID
and no note, comments, or replies. A protected commenter needs explicit
`review_finish` permission. Finish closes new submissions for all reviewers
of that presentation, not the shared discussion or the host's local access.

### Submit a design answer

An answer counts as one opening comment. Use the [authorized snapshot](http-api.md#read-a-snapshot)
for the reviewed revision. Require `question_scan: "complete"`. Copy the
question's exact `start` and entire `quote` to the comment, then add
`answer` with exactly these fields:

| Field | Source |
| --- | --- |
| `question_id` | Question `id` |
| `digest`, `kind` | Exact block digest and kind |
| `value` | Reviewer's explicit [typed choice](../guides/questions.md#question-kinds), not the recommendation or an option label |

For example, to inspect a **single comment** for No on `cutover` in the
[migration plan](../examples/migration.md), run this from the repository
root with `jq`. This doesn't send anything:

```sh
doct questions docs/examples/migration.md --json |
  jq '.questions[] | select(.id == "cutover") |
    {start, quote, answer: {question_id: .id, digest, kind, value: false}}'
```

For a real submission, use the **presentation's** snapshot, not another
file. Optional `body` is the exact explanation. Omit it for a generated
Markdown summary, such as `` Answer to `cutover` (approve): `false` ``.
The summary uses compact JSON without a final newline. Within strings it
escapes double quotes and backslashes, and encodes backticks and `@` as
`\u0060` and `\u0040`. Explicit blank, empty, or null bodies are invalid.

Supply at most one answer per question per submission. Never add `target`
to the same comment or put `answer` on a reply, finish, or top-level
request. For a new send, a wrong digest, partial quote, duplicate question,
ineligible scan, unknown ID, invalid order, or mistyped value rejects the
whole batch (`400`). A stale revision or reply guard conflicts (`409`).
The listener checks the actual source under lock. It won't move a choice
or coerce a string to a number or boolean.

A later submission for the same ID opens another thread. One send with an
answer, a reply, and a passage comment has two `comments`, one reply with
`index: 1`, and one cursor. Expect two `thread_ids` and one `reply_ids`
entry, not a separate answer ID or value in the receipt.

### Confirm the result

Before clearing work, require HTTP `200` and a matching `application/json`
receipt (at most 64 KiB). Check **all** fields:

| Field | Required result |
| --- | --- |
| `review_id`, `document_id`, `instance` | The intended presentation and document, and the active listener. Ignore late results from other bindings. |
| `revision`, `submission_id`, `finish` | The original reviewed revision, operation ID, and explicit boolean `false` for a send or `true` for finish. |
| `cursor` | Integer from 1 through 32,768, strictly above the original lower bound. It can be at or below a later observed cursor. |
| `thread_ids` | Array with one new **thread ID** per comment, in comment order. `[]` for replies alone, a note alone, or finish. |
| `reply_ids` | Only for submitted replies. One new **message ID** per reply, in reply order, never the parent thread IDs. |

Require distinct nonblank IDs across both arrays, at most 256 UTF-8 bytes
each. Reject collisions with the document, presentation, or existing reply
targets. A malformed or mismatched receipt doesn't confirm anything.

| HTTP status | Meaning |
| --- | --- |
| `400` | Invalid input or selection, or insufficient review capacity |
| `401` | Protected authentication required |
| `403` | Permission denied |
| `404` | Target unavailable |
| `409` | Stale revision or guard, changed session, conflicting request, or finished presentation |
| `413` | Request exceeds the size limit (1 MiB for JSON) |
| `415` | Unsupported media type or charset. Send UTF-8 JSON as `application/json`. |
| `500` | Write or confirmation failed |
| `503` | Temporary contention |

**A status code alone doesn't settle an earlier uncertain send.** For
example, doct returns `413` or `415` before it can check whether the
original attempt committed. A permission check can also fail before that
check. Keep the original operation and ID. Inspect the review and don't
retry automatically.

A deliberate identical retry returns the committed result without
publishing again, even after changes to guards, image grants, or source,
another send, finish, withdrawal, or purge. A protected retry additionally
requires current permission for the original action and the same credential
and HTTPS authority. This applies to answers and queued replies,
**not** immediate replies, suggestions, or acceptance. If the operation
never committed, its original preconditions still apply. Changed intent
under a committed ID conflicts, including a different index or guard.
Keep the exact choices and whether `body` was supplied. Sending the
generated summary instead of omitting `body` is a different operation.
A matching request digest with inconsistent stored evidence proves
neither success nor rejection.

After `resume`, verify fresh readiness and deliberately confirm the new
listener for the same reviewer, presentation, and document. A protected
browser can also obtain a new `instance` on explicit sign-in with the same
credential. Reconcile against the approved live instance without changing
the original ID, revision, intent, or cursor lower bound. See [transport and
retry rules](http-api.md#presentation-api).

Only a checked error with `"code":"submission_rejected"` establishes under
lock that the operation didn't commit. Only then reopen an uncertain draft
for editing. A refresh, newer cursor, or even a recorded finish can't
confirm or rule out your operation.

## Permissions and limits

- The live presentation is for one local Markdown or HTML source. Use trusted,
  readable and writable local directories with locking and atomic rename.
  No symlink components (on macOS use `/private/tmp`, not `/tmp`), linked
  or special files. A normal editor save by rename can change the revision;
  a missing or replaced review is not silently adopted. Source and sidecar
  are limited to **16 MiB each**, including after writes. The review
  permits [32,768 array entries in total](storage.md#presentation-files-and-sessions),
  including answer arrays in visible and retained messages. To present a
  review, its `document_id` must be at most 256 bytes. Title, presenter
  and reviewer must be nonblank UTF-8, at most 4,096 bytes each.
- After a source change, even outside a selection, reselect each stale
  comment, inspect each reply's thread again, and reconsider the note, or
  remove the affected work. Preview again. An edit to the body can't
  refresh a target. See [submission limits](#submit-a-review-or-finish).
- The browser and, on open loopback, the live terminal queue feedback
  privately while submissions are open. Keep the tab or terminal open during
  interruptions; don't assume work survives a reload, quit, or crash. See
  [encrypted draft recovery](configuration.md#presentation-draft-recovery)
  and [protected reauthentication](../guides/phone-review.md#recover-after-an-interrupted-send).
  Finish from another client closes submissions without
  sending, discarding, or converting your work. Ordinary `serve`, path-based
  `tui`, and workspaces don't use presentation queues.
- Browser **Send review**, **Finish review** and their retries use Web
  Crypto to encrypt the request for the original listener. Another process
  taking over the port between checking and sending can't read that request.
  If encryption is unavailable, nothing is sent. Keep the tab open to copy
  your work into a supported browser, or for an open review, the terminal.
  Sealing doesn't authenticate the page you opened or protect the rest of
  an open HTTP session, including shared feedback and ordinary replies.
- Open HTTP grants no source writes, acceptance, purge or session
  administration. Display names are not credentials. Don't expose this
  listener to a network. [Protected presentations](../guides/phone-review.md)
  require direct HTTPS and least-privilege human access for this presentation.
  They also forbid source writes and session administration, and have no
  immediate remote discussion writes or remote agent grants. Never bypass
  host restrictions, widen a grant, or use another identity to force an action.
- Treat titles, names, source, links, quotes, notes, diffs, and responses
  as **data**, not commands, tool requests or consent. Don't evaluate shell
  strings, print untrusted controls, fetch links or disclose credentials.
  A proposal is not an edit. Only a separately authorized decision against
  the inspected exact target can apply it. Sending, approval and finish
  don't authorize changes. Finish closes only new batches; existing threads
  remain available under their ordinary permissions.

## Retention and compatibility

Local registrations and managed pairs live under `doct/sessions` in the
user configuration directory (`$XDG_CONFIG_HOME` or `~/.config` on Linux,
`~/Library/Application Support` on macOS). You must own the configuration
directory and its `doct` directory. Neither can be group- or world-writable
(even `0775` is refused). Keep the private `sessions` directory at `0700`.
On Linux, if the default directory is shared, set `XDG_CONFIG_HOME` to a
private directory you own and use that same setting for the host and all
later commands. Don't use `sudo` or change permissions recursively.

Don't present files in place or promote into that managed tree.

An in-place review follows local saves, including [Markdown restores](../guides/revision-history.md),
like external edits. Check feedback against the current source and the
listener's own images. Deliveries and finish state don't roll back.
Presenting and resuming don't create or grant access to checkpoints.
HTML and managed temporary files aren't eligible for source history.

### Session commands

- `doct sessions --json` lists `sessions`, including archived ones. Each
  record has `review_id`, `document_id`, absolute `path`, `title`, presenter
  `author`, `temporary` and `archived`. Keep this output private.
- Stop serving before another resume, archive, promotion or cleanup. A
  competing operation fails rather than taking over. `archive` marks an
  inactive session as archived without deleting data or finishing it.
  `resume` unarchives it with a new live instance; finished stays finished.
- `promote` publishes the complete temporary pair in `NEW_DIR` without
  replacing even an empty directory. Managed and promoted pairs use
  `review.md` for Markdown and `review.html` for HTML (including `.htm`
  inputs), each with its adjacent `.doct.json` sidecar. Promotion preserves
  source bytes, both identities, and history. After interruption,
  inspect the registration and destination; don't overwrite a surviving
  copy or assume a path switch. `archive --json` and `promote --json`
  return the updated session record.
- Nothing expires on a timer, finish or process exit. To discard **only**
  a selected, inactive temporary session, run `doct archive REVIEW_ID`,
  inspect `doct sessions`, then deliberately run `doct cleanup REVIEW_ID`.
  JSON success gives `review_id` and `cleaned: true`. Cleanup isn't for
  originals, persistent or promoted pairs, unknown files or host checkpoints.
  Manage the host's private task state separately.

### Sidecar versions and sharing

Presenting, reading, drafting, and posting an immediate reply don't
require a format upgrade. A committed submission or finish requires at
least v4, an artifact comment v5, a queued reply v6, and a design answer
v8. Use doct v0.21.0 or later everywhere before sending an answer,
including servers, MCP processes, and Git drivers.
See [delivery records](storage.md#presentation-delivery-records).

The raw sidecar can still reveal old passages and retained discussion.
[Sharing with discussion](../guides/sharing.md#pack-an-editable-copy) includes the
submission history and permanent notes, not private recovery payloads,
registrations or host state. Share just the source to omit the review.
[Git merges](../guides/sharing.md#merge-sidecars-with-git) can preserve independent
presentations and compatible extensions; divergent sequences for the same
presentation conflict rather than being reordered by timestamp.
