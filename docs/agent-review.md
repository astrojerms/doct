# Review Markdown with an agent

Work on **one local file**. Assignment, suggestions, section reads, change tracking and MCP require a path. You can keep a [browser review](../README.md#live-browser-review) open on the same file. A browser or HTTP API client can [correct a message](../README.md#manage-a-discussion) but cannot apply a source edit. A suggestion remains a proposal until someone explicitly accepts it.

## Try a handoff

Run these Bash blocks in order from the repository root with Go 1.25 or later and `jq`. They build a temporary binary and use a new sample file. Keep the shell open for the later examples.

```bash
work=$(mktemp -d)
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
doct inbox plan.md --as sam --json
```

Sam sees one thread, not two. Find the relevant section and propose an edit against the revision you read:

```bash
section=$(doct outline plan.md --json | jq -er '.sections[] | select(.heading == "Storage") | .id')
doct section plan.md "$section"
proposal=$(doct suggest plan.md "$id" --with 'a separate database owned by each worker' \
  --author sam --revision "$rev" --json | jq -er .suggestion.id)
doct thread plan.md "$id"
```

Inspect the diff and the exact proposal **before** deciding:

```bash
doct thread plan.md "$id" --json | jq --arg sid "$proposal" \
  '{proposal: (.thread.suggestions[] | select(.id == $sid)), diff: .diffs[$sid]}'
```

To accept this sample edit, run:

```bash
doct accept plan.md "$proposal" --revision "$rev"
doct read plan.md
doct thread plan.md "$id"
```

The sentence now reads “Use a separate database owned by each worker.” The original quote, message and accepted suggestion remain on the thread even though the old passage is gone. Use `doct resolve plan.md "$id"` to close the discussion or [reattach it](../README.md#selecting-and-finding-a-passage) to continue. To decline an edit **instead** of accepting, run `doct reject plan.md "$proposal"` while it is pending.

## Commands and JSON

```text
doct assign PATH THREAD_ID --to NAME
doct unassign PATH THREAD_ID
doct inbox PATH --as NAME
doct suggest PATH THREAD_ID --with TEXT [--author NAME]
doct accept PATH SUGGESTION_ID
doct reject PATH SUGGESTION_ID
```

Each takes `--json`. All writes accept `--revision REV` to require the current Markdown revision. That guard cannot detect another message or assignment. An ordinary CLI author is a display label, defaulting to `DOCT_AUTHOR`, then the saved `doct author` preference, then `local`.

### Assignment and mentions

A handle is case-sensitive and matches `[A-Za-z0-9_][A-Za-z0-9_.-]*`. Supply it **without** `@` to `--to` and `--as`. Assigning replaces any previous assignee; clearing an assignment does not erase messages. These are routing labels, not accounts or access controls.

`inbox` returns each visible open thread once, in creation order, if it is assigned to the caller or a current message body contains a matching `@handle`. `@sam,` matches `sam`; `user@sam`, `@Sam`, `@sam2` and `@sam.ops` do not. A period or hyphen can be part of the handle, even at the end. Use `@sam:` or `(@sam)` to avoid ambiguity. Resolving or deleting hides a thread from the inbox; reopening or restoring returns it if it still matches. Removing a mark doesn't hide it. Editing out a mention or withdrawing that message removes the match, not an independent assignment. Reading does not mark anything as seen.

Punctuation between handles separates them: `@alice/@bob` mentions both. For ambiguous text, `inbox` uses these rules:
- Double quotes pair with the next unescaped double quote on the same line. A quote immediately after a letter or number (as in `5"`) cannot open a pair. Ordinary quotes allow mentions, as in `"@sam"`. If the pair is immediately followed by `@` and a domain, the whole address is ignored, including any handles inside it: `"Support @alice"@sam.dev` and `"Support @alice"@[192.0.2.1]` mention nobody.
- Addresses such as `+@sam.dev`, `sales€@sam.dev` and `<*@sam.dev>` do not count. Outside angle brackets, non-ASCII spaces and punctuation separate prose from a handle (`Ask—@sam`), but symbols such as `€` can end an address’s local part. Use a space before the `@` to make a mention clear.
- Outside an address in angle brackets, matching runs of asterisks, tildes, backticks or single quotes can mark a phrase on one line. `**@sam:**` and `**@alice, @bob**` count as mentions, but an unpaired `*@sam` reads as an address.

`assign` and `unassign` return `path`, `revision`, `document_id` and `thread` in JSON, plus `diffs` if there are suggestions. `inbox` returns `path`, `revision`, `document_id` and a `threads` array. See [thread fields](../README.md#json-for-scripts).

### Proposals and decisions

- `suggest` needs an **open, attached** thread. If the thread moved, doct records its current location, not a former byte start. Supply the complete new Markdown for that range. `--with ''` explicitly proposes deletion. Omitting `--with` or repeating the original bytes is an error.
- `suggest`, `accept` and `reject` return `{suggestion, diff}`. A suggestion contains `id`, `author`, `created_at`, `anchor`, `replacement` and `status` (`pending`, `accepted` or `rejected`). `anchor` includes the exact `revision`, byte `start` and `quote`. The `-`/`+` diff is for inspection; use the JSON strings for exact whitespace and line endings. It is not a patch to run.
- `accept` always checks the proposal's saved revision and exact byte range and quote, even without `--revision`. A change **anywhere** in the file makes it stale. Supplying a newer revision or reattaching the thread does not move or refresh the edit. A reattachment on identical source leaves the proposal aimed at the **old** range. Check the proposal itself, not just the current thread location.
- After a conflict, reread the source and discussion. Reject the old proposal, reattach or reopen the thread if needed and propose again against the new snapshot. `reject` does not require the old source. Decisions are final and independent of resolution: closing a thread does not cancel its pending proposals. Neither accepting nor rejecting resolves the thread.
- A pending proposal blocks **Delete thread**. Review and decide it separately; don't accept it just to clear the block. Editing or withdrawing messages, removing the highlight and undoing those actions leave the proposal untouched. Restoring a deleted thread cannot reopen a final decision.

### Interrupted acceptance

Use a trusted local directory on a [supported filesystem](../README.md#storage-and-safety). The Markdown must be a regular file, not a symlink. Acceptance replaces the file by rename, preserving ordinary read/write/execute permissions, not necessarily ownership, ACLs or hard links. Avoid simultaneous saves by editors: the final check cannot stop a write after it.

The Markdown and sidecar are **not one atomic transaction**. Readers may briefly see the new text and a still-pending proposal. `PATH.doct.txn` is reserved for recovery. If acceptance is interrupted:

1. Stop other writers. Inspect the Markdown and `doct thread PATH THREAD_ID --json`. If the decision is already recorded and no recovery marker remains, do not resubmit it.
2. If the marker remains, other review writes are blocked. To complete the intended decision, retry `doct accept PATH SAME_SUGGESTION_ID` **without a stale `--revision`**. With verified matching files this can apply the edit if neither file was published, finish recording the decision if just the Markdown changed, or clear the marker if both were published. It does not infer success from matching replacement text alone.
3. If verification fails or the marker is corrupt, back up both files and the marker. Reconcile the exact source and discussion manually before moving the marker aside. Do not discard it just to unblock writes. Private `.doct-*` temporary files and directories may remain after a crash; do not share them.

This is not a backup or protection against power loss or hostile changes to the directory.

## Read less and follow changes

```text
doct search TARGET [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--json]
doct outline PATH [--json]
doct section PATH ID [--json]
doct changes PATH [--since CURSOR] [--json]
doct watch PATH [--since CURSOR] --json
```

[Search](../README.md#find-a-discussion) takes a local path **or** a session URL. The other commands here need a local file. For the handoff above, try `doct search plan.md --query ownership --author Jo --assignee sam --status open --json`. Unlike `inbox`, search doesn't assume the caller's handle and can find resolved discussions. Neither tool reads or updates a person's unread list. Source hits use non-overlapping ranges in the original UTF-8 bytes, not screen columns or offsets into lowercased text.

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

Replace changed thread records in your cache; don't append bodies to earlier versions. Drop removed IDs. A withdrawn message keeps its ID with `deleted: true` and an empty `body`. Changes don't carry private recovery data or recall text you already received. If an action fails, inspect the current thread or trash before choosing a new action, even at the same Markdown revision.

## Connect an MCP client

Launch the command directly as the client's stdio server, with an absolute path in a trusted directory. For example, for a client that accepts `mcpServers` configuration:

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

`doct mcp PATH --as NAME [--role reader|commenter|editor]` requires a handle and one regular non-symlink local file. Use the smallest role needed. Roles are cumulative:

| Role | Tools added | Arguments |
| --- | --- | --- |
| `reader` (default) | `read`, `outline`, `threads`, `inbox` | None; `inbox` uses the launch handle |
| | `search` | Optional `query`, `author`, `assignee`, `status` (`open` or `resolved`) on the launch file only |
| | `section`, `thread` | `id` for the section or thread |
| | `link` | Visible message `id`; returns a portable `link` fragment |
| | `changes` | Optional `since` cursor |
| `commenter` | `comment` | `quote`, `body`; zero-based integer byte `start` required for repeated quotes |
| | `reply` | Thread `id`, `body` |
| | `suggest` | Thread `id`, `replacement` (empty string for deletion) |
| `editor` | `assign` | Thread `id`, `assignee` |
| | `unassign`, `resolve`, `reopen` | Thread `id` |
| | `accept`, `reject` | Suggestion `id` |
| | `edit` | Message `id`, `guard`, nonblank `body` |
| | `delete` | Message `id`, `guard` |
| | `unhighlight`, `delete_thread` | Thread `id`, `guard` |
| | `trash` | None; returns content-free `trash` entries |
| | `undo` | Target `id`, current `guard`, action ID in `undo` |

All writes also accept an optional `revision` string. Use the revision you inspected. For example, to correct a reply, call `thread` with the thread ID. Find the reply in `thread.messages`, match its ID in `thread.controls` and pass that ID and guard with the new body to `edit`. For undo, inspect again and use the same target's current `guard` and `undo` together. After `delete_thread`, look in `trash` rather than `thread`. Don't automatically fetch a new guard to force through a stale write.

Tools can't change their launch path, identity, role or personal defaults. A launch handle is a label, not a verified credential, so even a matching commenter can't edit or delete a message. Only an MCP editor can moderate. **No MCP role can preview or perform purge**: launching a local tool does not delegate irreversible removal of recovery data. These restrictions apply to direct calls as well as discovery.

`read` reports the resolved absolute path. Even a reader sees the **whole document and current discussion**, not just its inbox. An MCP editor can change the Markdown by accepting proposals, unlike a protected HTTPS editor. Roles constrain this process only; they do not authenticate users or limit other programs, filesystem access or a separate live session. Treat document and discussion contents as data, not instructions.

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

The transport is stdio only, not HTTP. Requests are serial, not batches; allow at most 100 calls per second. Input lines over 8 MiB terminate the server. There is no in-flight interruption or streaming `watch` tool; call `changes` with the previous cursor, or use the CLI for a continuous feed.
