# Review commands and change tracking

Use these commands to route work, request evidence, and decide on a proposed
change to one document. For a worked example,
[try the local handoff](../integrations/agents.md#try-a-handoff).
For a presentation, [read submitted feedback](presentations.md#feedback-format)
separately. Neither an inbox nor a change stream records review submissions.

## Commands and JSON

```text
doct assign TARGET THREAD_ID --to NAME
doct unassign TARGET THREAD_ID
doct inbox TARGET --as NAME
doct request TARGET THREAD_ID --to NAME --body QUESTION [--author NAME]
doct complete TARGET REQUEST_ID --body EVIDENCE --revision REV [--author NAME]
doct approve TARGET REQUEST_ID --body EVIDENCE --revision REV [--author NAME]
doct summary TARGET
doct notifications TARGET --as NAME
doct suggest TARGET THREAD_ID --with TEXT [--author NAME]
doct accept TARGET SUGGESTION_ID
doct reject TARGET SUGGESTION_ID
doct address TARGET THREAD_ID --message MESSAGE_ID --revision REV --guard TOKEN (--body TEXT | --body-stdin) [--suggestion SUGGESTION_ID | --start N --end N] [--author NAME]
```

`TARGET` is a local path or a trusted session base URL. For project storage,
use [workspace commands](../guides/workspaces.md#work-on-one-document) instead:
single-file commands don't look up workspace reviews. Each command above
accepts `--json`. Reads don't initialize a review.

### Write preconditions

All writes above accept two checks. Take both values from the **same**
inspected [thread result](cli.md#json-for-scripts):

| Option | What it checks | When required |
| --- | --- | --- |
| `--revision REV` | The Markdown bytes still match `revision`. This doesn't detect new messages, assignments, or reattachment to identical words. | `complete`, `approve`, `address`, and remote `accept` |
| `--guard TOKEN` | The whole discussion still matches `thread.controls[0].guard`, including its selection and proposals. Don't use a message guard. | `address` and remote `accept` |

Neither check grants permission. If one fails, inspect the current passage
and thread before deciding what to do. Don't substitute fresh values to
make a stale write succeed.

On a local path or open session, `--author` supplies a display label. The
default is `DOCT_AUTHOR`, then the saved `doct author` preference, then
`local`. Protected contributions use the authenticated name. On protected
HTTPS, `address --author NAME` checks that `NAME` matches the authenticated
name exactly before posting. Check `actor.name` and `actor.agent` in
[`thread --json`](cli.md#json-for-scripts) before resuming work.

For people using the CLI, `--as` filters reads, not authorship. HTTPS
agents and all MCP clients can query inboxes and notifications only as
themselves.

### Assignment and mentions

Use a case-sensitive handle matching `[A-Za-z0-9_][A-Za-z0-9_.-]*`.
Omit the `@` with `--to` and `--as`. Assigning replaces any previous
assignee. Clearing an assignment doesn't erase messages. Handles route
work; they aren't accounts or access controls.

`inbox` lists each matching visible **open** thread once, in creation order.
It matches the current assignment or a mention in a current message body.

- Resolving or deleting hides a thread from the inbox. Reopening or
  restoring returns it if it still matches. Removing a mark doesn't hide it.
- Editing out a mention or withdrawing the message removes that match,
  not an independent assignment. Reading doesn't mark anything as seen.
- A request by itself appears in [notifications](#summary-and-notifications),
  not the single-document inbox. A [workspace inbox](../guides/workspaces.md#find-open-work)
  also includes current unanswered requests on open threads.

To mention `sam` unambiguously, use `@sam:` or `(@sam)`. In particular,
`@sam,` matches, but `user@sam`, `@Sam`, `@sam2`, and `@sam.ops` don't.
A period or hyphen can be part of the handle, even at the end.

Punctuation between handles separates them: `@alice/@bob` mentions both. For
ambiguous text, `inbox` uses these rules:

- Double quotes pair with the next unescaped double quote on the same line. A
  quote immediately after a letter or number (as in `5"`) cannot open a pair.
  Ordinary quotes allow mentions, as in `"@sam"`. If the pair is immediately
  followed by `@` and a domain, the whole address is ignored, including any
  handles inside it: `"Support @alice"@sam.dev` and `"Support @alice"@[192.0.2.1]`
  mention nobody.
- Addresses such as `+@sam.dev`, `sales€@sam.dev` and `<*@sam.dev>` do not count.
  Outside angle brackets, non-ASCII spaces and punctuation separate prose from a
  handle (`Ask—@sam`), but symbols such as `€` can end an address’s local part.
  Use a space before the `@` to make a mention clear.
- Outside an address in angle brackets, matching runs of asterisks, tildes,
  backticks or single quotes can mark a phrase on one line. `**@sam:**` and
  `**@alice, @bob**` count as mentions, but an unpaired `*@sam` reads as an
  address.

`assign` and `unassign` return `path`, `revision`, `document_id` and `thread` in
JSON, plus `diffs` if there are suggestions. `inbox` returns `path`, `revision`,
`document_id` and a `threads` array. See [thread fields](cli.md#json-for-scripts).

### Requests and responses

Use `request` on an **open, attached text** thread. The recipient needn't be
its assignee. Use a protected reviewer's exact account name. Choose names
that work as handles for people who need to receive requests.

`request`, `complete`, and `approve` return the same JSON shape as `reply`.
Look in `thread.messages`:

| Message | `body` | Other fields |
| --- | --- | --- |
| Question | Review question | `id` is the **request ID**. `request` contains `to`, `revision`, UTF-8 byte `start`, and exact `quote`. |
| Answer | Evidence | `response.request_id` identifies the question. `response.outcome` is `complete` (work done) or `approve` (explicit endorsement of the reviewed revision). |

Only the requested handle can answer. Supply the **request message ID**,
not the thread or suggestion ID, and the revision actually reviewed. A new
revision, even with the same quote, or a move to a different occurrence
requires a fresh request. `agent: true` marks a remote agent's contribution,
including ordinary messages and suggestions. A display name alone doesn't
prove identity.

A mention, assignment, ordinary reply saying “approved,” or Yes to a
[design question](cli.md#design-questions) doesn't create or answer a
request. Resolving the thread doesn't answer it either. Reopen
it to respond. Neither outcome changes the source, assignment, resolution,
or proposal status. You can't edit or withdraw a named request or its
response individually. Whole-thread deletion, undo, and local purge still apply.

If you lose the response, look for the request ID across **all** messages.
Later replies might have arrived. For example, in the
[handoff shell](../integrations/agents.md#try-a-handoff):

```bash
doct thread plan.md "$id" --json | jq --arg request "$request" \
  '.thread.messages[] | select(.response.request_id == $request)'
```

With current preconditions an identical retry by the same responder returns the
existing answer. A different outcome, body or actor kind cannot replace it. A
stale guard can still fail. Ordinary replies and proposals do **not** have this
retry guarantee.

### Summary and notifications

Both JSON results include `path`, `revision`, and `document_id`. The
`summary` or `notifications` array groups results by `thread_id` and omits
empty groups. No results means `[]`. Neither query marks anything read.

Use `summary` to check which decisions still apply:

| Array | Contents |
| --- | --- |
| `outstanding` | Unanswered current requests, even on resolved threads |
| `completions`, `approvals` | Current answers, separated by outcome |
| `stale` | Questions and answers that no longer match the revision or placement. Don't count these as current approvals or completions. |
| `pending` | Undecided proposals. Check for `stale` and inspect the full diff before deciding. |

The first four arrays identify `request_id`, reviewed `revision`, recipient
`to`, and requesting `author`, plus `response_id`, `responder`, `outcome`, and
`agent` where applicable. Pending items identify `suggestion_id`, reviewed
`revision`, `author`, and thread `guard`. Check for `agent` here too.

Use `notifications` to find out **why** a thread needs attention. Each
group has `items` with a `reason`:

- `assignment` or `mention`: the thread is assigned to you or a message
  mentions you. Mentions count once per message, including questions and
  answers.
- `request` or `response`: someone asked you to review a passage or
  answered your request.
- `reply`: someone else replied in a discussion you started, posted a
  visible message in, or proposed an edit on.

Check `message_id`, `request_id`, `author`, `outcome`, and `agent` where
applicable. Notifications include resolved discussions. They describe
current visible data, not a log of delivered alerts.

### Remaining work

Starting with doct v0.20.0, `summary --json` also returns `work` beside
the unchanged `summary` arrays, and human `doct summary` ends with
**Remaining work:**. The same projection appears in MCP
`summary`, [`doct round`](../guides/revision-history.md#review-since-your-last-pass),
and the browser and terminal snapshots. `work` groups items by visible
thread in review order. An empty review returns `work: []`.

Every open thread and every pending proposal appears, whether or not it's
assigned, placed, stale, or covered by anyone's review pass. Each item
identifies its feedback, request, address, or proposal ID and one kind:

| Kind | Meaning |
| --- | --- |
| `needs_response` | Feedback or a request still waits for an answer. |
| `awaiting_verification` | An author [reported the feedback addressed](#report-addressed-feedback). A reviewer still has to check it. |
| `placement_check` | The thread is ambiguous or detached, an artifact can't be verified, or a request or proposal target is stale, moved, or unplaced. A passage that simply shifted after an edit elsewhere isn't work. The original quote or target stays reachable. |
| `pending_decision` | A proposal waits for acceptance or rejection, including a stale one or one on a resolved thread. |

Each group has `thread_id`, `status` (`open`, or `resolved` only while a
proposal is pending), `placement` (`attached`, `ambiguous`, or `detached`),
the distinct `kinds` in the order above, `items`, and `decided`. Items name
`kind` plus whichever apply: `message_id`, `request_id` and recipient `to`,
`address_id`, `suggestion_id`, `author`, `agent`, `revision`, a range
`start` and `end`, and for `placement_check` a `reason` and `detail`. For
the thread itself, `reason` is `ambiguous` or `detached`, and `detail`
explains it, for example `unverified image`. For a request or proposal
target, `reason` is `moved`, `stale`, or `unplaced`. Pending decisions
also report `stale` and `addressed_by`. Here `stale` describes the
proposal's target, not the linked reports. Check each report ID in
[`thread.address_state`](#report-addressed-feedback) for its own state.

An open design answer counts as feedback by message and thread ID.
`work` doesn't copy its value or create a request or a proposal. Use
`questions` for unanswered questions and `thread` for the actual choice
and replies. A correction to the explanation can make a report on it stale
without changing the submitted choice.

An outstanding request can need both a placement check and verification.
Reporting it addressed doesn't answer the request or confirm its placement.
For a request, `needs_response` and `placement_check` include `to`.
`awaiting_verification` identifies the request by `request_id` without
repeating the recipient on each report. Look up that ID in `thread` for
the question and recipient.

Accepted and rejected proposals appear in `decided`, not as work. Each has
`suggestion_id`, `status`, `author`, and `result`: `applied` with its
`applied_revision`, `unknown` for an acceptance recorded before v0.20.0,
or `rejected`. The `author` and optional `agent` fields identify who
proposed the edit. The review doesn't record who accepted or rejected it.

Fetch message bodies with `thread`; `work` doesn't repeat them. Address
evidence never removes a thread from work. Only a permitted resolution,
withdrawal, or hiding does, and only once no proposal on it is pending.

### Report addressed feedback

`address` appends one immutable **reported addressed** message to an open
thread. It points at an earlier comment, ordinary reply, or request
question by `--message`. It doesn't answer a request, resolve the thread,
decide a proposal, or edit Markdown. doct never infers it from text,
acceptance, or resolution.

1. Inspect the thread with `doct thread TARGET THREAD_ID --json`. Take
   `revision` and `thread.controls[0].guard` from that same result.
2. Post the evidence with exactly one of `--body` or `--body-stdin`.
   Optionally link one piece of evidence:
   - `--suggestion SUGGESTION_ID` for a proposal on the same thread, or
   - both `--start N` and `--end N` for a UTF-8 byte range on that
     revision. Pass `--start 0` explicitly for the start of the file.

   For example:

   ```text
   doct address queue.md THREAD_ID --message MESSAGE_ID --revision REV --guard TOKEN --suggestion SUGGESTION_ID --body 'Proposed the expiry check.'
   ```

The output matches `reply`. In a workspace, use
`doct workspace ROOT doc ID address …`.

`thread --json` maps each address message ID to its state in
`address_state`:

- `current`: the target message and linked evidence still match.
- `stale`: the target message changed, or a linked range is on an older revision.
- `unavailable`: the target message was withdrawn.

`addressed_by` maps each addressed message or suggestion ID to its address
message IDs in thread order, including historical reports. In human
output, `thread` and `summary` distinguish **Stale address report** and
**Unavailable address report** from **Reported addressed by**. An address
never transfers to a corrected message. You can't edit, withdraw, or undo
an address message.

**An address requires at least review format 7.** [Upgrade every reader and
writer](../getting-started/installation.md#upgrade-a-shared-review) to
doct v0.20.0 or later first.

### Proposals and decisions

`suggest` needs an **open, attached text** thread. Supply the complete new
Markdown for the current range. If the thread moved, doct records its
current location, not a former byte start. `--with ''` explicitly proposes
deletion. Omitting `--with` or repeating the original bytes is an error.

`suggest`, `accept`, and `reject` return `{suggestion, diff}`. The suggestion
contains `id`, `author`, `created_at`, `anchor`, `replacement`, and `status`
(`pending`, `accepted`, or `rejected`). The author and timestamp describe
the proposal, not the decision. For a remote agent's proposal, `agent` is
`true` even after a person decides it. The anchor holds the exact `revision`,
byte `start`, and `quote`. Starting with doct v0.20.0, an accepted suggestion
also has `applied_revision`, the source revision its acceptance produced.
An acceptance without it was recorded by an earlier release, and its
result is unknown. The first acceptance that records `applied_revision`
requires at least [review format 7](storage.md#review-format-versions). Rejections
don't change the format. Inspect the `-`/`+` diff, but use the JSON strings
for exact whitespace and line endings. The diff isn't a patch to run.

**Only acceptance applies the edit.** Inspect the source and thread first.
Even without `--revision` locally, `accept` checks the saved revision, byte
range, and quote. A change anywhere in the file makes the proposal stale.
Moving the thread to another copy on **identical source** also blocks
acceptance. The proposal keeps its original target.

For a human HTTPS editor with explicit `source_write: true`, pass the
inspected revision and whole-thread guard:

```text
doct accept URL SUGGESTION_ID --revision REV --guard TOKEN
```

The guard isn't an access token. On open HTTP or without source-write
permission, give the suggestion and thread IDs to a local editor. Inspect
the same review on disk. A server's basename isn't a local path.

After a conflict, reread the source and discussion. You can reject the old
proposal without the old source, reattach or reopen the thread if needed,
and propose again against the new snapshot.

- Decisions are final. Neither accepting nor rejecting resolves the thread,
  and closing the thread doesn't cancel pending proposals.
- A pending proposal blocks **Delete thread**. Decide it separately. Don't
  accept it to clear the block.
- Editing or withdrawing messages, removing the highlight, and undoing
  those actions leave the proposal untouched. Restoring a deleted thread
  can't reopen a final decision.

### Interrupted acceptance

For project storage use the
[workspace recovery procedure](../guides/workspaces.md#recover-a-review) instead
of these single-file commands.

Use a trusted local directory on a
[supported filesystem](storage.md#storage-and-safety). The Markdown must be a
regular file, not a symlink. Acceptance replaces the file by rename, preserving
ordinary read/write/execute permissions, not necessarily ownership, ACLs or hard
links. Avoid simultaneous saves by editors: the final check cannot stop a write
after it.

The Markdown and sidecar are **not one atomic transaction**. Readers may briefly
see the new text and a still-pending proposal. `PATH.doct.txn` is reserved for
recovery. If doct reports **pending sync**, stop here and use
[sync recovery](../guides/offline-sync.md#recover-after-interruption), not
`accept`. The following steps are only for interrupted acceptance:

1. Stop other writers. Inspect the Markdown and
   `doct thread PATH THREAD_ID --json`. If the decision is already recorded and no
   recovery marker remains, do not resubmit it.
2. If the marker remains, other review writes are blocked. To complete the
   intended decision, retry `doct accept PATH SAME_SUGGESTION_ID` **without a
   stale `--revision`**. With verified matching files this can apply the edit if
   neither file was published, finish recording the decision if just the Markdown
   changed, or clear the marker if both were published. It does not infer success
   from matching replacement text alone.
3. If verification fails or the marker is corrupt, back up both files and the
   marker. Reconcile the exact source and discussion manually before moving the
   marker aside. Do not discard it just to unblock writes. Private `.doct-*`
   temporary files and directories may remain after a crash; do not share them.

This is not a backup or protection against power loss or hostile changes to the directory.

## Read less and follow changes

```text
doct search TARGET [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--json]
doct outline TARGET [--json]
doct section TARGET ID [--json]
doct changes TARGET [--since CURSOR] [--json]
doct watch TARGET [--since CURSOR] --json
```

For the [local handoff](../integrations/agents.md#try-a-handoff), try this
search before accepting or resolving:

```sh
doct search plan.md --query ownership --author Jo --assignee sam --status open --json
```

### Search results

Unlike `inbox`, [search](../guides/discussions.md#find-a-discussion) doesn't
assume the caller's handle and can find resolved discussions. Neither tool
uses a person's unread list. Source hits use non-overlapping ranges in the
original UTF-8 bytes, not screen columns or offsets into lowercased text.

`search --json` and the MCP `search` tool return `path`, `revision`, `document_id`
and two arrays. No matches means empty arrays, not an error.

| Array | Result fields |
| --- | --- |
| `source` | `start` (inclusive), `end` (exclusive) and `snippet` in source order. An empty query or a discussion filter gives no standalone source hits. |
| `threads` | `id`, `author`, optional `assignee`, `status`, `quote`, `original_quote`, optional `unhighlighted`, `location`, `snippet` and `messages` in review order. Only an attached `location` gives current coordinates. |

A query returns full current messages whose **body** matches. The author filter
selects a thread, not just that author's lines. With an author but no query,
`messages` contains that author's current messages. With neither, or for a
quote-only match, it can be empty. A snippet is reading context, **not** an
anchor. Use `thread` to inspect the full conversation and current controls before
acting.

For example, call MCP `search` with
`{"query":"ownership","assignee":"sam","status":"open"}`. Use `outline` and
`section` to read surrounding Markdown. The MCP server never accepts an alternate
path or session URL for these calls.

Only `query` may be explicitly empty. Supply a nonblank `author`, a valid
[assignment handle](#assignment-and-mentions) without `@` for `assignee` and
`open` or `resolved` for `status`, or omit the corresponding filters. MCP accepts
`author` only as a search filter, never to change the launch identity.

### Outline and section boundaries

`outline --json` returns `path`, `revision` and `sections` in source order. Each
has `id`, `heading`, `level`, `start` and `end`. The range uses zero-based UTF-8
bytes, end exclusive. It starts at the heading line and includes nested sections
up to the next heading of the same or higher rank. Both `#` and underlined
headings count; examples inside fenced code do not. Treat IDs as opaque: they
distinguish equal headings by occurrence, so renaming a heading or inserting a
duplicate can change which ID to use.

`section PATH ID` prints the exact Markdown slice, with syntax and original line
endings. Its JSON contains `path`, `revision`, `id` and `markdown`. Use `preamble`
for nonempty source before the first heading or a whole nonempty file without
headings. It is not a heading in the outline. Like `read`, plain section output
can contain terminal controls.

### Changes and watch cursors

To try this in the [handoff shell](../integrations/agents.md#try-a-handoff),
save a baseline, clear the sample assignment, and inspect the difference.
Use the current thread ID in `id`. This example changes only the disposable
review.

```bash
cursor=$(doct changes plan.md --json | jq -er .cursor) &&
  view=$(doct thread plan.md "$id" --json) &&
  rev=$(jq -er .revision <<<"$view") &&
  guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  doct unassign plan.md "$id" --revision "$rev" --guard "$guard" &&
  delta=$(doct changes plan.md --since "$cursor" --json) &&
  jq '{sections, threads, removed_sections, removed_threads}' <<<"$delta"
```

After processing that change, watch from the new cursor:

```bash
cursor=$(jq -er .cursor <<<"$delta") &&
  doct watch plan.md --since "$cursor" --json
```

The last command waits. Edit and save the file at the printed `Review file` path
from another terminal to see a line of JSON. Press Ctrl-C to stop. Without
`--since`, both commands start with a snapshot. `changes` returns once, even if
nothing changed. `watch` writes newline-delimited JSON, one change object per
line, without unchanged heartbeats. Save the last **processed** cursor and pass it
to either command to resume.

| Change field | Meaning |
| --- | --- |
| `path`, `revision`, `document_id`, `cursor` | Current file or URL, source digest, document ID (empty without a review), and new comparison point |
| `sections` | New or changed source records with outline fields plus exact source in `markdown`. A Markdown section stops at the **next heading of any level**. A nonempty Markdown preamble or a whole nonempty HTML document has ID `preamble` and level 0. HTML headings aren't indexed. |
| `threads` | New or changed visible discussions, including edits, withdrawals, mark changes, restored threads, placement, replies, assignments, suggestions and status, even for resolved threads |
| `removed_sections`, `removed_threads` | IDs no longer present in the current view, including deleted threads |
| `section_order`, `thread_order` | Ordering information when surviving IDs change relative order |

A visible [design answer](cli.md#design-questions) appears as
`messages[0].answer` with `answer_selection` on its thread. A change to
`answer_selection.stale` alone can return the thread again. Withdrawal
removes both fields. A later reply doesn't inherit them.

A change stream compares snapshots; it is **not an edit log**. Saves can coalesce.
Unchanged source shifted by an earlier edit need not be sent again; refresh
`outline` for current offsets. A cursor is neither a write guard nor a document
identifier. Reuse it only with the same review. It carries checksummed comparison
state, not authentication, and grows with heading and thread counts. Malformed
cursors fail. Shell argument and transport size limits apply; omit `--since` to
start over.

For [submitted feedback](../integrations/agents.md#receive-a-review) use
`feedback --after N`, not `changes` or `watch`. Its integer position counts sends
and finish in a single presentation. A send can include several comments
and replies. Edits and immediate replies don't advance that position.
The two kinds of cursor aren't interchangeable.

Replace changed thread records in your cache; don't append bodies to earlier
versions. Drop removed IDs. A withdrawn message keeps its ID with `deleted: true`
and an empty `body`. Changes don't carry private recovery data or recall text you
already received. If an action fails, inspect the current thread or trash before
choosing a new action, even at the same Markdown revision.
