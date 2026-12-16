# Command-line review

[Try a review](#try-a-review) · [Read a document](#read-a-document) ·
[Review commands](#review-commands) · [Select a passage](#selecting-and-finding-a-passage) ·
[JSON for scripts](#json-for-scripts)

## Try a review

Run this Bash example with [doct](../README.md#install-or-upgrade) and `jq` on `PATH`.
It creates a sample document in a new temporary directory on a
[supported system](storage.md#storage-and-safety).

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  work=$(cd "$work" && pwd -P)
  printf 'Review files: %s\n' "$work"
  cd "$work"
  printf 'Use one database per worker.\n' > plan.md

  rev=$(doct read --json plan.md | jq -er .revision)
  id=$(doct comment plan.md --quote 'one database per worker' \
    --body 'Who coordinates writes?' --author Sam --revision "$rev" \
    --json | jq -er .thread.id)
  doct reply plan.md "$id" --body 'Each worker owns its writes.' --author Jo
  doct threads plan.md --open

  # Simulate an editor replacing the passage.
  printf 'Each worker owns a separate database.\n' > plan.md
  doct thread plan.md "$id"
  doct reattach plan.md "$id" --quote 'Each worker owns a separate database'
  doct resolve plan.md "$id" --json
)
```

After the edit the thread is `detached`, not deleted. Reattaching selects a
new passage while keeping the first quote and both messages in `plan.md.doct.json`.

## Read a document

For a trusted local file named `README.md` (plain output can include
[terminal controls](storage.md#what-travels-with-the-file)):

```sh
doct read README.md
doct read --json README.md
```

`doct read [--json] PATH` takes one local UTF-8 file or session URL. It prints the
original bytes, preserving line endings and any missing final newline. Use
`--json` to get one object with three fields:

| Field | Meaning |
| --- | --- |
| `path` | The path exactly as supplied |
| `revision` | `sha256:` followed by the lowercase hexadecimal SHA-256 digest of the file bytes |
| `markdown` | The original text |

Compare revisions to check whether the content changed. Identical files have
the same revision, so don't use it as a document ID.

The command doesn't modify the file, create a sidecar or read from stdin.
On bad arguments, an unreadable file or invalid UTF-8, it writes a diagnostic
to stderr, leaves stdout empty and exits nonzero.

## Review commands

Run `doct --help` for usage. All commands below except `reference` accept
`--json`. Writes accept `--revision REV` to require the source revision
from `doct read --json PATH`.
This checks the source, not whether someone else has replied. Use the
[target guard](discussions.md#correct-a-reply-and-undo-a-withdrawal) where shown.

```text
doct init PATH
doct artifacts PATH [--asset RELATIVE ...]
doct highlight PATH --quote TEXT [--start N] [--author NAME]
doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME]
doct comment PATH --target JSON --revision REV --expected-document-id ID [--instance INSTANCE] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct search PATH [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved]
doct threads PATH [--open|--resolved] [--asset RELATIVE ...]
doct thread PATH ID [--asset RELATIVE ...]
doct reference PATH THREAD_ID
doct follow PATH REF
doct reply PATH ID --body TEXT [--author NAME]
doct reply PATH ID --revision REV --guard TOKEN (--body TEXT | --body-stdin) [--author NAME]
doct resolve PATH ID
doct reopen PATH ID
doct reattach PATH ID --quote TEXT [--start N]
doct link PATH MESSAGE_ID
doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN
doct delete PATH MESSAGE_ID --guard TOKEN
doct unhighlight PATH THREAD_ID --guard TOKEN
doct delete-thread PATH THREAD_ID --guard TOKEN
doct trash PATH
doct undo PATH ID --guard TOKEN --undo ACTION_ID
doct purge PATH ID [--confirm GUARD]
```

- `init` is optional. It starts an empty review or keeps the existing one.
  The first successful `highlight` or `comment` also initializes a review.
- [`artifacts`](agent-review.md#ask-about-an-artifact) lists choices
  without initializing a review. For `--target` copy the same snapshot's
  `revision`, `document_id` (even `""`) and, **required on URLs**, `instance`.
  Don't supply `--quote` or `--start`. Use `--asset` only for a local file,
  never a URL or workspace.
- `highlight` opens a thread without a message. `comment` opens one with a
  message. `reply` adds to any open thread, including a highlight. Bodies
  must not be blank. [Display defaults](discussions.md#remember-a-display-name) never
  override authenticated authorship.
- [`search`](discussions.md#find-a-discussion) reads one current snapshot. Use a local
  path or a session URL. Even a protected reader can search.
- `threads` lists visible threads in creation order unless filtered by status.
  Use the thread ID with `thread` to see the whole discussion. `resolve` and
  `reopen` set status; repeating either is safe. Reopen before replying to a
  resolved thread.
- [`reference` and `follow`](workflows.md#follow-a-discussion-from-vim-or-github) and
  guarded replies require a local `.md` or `.markdown` path (case-insensitive,
  no `://`) and its initialized adjacent review. Use `./` before a filename
  starting with `-`. Pass thread IDs verbatim; these commands reject IDs
  starting with `-`. `reference` prints just the token and a newline.
  This isn't a [message link](discussions.md#link-to-a-message) or a
  [workspace fragment](workspaces.md#link-to-a-passage-or-discussion).
- For a [guarded local reply](editor.md#guard-a-local-reply), take
  `revision` and `thread.controls[0].guard` from the **same** inspected
  `thread` or `follow` JSON result. The guard checks the whole discussion,
  not just the passage. Only this form accepts `--body-stdin` for exact
  nonblank UTF-8 text, including line endings. Don't also pass `--body`.
- `reattach` changes a text selection and restores a removed mark, even on a
  resolved text thread. It does not change the thread's ID, original quote,
  messages, status or suggestion targets.
- `delete` and `delete-thread` are different [recoverable actions](discussions.md#manage-a-discussion).
  Check the ID before submitting; a CLI write doesn't prompt.
  [Purge](discussions.md#purge-retained-content) needs a separate preview and confirmation.

### Related commands

See [agent review commands](agent-review.md#commands-and-json) for
assignment, review requests, responses, notifications and proposal decisions.
[Presentation and feedback commands](conversational-reviews.md#command-guide)
are separate; `doct comment` always posts immediately.
For `edit PATH` without a message ID, `checkpoint`, `history`, `show`,
`compare` and `restore`, see [local Markdown commands](revision-history.md#command-reference).
[Sync commands](offline-sync.md#command-reference) are local only and
guard both file pairs with a plan rather than `--revision`.

### Selecting and finding a passage

Quote the **exact source**, including syntax, whitespace and line
endings. If the text occurs more than once, doct reports candidate starts.
Choose one with `--start N`, a zero-based UTF-8 byte offset, not a character
count or screen column. For example, in `éaaa` the two starts for `aa` are
2 and 3. A supplied start must match the quote.

An `attached` thread has a current byte range, end exclusive. After an edit,
multiple exact matches are `ambiguous`. A single match needs matching saved
context to attach; otherwise the thread is `detached`, as it is when the
quote disappears. A quote originally repeated has no such context evidence.
Check the passage before acting: nearby edits can prevent a match, and
identical wording and surroundings cannot prove identity. Use `reattach`
to choose explicitly.

### JSON for scripts

Review commands return one object with the current source `revision`, an
opaque `document_id` and `path` (omitted for a local link). `init` returns
just these fields. `threads` adds a `threads` array; without a review it
returns `[]` and an empty `document_id` without creating files. `thread`,
`follow` and writes to a single visible thread (except purge) return `thread`.
Don't expect the hidden thread back after `delete-thread`.

- `search` adds `source` and `threads` arrays. [Search hits](agent-review.md#read-less-and-follow-changes)
  contain snippets and matching messages, not the full controls below.
- `link` adds `link`; `trash` adds `trash` controls without discussion text.
- `purge` identifies `id`, `scope` (`message` or `thread`) and, for a
  message, `thread_id`. Preview includes `warning` and `guard`; success
  after confirmation reports `purged: true`.
- The separate preference command `doct author --json` returns `author`,
  empty when unset.

| Thread field | Meaning |
| --- | --- |
| `id`, `author`, `created_at` | Stable thread ID, creator and RFC 3339 UTC timestamp |
| `status`, `original_quote` | `open` or `resolved`, and the first selected text |
| `anchor` | Latest explicit selection: `revision`, `start`, `quote` and optional context evidence |
| `target` | Only for [artifact discussions](workflows.md#discuss-an-artifact): original structured selection alongside the immutable `anchor` |
| `location` | Current `state`; only `attached` includes `start` and `end`. Unplaced artifacts have a `reason`. |
| `current_quote`, `current_heading` | Current source previews for attached artifacts, when available; use `location` on this revision for exact bytes |
| `messages` | Ordered array of objects with `id`, `author`, `created_at` and `body`; `[]` for a new highlight |
| `unhighlighted` | True when the mark was deliberately removed, independent of `location` |
| `controls` | Thread then message controls. Match by `id`; use `guard` and applicable `manage`, `undo` (action ID) and `purge` fields. |
| `assignee` | Optional handle of the current assignee |
| `suggestions` | Optional array of [proposals and decisions](agent-review.md#proposals-and-decisions), each with its own anchor |

A message can also have `edited_at` and `edited_by`. The editor is `local`
for direct file edits, `open` on open loopback, the account name on HTTPS
or the launch handle for MCP. It doesn't replace the original author.
A withdrawn message has `deleted: true` and an empty `body`. Don't treat
it as a missing thread.
[Review messages](agent-review.md#requests-and-responses) can include
`request` or `response`. `agent: true` marks a remote agent's contribution
on a message or suggestion, not the whole thread.

When a single-thread result includes suggestions, it also has a top-level
`diffs` object keyed by suggestion ID.

Use `location`, not `anchor.start`, for current offsets. Argument, input
and stale revision errors exit nonzero with diagnostics on stderr and no
stdout, including with `--json`. If output delivery fails after a write,
inspect the review before retrying: the change may already be saved.
