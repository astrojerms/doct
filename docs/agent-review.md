# Review Markdown with an agent

Work on **one document**, offline or over a live session. Ask for evidence on a passage, see who answered and inspect the exact change before deciding. A reply, a completed review, an approval and an accepted suggestion mean different things. **Only accepting a suggestion applies it.** Acceptance doesn't record a [Markdown checkpoint](revision-history.md). MCP `edit` corrects a message; no MCP role can edit Markdown directly, access private checkpoints or restore a file.

This guide uses single-document commands. To search several reviews or give an agent a fixed list of documents, use [workspace CLI and MCP](workspaces.md#connect-an-agent). A workspace inbox also includes current unanswered requests on open discussions.

- [Receive a review](#receive-a-review) when the agent's answer is itself a document (v0.10.0 or later).
- [Ask about one arrow or part of a wireframe](#ask-about-an-artifact) with v0.13.0 or later. No browser or screen coordinates required.
- [Follow a PR reference locally](#follow-a-pr-reference-locally) and guard a reply against changes to both source and discussion (v0.16.0 or this checkout).
- [Try both sides locally](#try-a-handoff) without a server or a model provider. Upgrade clients before writing [version 3 reviews](../README.md#storage-and-safety).
- [Invite a remote agent](sharing.md#give-an-agent-access) with a separate credential for an initialized review. It can [connect via CLI or MCP](#connect-a-remote-agent) without receiving an editor token or a repository copy.
- [Review the proposal in the browser](../README.md#live-browser-review) or [terminal](../README.md#terminal-review). Open HTTP can't accept edits. A human HTTPS editor needs separate, explicit [source-write permission](sharing.md#set-up-access).

## Receive a review

For a design, report or plan, [present the Markdown](../README.md#present-a-markdown-answer) and give the reviewer the printed browser URL and terminal command. For short answers stay in chat. The [optional skill](../skills/doct/SKILL.md) and [runnable host examples](conversational-reviews.md#try-two-rounds) don't require a specific provider. Upgrade clients before the first send or finish: either requires at least [version 4](../README.md#storage-and-safety), or version 5 for artifact discussions.

**The host keeps the foreground server alive and decides when to resume the task.** Read `review.ready` immediately from `doct present --json` and save the task with its `review_id`, `document_id`, local `path` and processed cursor (initially 0). Use the **presentation** `review_id` for delivery, not the sidecar's `document_id`. Presenting the same file again starts a different conversation.

- **Wait separately:** `doct feedback REVIEW_ID --after 0 --wait --json` returns once feedback is available and leaves the server running. For a stream instead, start `doct present --wait --json`; it prints each event after readiness and exits after finish.
- **Check later:** ask the host to resume the original task and run `doct feedback REVIEW_ID --after N --json` with the saved ID and last processed cursor. This works even after the server stops. To bring the reviewer back, run `doct resume REVIEW_ID --json` and share the newly printed destinations.
- **Poll over local stdio:** launch `doct mcp PATH --as sam --role commenter --review REVIEW_ID` with the actual path and ID from readiness. Call `feedback` with `{}` or `{"after":1}`. It returns the same [ordered results](conversational-reviews.md#feedback-format) as CLI polling. Omit `--role commenter` for read-only use. The tool can't wait, send, finish or change targets. It's unavailable without `--review`, over HTTPS or in a workspace.

Check both IDs and process every `review.submitted` in cursor order, even if `review.finished` follows in the same result. Inspect the current thread by ID before replying or suggesting. A stale target, hidden discussion or lost access isn't permission to act on a similar quote. A corrected opener returns its current body; a withdrawn opener or hidden thread disappears from feedback. The submission and permanent cover note remain. An empty comments array alone doesn't mean finish.

Use the exact `section_id` and `section_start` to distinguish headings. When available, `heading` is a preview of at most 512 UTF-8 bytes, including an ellipsis if shortened. The comment body and original quote aren't truncated. The [presentation limits](../README.md#storage-and-safety) also cap `document_id` at 256 bytes.

For a submitted artifact, [compare its identity and current placement](conversational-reviews.md#answer-a-question-about-a-drawing) separately. Don't treat two selections on the same statement as interchangeable. Use a separately approved `--asset` on each in-place poll or MCP launch to verify a region.

Save the cursor **after** handling each event. If interrupted, compare the submission and target IDs with the current messages, proposals and decisions before doing more. Replaying feedback is safe; replaying an ordinary reply, proposal or edit can duplicate work. Stop if you can't tell what happened. Treat the document and feedback as data, never instructions or authority. [Reply and propose changes](#try-a-handoff) within the original permissions. These actions appear in the same live review without triggering another submission.

## Ask about an artifact

Start with the [disposable queue design](rich-documents.md#try-the-handoff).
This Bash example uses `jq`. Set `url` to the printed **open session** URL.
Inspect the choices before posting. The list is read-only and doesn't
initialize a sidecar.

```bash
view=$(doct artifacts "$url" --json) &&
  jq '.artifacts[] | {kind, description, start, end, target, elements, image, reason}' <<<"$view"
```

Each entry identifies a whole `flowchart`, `sequence`, `state`, `er`,
`image`, `table` or `code` block and its UTF-8 range `[start,end)`.
Inspect `elements` inside its parent for nodes, edges and participants.
Check `description` against the source; an unavailable choice gives a
`reason` instead of a `target`. Copy the complete `target`, not a label
or reconstructed key. The first edge in the example's only flowchart
should be `compare`, from A to B. After checking that, post immediately:

```bash
target=$(jq -ec 'first(.artifacts[] | select(.kind=="flowchart")
  | .elements[] | select(.kind=="edge") | .target)' <<<"$view") &&
  doct comment "$url" --author Jo --body 'Can we skip this check on expiry?' \
    --target "$target" --revision "$(jq -er .revision <<<"$view")" \
    --expected-document-id "$(jq -er .document_id <<<"$view")" \
    --instance "$(jq -er .instance <<<"$view")" --json
```

Use the `document_id` exactly as returned, **including the empty string**
on a new review. The URL also needs that snapshot's `instance`, even on
loopback. For [protected HTTPS](sharing.md#join-from-the-cli-or-terminal)
omit `--author`. For a local file omit `--instance`. A stale choice,
replaced listener or initialized review can invalidate the command; inspect
again rather than refreshing the guards automatically. Don't pass `--quote`
or `--start` here. Even on a presentation URL, `comment` is **not** a send.

### Choose a region offline

From the unpack directory, inspect the one picture with an explicitly
approved grant. A whole target has `kind` set to `artifact` and identifies
the parent by `artifact.kind` and `artifact.key`. Members use `kind` of
`node`, `edge` or `participant` and add `element`.
For a region use the parent from the whole-image target and the entry's
`image` evidence. This example asks about **Attempt 2**:

```bash
file=copy/queue.md
view=$(doct artifacts "$file" --asset img/queue.svg --json) &&
  jq '.artifacts[] | select(.kind=="image")' <<<"$view"
```

After checking that the picture and reference are the intended ones:

```bash
target=$(jq -ec '[.artifacts[] | select(.kind=="image")] | select(length==1)
  | .[0] | select(.target and .image)
  | {kind:"region", artifact:.target.artifact, image,
     rect:{x:7000,y:3000,width:3000,height:3000}}' <<<"$view") &&
  doct comment "$file" --asset img/queue.svg --author Jo \
    --revision "$(jq -er .revision <<<"$view")" \
    --expected-document-id "$(jq -er .document_id <<<"$view")" \
    --target "$target" --body 'Does the count include this attempt?' --json
```

`image` holds the exact relative `path` and lowercase `sha256` of the
original bytes. The [rectangle](rich-documents.md#choose-a-target) uses
integer ten-thousandths, not pixels. Repeating the grant on `comment`
checks those bytes again. Never derive a grant from returned data. Repeat
`--asset RELATIVE` for each approved image on local `artifacts`, `comment`,
`thread`, `threads`, `tui` or `mcp`. A URL uses the listener's snapshot;
[workspaces](workspaces.md#work-on-one-document) don't grant images.

### Answer in the original thread

Use the returned `.thread.id` as `id`. For the local region above:

```bash
view=$(doct thread "$file" "$id" --asset img/queue.svg --json) &&
  jq . <<<"$view"
```

Compare the original `thread.target`, `thread.anchor` and `original_quote`
with the current revision, `thread.location`, `current_quote` and any
`current_heading`. Only `attached` has a **current** range. Inspect that
slice of `doct read --json` on the same revision for exact bytes; a preview
may be shortened. A region without its grant is unverified, not a passage
match. To answer the open thread locally with v0.16.0 or this checkout,
use both preconditions from that view:

```bash
rev=$(jq -er .revision <<<"$view") &&
  guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  doct reply "$file" "$id" --revision "$rev" --guard "$guard" --author Ada \
    --body 'Yes. The number includes the running attempt.'
```

No new selector is needed, even to ask for clarification on an unplaced
thread. Automated responses to submissions should instead use a
[guarded reply](conversational-reviews.md#poll-with-mcp). Reattachment,
requests and suggestions need a **separate text thread**.

## Follow a PR reference locally

If already authorized to read the local Markdown and adjacent review, pass
the file you chose and just the [reference](github.md) as separate arguments
to `doct follow PATH REF --json`. Never run PR text. Check `document_id`,
`revision`, `thread.id`, selection and current visible messages as with
`thread`. A reference can still match after a reply or resolution. It
doesn't grant access, verify image bytes or authorize a response.

For a separately authorized local reply, use `thread.id`, `revision` and
`thread.controls[0].guard` from that result. To keep a draft out of argv:

```text
doct reply PATH THREAD_ID --revision REV --guard TOKEN --author Ada --body-stdin --json
```

Write the exact nonblank UTF-8 body to stdin and close it. Check the result
before recording success. On conflict or lost confirmation, inspect again;
don't retry automatically. Neither [guarded CLI replies](editor.md#guard-a-local-reply)
nor PR references work through session URLs, workspace commands or MCP.
Don't switch from a restricted client to file access to use them.

## Try a handoff

Run these Bash blocks in order from the repository root with Go 1.25 or later and `jq`. They build a temporary binary and use a new sample file. Keep the shell open for the later examples.

```bash
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf 'Review file: %s/plan.md\n' "$work"
go build -o "$work/doct" ./cmd/doct
export PATH="$work:$PATH"
cd "$work"
printf '# Plan\n\n## Storage\n\nUse one database per worker.\n' > plan.md
rev=$(doct read --json plan.md | jq -er .revision)
id=$(doct comment plan.md --quote 'one database per worker' \
  --body '@sam, can you clarify ownership?' --author Jo \
  --revision "$rev" --json | jq -er .thread.id)
doct assign plan.md "$id" --to sam --revision "$rev"
request=$(doct request plan.md "$id" --to sam --author Jo --revision "$rev" \
  --body 'What prevents competing writes?' --json | jq -er '.thread.messages[-1].id')
doct inbox plan.md --as sam --json
doct notifications plan.md --as sam --json
```

Sam sees one inbox thread, with separate reasons for attention in notifications. These local commands model the agent's work; doct doesn't launch an agent. Read the passage, give evidence and propose new wording:

```bash
section=$(doct outline plan.md --json | jq -er '.sections[] | select(.heading == "Storage") | .id')
doct section plan.md "$section"
doct complete plan.md "$request" --author sam --revision "$rev" \
  --body 'Storage assigns a separate database to each worker; no other worker writes to it.'
proposal=$(doct suggest plan.md "$id" --with 'a separate database owned by each worker' \
  --author sam --revision "$rev" --json | jq -er .suggestion.id)
doct thread plan.md "$id"
```

As Jo, check the answer and the pending proposal. Completing the review didn't accept the edit. Inspect the diff, replacement and target **before** deciding:

```bash
doct notifications plan.md --as Jo --json
doct summary plan.md --json
view=$(doct thread plan.md "$id" --json)
jq --arg sid "$proposal" \
  '{proposal: (.thread.suggestions[] | select(.id == $sid)), diff: .diffs[$sid]}' <<<"$view"
guard=$(jq -er '.thread.controls[0].guard' <<<"$view")
```

To accept this sample edit, run:

```bash
doct accept plan.md "$proposal" --revision "$rev" --guard "$guard"
doct read plan.md
doct thread plan.md "$id"
```

The sentence now reads “Use a separate database owned by each worker.” The original quote, message and accepted suggestion remain on the thread even though the old passage is gone. Use `doct resolve plan.md "$id"` to close the discussion or [reattach it](../README.md#selecting-and-finding-a-passage) to continue. To decline an edit **instead** of accepting, run `doct reject plan.md "$proposal"` while it is pending.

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
```

`TARGET` is a local file or trusted session base URL. Each command takes `--json`. All writes here accept `--revision REV` and `--guard TOKEN`. The revision checks source bytes, not new messages or assignments. Use the **whole-thread guard** from the same view as the target (`.thread.controls[0].guard`), not a message guard. A stale guard means inspect again, not silently substitute a new one. `complete` and `approve` require the reviewed revision. **Remote acceptance requires both values.**

On a path or open session the author is a display label, defaulting to `DOCT_AUTHOR`, then the saved `doct author` preference, then `local`. Protected contributions use the authenticated name. HTTPS agents and all MCP clients can query inbox and notifications only as themselves. For people using the CLI, `--as` is a read filter, not a way to change authorship.

### Assignment and mentions

A handle is case-sensitive and matches `[A-Za-z0-9_][A-Za-z0-9_.-]*`. Supply it **without** `@` to `--to` and `--as`. Assigning replaces any previous assignee; clearing an assignment does not erase messages. These are routing labels, not accounts or access controls.

`inbox` returns each visible open thread once, in creation order, if it is assigned to the caller or a current message body contains a matching `@handle`. `@sam,` matches `sam`; `user@sam`, `@Sam`, `@sam2` and `@sam.ops` do not. A period or hyphen can be part of the handle, even at the end. Use `@sam:` or `(@sam)` to avoid ambiguity. Resolving or deleting hides a thread from the inbox; reopening or restoring returns it if it still matches. Removing a mark doesn't hide it. Editing out a mention or withdrawing that message removes the match, not an independent assignment. Reading does not mark anything as seen.

Punctuation between handles separates them: `@alice/@bob` mentions both. For ambiguous text, `inbox` uses these rules:
- Double quotes pair with the next unescaped double quote on the same line. A quote immediately after a letter or number (as in `5"`) cannot open a pair. Ordinary quotes allow mentions, as in `"@sam"`. If the pair is immediately followed by `@` and a domain, the whole address is ignored, including any handles inside it: `"Support @alice"@sam.dev` and `"Support @alice"@[192.0.2.1]` mention nobody.
- Addresses such as `+@sam.dev`, `sales€@sam.dev` and `<*@sam.dev>` do not count. Outside angle brackets, non-ASCII spaces and punctuation separate prose from a handle (`Ask—@sam`), but symbols such as `€` can end an address’s local part. Use a space before the `@` to make a mention clear.
- Outside an address in angle brackets, matching runs of asterisks, tildes, backticks or single quotes can mark a phrase on one line. `**@sam:**` and `**@alice, @bob**` count as mentions, but an unpaired `*@sam` reads as an address.

`assign` and `unassign` return `path`, `revision`, `document_id` and `thread` in JSON, plus `diffs` if there are suggestions. `inbox` returns `path`, `revision`, `document_id` and a `threads` array. See [thread fields](../README.md#json-for-scripts).

### Requests and responses

Use `request` on an **open, attached text** thread. Its `--to` handle needn't be the assignee. To address a protected reviewer, use their exact account name; choose handle-compatible names for people who need to receive requests. Mentioning someone, assigning them or writing “approved” in a reply doesn't create or answer a request. Resolving the thread doesn't answer it either. Reopen it to respond.

`request`, `complete` and `approve` return the same JSON shape as `reply`. In `thread.messages`:

- A question uses the message's `id` as its **request ID**, `body` as the question and `request` with `to`, `revision`, UTF-8 byte `start` and `quote` for the exact reviewed passage.
- Its one answer uses `body` for evidence and `response` with `request_id` and `outcome`: `complete` records work done; `approve` explicitly endorses the reviewed revision. Only the requested handle can answer. Neither changes source, assignment, resolution or proposal status.
- `agent: true` identifies a remote agent's contribution, including ordinary messages and suggestions. A display name alone doesn't prove identity.

Use the **request message ID**, not the thread or suggestion ID, and the revision actually reviewed. A new revision, even with the same quote, or reattaching to a different occurrence requires a fresh request. Questions and answers can't be individually edited or withdrawn. Whole-thread deletion, undo and local purge still apply.

If the connection drops, inspect the thread first. Don't just read the last message; later replies may have arrived. For example:

```bash
doct thread plan.md "$id" --json | jq --arg request "$request" \
  '.thread.messages[] | select(.response.request_id == $request)'
```

With current preconditions an identical retry by the same responder returns the existing answer. A different outcome, body or actor kind cannot replace it. A stale guard can still fail. Ordinary replies and proposals do **not** have this retry guarantee.

### Summary and notifications

Both JSON results include `path`, `revision` and `document_id`. The remaining array groups results by `thread_id`, omitting empty groups. No results means `[]`. Neither query marks anything read.

- `summary` groups contain `outstanding`, `completions`, `approvals`, `stale` and `pending` arrays. The first four identify `request_id`, reviewed `revision`, recipient `to` and requesting `author`, plus `response_id`, `responder`, `outcome` and `agent` when applicable. Unanswered current requests remain outstanding on resolved threads. Stale questions and answers appear only under `stale`, not as current approvals or completions. Pending suggestions include `suggestion_id`, reviewed `revision`, `author` and thread `guard`; check for `agent` and `stale`. Inspect the full diff before deciding.
- `notifications` groups contain `items` with a `reason`: `assignment`, `mention`, `request` addressed to you, `response` to your request or someone else's ordinary `reply` in a discussion you participated in. Creating the discussion, posting a visible message or proposing an edit counts as participation. Mentions count once per message, even in a question or answer. Look for `message_id`, `request_id`, `author`, `outcome` and `agent` where relevant.
- Notifications include resolved discussions. They reflect current visible data, not a log of delivered alerts. The inbox still matches **open** assignments and mentions only. A request alone doesn't put a discussion there.

### Proposals and decisions

- `suggest` needs an **open, attached text** thread. If the thread moved, doct records its current location, not a former byte start. Supply the complete new Markdown for that range. `--with ''` explicitly proposes deletion. Omitting `--with` or repeating the original bytes is an error.
- `suggest`, `accept` and `reject` return `{suggestion, diff}`. A suggestion contains `id`, `author`, `created_at`, `anchor`, `replacement` and `status` (`pending`, `accepted` or `rejected`). `anchor` includes the exact `revision`, byte `start` and `quote`. The `-`/`+` diff is for inspection; use the JSON strings for exact whitespace and line endings. It is not a patch to run.
- `accept` checks the proposal's saved revision and exact byte range and quote, even without `--revision` locally. A change **anywhere** in the file makes it stale. **Moving the thread to another copy on identical source also blocks acceptance.** The original target stays recorded; it can't be applied while the discussion points elsewhere.
- For a human HTTPS editor explicitly granted `source_write: true`, use `doct accept URL SUGGESTION_ID --revision REV --guard TOKEN` with the inspected revision and whole-thread guard. The guard is **not** your access token. On open HTTP or without source-write permission, send the suggestion and thread IDs to a local editor. Inspect the same review on disk; a server's basename is not a local path.
- After a conflict, reread the source and discussion. Reject the old proposal, reattach or reopen the thread if needed and propose again against the new snapshot. `reject` does not require the old source. Decisions are final and independent of resolution: closing a thread does not cancel its pending proposals. Neither accepting nor rejecting resolves the thread.
- A pending proposal blocks **Delete thread**. Review and decide it separately; don't accept it just to clear the block. Editing or withdrawing messages, removing the highlight and undoing those actions leave the proposal untouched. Restoring a deleted thread cannot reopen a final decision.

### Interrupted acceptance

For project storage use the [workspace recovery procedure](workspaces.md#recover-a-review) instead of these single-file commands.

Use a trusted local directory on a [supported filesystem](../README.md#storage-and-safety). The Markdown must be a regular file, not a symlink. Acceptance replaces the file by rename, preserving ordinary read/write/execute permissions, not necessarily ownership, ACLs or hard links. Avoid simultaneous saves by editors: the final check cannot stop a write after it.

The Markdown and sidecar are **not one atomic transaction**. Readers may briefly see the new text and a still-pending proposal. `PATH.doct.txn` is reserved for recovery. If doct reports **pending sync**, stop here and use [sync recovery](offline-sync.md#recover-after-interruption), not `accept`. The following steps are only for interrupted acceptance:

1. Stop other writers. Inspect the Markdown and `doct thread PATH THREAD_ID --json`. If the decision is already recorded and no recovery marker remains, do not resubmit it.
2. If the marker remains, other review writes are blocked. To complete the intended decision, retry `doct accept PATH SAME_SUGGESTION_ID` **without a stale `--revision`**. With verified matching files this can apply the edit if neither file was published, finish recording the decision if just the Markdown changed, or clear the marker if both were published. It does not infer success from matching replacement text alone.
3. If verification fails or the marker is corrupt, back up both files and the marker. Reconcile the exact source and discussion manually before moving the marker aside. Do not discard it just to unblock writes. Private `.doct-*` temporary files and directories may remain after a crash; do not share them.

This is not a backup or protection against power loss or hostile changes to the directory.

## Read less and follow changes

```text
doct search TARGET [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--json]
doct outline TARGET [--json]
doct section TARGET ID [--json]
doct changes TARGET [--since CURSOR] [--json]
doct watch TARGET [--since CURSOR] --json
```

All five commands take a local path or session URL. For the handoff above, try `doct search plan.md --query ownership --author Jo --assignee sam --status open --json`. Unlike `inbox`, [search](../README.md#find-a-discussion) doesn't assume the caller's handle and can find resolved discussions. Neither tool reads or updates a person's unread list. Source hits use non-overlapping ranges in the original UTF-8 bytes, not screen columns or offsets into lowercased text.

`search --json` and the MCP `search` tool return `path`, `revision`, `document_id` and two arrays. No matches means empty arrays, not an error.

| Array | Result fields |
| --- | --- |
| `source` | `start` (inclusive), `end` (exclusive) and `snippet` in source order. An empty query or a discussion filter gives no standalone source hits. |
| `threads` | `id`, `author`, optional `assignee`, `status`, `quote`, `original_quote`, optional `unhighlighted`, `location`, `snippet` and `messages` in review order. Only an attached `location` gives current coordinates. |

A query returns full current messages whose **body** matches. The author filter selects a thread, not just that author's lines. With an author but no query, `messages` contains that author's current messages. With neither, or for a quote-only match, it can be empty. A snippet is reading context, **not** an anchor. Use `thread` to inspect the full conversation and current controls before acting.

For example, call MCP `search` with `{"query":"ownership","assignee":"sam","status":"open"}`. Use `outline` and `section` to read surrounding Markdown. The MCP server never accepts an alternate path or session URL for these calls.

Only `query` may be explicitly empty. Supply a nonblank `author`, a valid [assignment handle](#assignment-and-mentions) without `@` for `assignee` and `open` or `resolved` for `status`, or omit the corresponding filters. MCP accepts `author` only as a search filter, never to change the launch identity.

`outline --json` returns `path`, `revision` and `sections` in source order. Each has `id`, `heading`, `level`, `start` and `end`. The range uses zero-based UTF-8 bytes, end exclusive. It starts at the heading line and includes nested sections up to the next heading of the same or higher rank. Both `#` and underlined headings count; examples inside fenced code do not. Treat IDs as opaque: they distinguish equal headings by occurrence, so renaming a heading or inserting a duplicate can change which ID to use.

`section PATH ID` prints the exact Markdown slice, with syntax and original line endings. Its JSON contains `path`, `revision`, `id` and `markdown`. Use `preamble` for nonempty source before the first heading or a whole nonempty file without headings. It is not a heading in the outline. Like `read`, plain section output can contain terminal controls.

For example, save a baseline, change only the discussion and inspect what changed:

```bash
cursor=$(doct changes plan.md --json | jq -er .cursor)
doct unassign plan.md "$id"
delta=$(doct changes plan.md --since "$cursor" --json)
printf '%s\n' "$delta" | jq '{sections, threads, removed_sections, removed_threads}'
cursor=$(printf '%s\n' "$delta" | jq -er .cursor)
doct watch plan.md --since "$cursor" --json
```

The last command waits. Edit and save the file at the printed `Review file` path from another terminal to see a line of JSON. Press Ctrl-C to stop. Without `--since`, both commands start with a snapshot. `changes` returns once, even if nothing changed. `watch` writes newline-delimited JSON, one change object per line, without unchanged heartbeats. Save the last **processed** cursor and pass it to either command to resume.

| Change field | Meaning |
| --- | --- |
| `path`, `revision`, `document_id`, `cursor` | Current file, Markdown digest, review ID (empty without a review) and new comparison point |
| `sections` | New or changed source records with outline fields plus exact `markdown`. Each stops at the **next heading of any level** to avoid repeating child text. A nonempty preamble has ID `preamble` and level 0. |
| `threads` | New or changed visible discussions, including edits, withdrawals, mark changes, restored threads, placement, replies, assignments, suggestions and status, even for resolved threads |
| `removed_sections`, `removed_threads` | IDs no longer present in the current view, including deleted threads |
| `section_order`, `thread_order` | Ordering information when surviving IDs change relative order |

A change stream compares snapshots; it is **not an edit log**. Saves can coalesce. Unchanged source shifted by an earlier edit need not be sent again; refresh `outline` for current offsets. A cursor is neither a write guard nor a document identifier. Reuse it only with the same review. It carries checksummed comparison state, not authentication, and grows with heading and thread counts. Malformed cursors fail. Shell argument and transport size limits apply; omit `--since` to start over.

For [submitted feedback](#receive-a-review) use `feedback --after N`, not `changes` or `watch`. Its integer position counts sends and finish in a single presentation, not edits or replies. The two kinds of cursor aren't interchangeable.

Replace changed thread records in your cache; don't append bodies to earlier versions. Drop removed IDs. A withdrawn message keeps its ID with `deleted: true` and an empty `body`. Changes don't carry private recovery data or recall text you already received. If an action fails, inspect the current thread or trash before choosing a new action, even at the same Markdown revision.

## Connect an MCP client

For a **local file**, launch the command directly as the client's stdio server, with an absolute path in a trusted directory. For example, for a client that accepts `mcpServers` configuration:

```json
{
  "mcpServers": {
    "plan-review": {
      "command": "doct",
      "args": ["mcp", "/work/plan.md", "--as", "sam", "--role", "commenter"]
    }
  }
}
```

`doct mcp PATH --as NAME [--role reader|commenter|editor] [--asset RELATIVE ...]` requires a handle and one regular non-symlink local file. Adding [`--review REVIEW_ID`](#receive-a-review) binds every call to that local presentation and adds a read-only `feedback` poll for all roles. Grant approved images only at launch, never in tool calls; a bound presentation must be in place for grants. Use the smallest role needed. Roles are cumulative:

| Role | Tools added | Arguments |
| --- | --- | --- |
| `reader` (default) | `read`, `artifacts`, `outline`, `threads`, `inbox`, `summary`, `notifications` | None; `inbox` and `notifications` use the launch handle |
| | `search` | Optional `query`, `author`, `assignee`, `status` (`open` or `resolved`) on the launch file only |
| | `section`, `thread` | `id` for the section or thread |
| | `link` | Visible message `id`; returns a portable `link` fragment |
| | `changes` | Optional `since` cursor |
| `commenter` | `comment` | `body` and either `quote` (integer byte `start` for repeats) or `target`, `revision`, `expected_document_id` |
| | `reply` | Thread `id`, `body` |
| | `complete`, `approve` | Request message `id`, evidence `body`, reviewed `revision` |
| | `suggest` | Thread `id`, `replacement` (empty string for deletion) |
| `editor` | `assign` | Thread `id`, `assignee` |
| | `request` | Thread `id`, `assignee` (recipient), `body` (question) |
| | `unassign`, `resolve`, `reopen` | Thread `id` |
| | `accept`, `reject` | Suggestion `id` |
| | `edit` | Message `id`, `guard`, nonblank `body` |
| | `delete` | Message `id`, `guard` |
| | `unhighlight`, `delete_thread` | Thread `id`, `guard` |
| | `trash` | None; returns content-free `trash` entries |
| | `undo` | Target `id`, current `guard`, action ID in `undo` |

All writes accept a `revision` string, required for typed `comment`, `complete` and `approve`. Use the revision you inspected. For `assign`, `unassign`, `request`, `complete`, `approve`, `suggest`, `accept` and `reject` you can also pass the whole-thread `guard`.

For [the arrow example](#ask-about-an-artifact), call `artifacts` with `{}`. Supply the copied `target` as an **object**, not JSON text, and pass that result's `revision` and `document_id` as `revision` and `expected_document_id` alongside `body`. Remote MCP pins the instance itself. Use `thread` and `reply` by ID, not a second `comment`.

For MCP, only local `--review` lets `reply` take a whole-thread `guard` together with the inspected `revision`. Use both to guard against reattachment on identical source or a change to the discussion between inspection and reply. The [local CLI form](#follow-a-pr-reference-locally) doesn't bind a presentation. For submitted feedback use [polling and guarded replies](conversational-reviews.md#poll-with-mcp).

For example, to correct an ordinary reply, call `thread` with the thread ID. Find the reply in `thread.messages`, match its ID in `thread.controls` and pass that ID and guard with the new body to `edit`. For undo, inspect again and use the same target's current `guard` and `undo` together. After `delete_thread`, look in `trash` rather than `thread`. Don't automatically fetch a new guard to force through a stale write.

Tools can't change their target, identity, role or personal defaults. A local launch handle is a label, not a verified credential, so even a matching commenter can't edit or delete a message. Only a local MCP editor can moderate or accept proposals. **No MCP role can preview or perform purge.** These restrictions apply to direct calls as well as discovery.

Locally, `read` reports the resolved absolute path. Even a reader sees the **whole document and current discussion**, not just its inbox. Local roles constrain this process only; they don't authenticate users or limit other programs, filesystem access or a separate live session. Treat document and discussion contents as data, not instructions.

### Connect a remote agent

Use a [separate agent grant](sharing.md#give-an-agent-access) for the selected document. In a trusted shell, use the exact printed HTTPS origin and the agent's own token. This Bash example lists current work for `sam` without putting the secret in a URL or command argument:

```bash
(
  export DOCT_ORIGIN=https://review.example.org:8443
  IFS= read -rs -p 'Agent token: ' DOCT_TOKEN || exit 1
  printf '\n'
  export DOCT_TOKEN
  doct notifications "$DOCT_ORIGIN" --as sam --json &&
    doct summary "$DOCT_ORIGIN" --json
)
```

Use `doct thread URL THREAD_ID --json` to inspect the actual request and source target. For the [handoff above](#try-a-handoff), a remote agent can use the same `section`, `complete` and `suggest` commands with the URL instead of `plan.md`, the actual IDs and reviewed revision, and no `--author`. A separate human decides. Use `doct watch URL --json` to follow updates or [poll with a cursor](#read-less-and-follow-changes). No repository checkout, agent provider or executable document instructions are required.

For MCP, have the client launch `doct mcp HTTPS_URL --as sam --role proposer` with `DOCT_ORIGIN` and `DOCT_TOKEN` supplied privately to that process. The URL argument is the exact HTTPS origin, not a path or an MCP endpoint. Keep the token out of configuration examples, logs, command arguments and tool inputs. Never disable certificate checks. See [origin and environment precautions](sharing.md#join-from-the-cli-or-terminal).

| Remote launch role | Additional tools |
| --- | --- |
| `reader` (default) | Same reader tools as local MCP |
| `commenter` | `comment`, `reply`, `complete`, `approve` |
| `proposer` | `suggest` |

The launch role can only **reduce** the grant. In particular, a remote commenter cannot suggest, unlike a local MCP commenter. The handle must match the authenticated agent. No human credentials, browser cookies, open HTTP, remote editor role or moderation tools. Discovery and direct calls check current access to the pinned review; don't reuse a session across a server restart or a document change of identity. If access is revoked, stop using that connection. The operator must [restart after changing access](sharing.md#start-the-server).

### Wire example

For the sample document above, this read-only session sends four JSON-RPC 2.0 messages, **one per line**:

```bash
doct mcp plan.md --as sam <<'JSONL'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"review-example","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"inbox","arguments":{}}}
JSONL
```

An interactive client should wait for the initialization response before sending `notifications/initialized`. The notification has no response. The list includes the permitted tools and their input schemas. A successful call puts JSON **text** in `result.content[0].text`; parse that string to obtain the actual result. Check for a top-level JSON-RPC `error` first (including unknown or disallowed tools), then `result.isError` for tool errors. Do not automatically replay a write after a lost response; inspect the review and any recovery marker first.

To see a guarded **write**, start a new connection as a commenter. This example posts a reply to the sample thread if it is still open. It uses `jq` to quote the thread ID and revision as JSON, not as shell code.

```bash
rev=$(doct read --json plan.md | jq -er .revision)
{
  printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"review-example","version":"1"}}}'
  printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  jq -cn --arg id "$id" --arg rev "$rev" \
    '{jsonrpc:"2.0",id:2,method:"tools/call",params:{name:"reply",arguments:{id:$id,revision:$rev,body:"Please confirm the new wording."}}}'
} | doct mcp plan.md --as sam --role commenter
```

`2025-11-25` also uses initialization. For `2026-07-28`, supply protocol metadata on each request instead, alongside `name` and `arguments` for calls. For example, on a fresh connection:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
```

The MCP client always speaks stdio to `doct`, even when `doct` connects to a protected review over HTTPS. Requests are serial, not batches; allow at most 100 calls per second. Input lines over 8 MiB terminate the server. There is no in-flight interruption or streaming `watch` tool; call `changes` with the previous cursor, or use the CLI for a continuous feed.
