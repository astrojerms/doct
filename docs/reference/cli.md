# Command-line review

Use `doct` to read a file, discuss a passage, and inspect the result as
JSON. Discussion commands write to a separate **sidecar** file, not to
your Markdown or HTML.

[Try a review](#try-a-review) · [Read a document](#read-a-document) ·
[Review commands](#review-commands) · [Select a passage](#selecting-and-finding-a-passage) ·
[JSON for scripts](#json-for-scripts) · [Agent skill setup](#agent-skill-setup)

## Try a review

On a [supported system](storage.md#supported-systems-and-permissions), put
[doct](../getting-started/installation.md) and `jq` on `PATH`. Run this
block in Bash. It creates a new temporary directory, starts a discussion,
and replaces the selected sentence **only in the sample file**.

<!-- doct-example: cli -->
```bash
(
  set -euo pipefail
  work=$(mktemp -d "${TMPDIR:-/tmp}/doct.XXXXXXXX")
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

After the edit, look for `detached`: the quote is gone, but the thread
isn't. In the final JSON, `thread.location.state` is `attached` and
`thread.status` is `resolved`. Reattaching kept the first quote and both
messages in `plan.md.doct.json`.

The block returns you to your original directory. To inspect the result,
open the directory printed after `Review files:`. Remove that temporary
directory when you're done.

## Read a document

`doct read [--json] PATH` accepts one local UTF-8 file or a single-document
session URL. Put `--json` **before** the path. For a trusted local file:

```sh
doct read README.md
doct read --json README.md
```

Plain output preserves the original bytes, including line endings,
a missing final newline, and any [terminal controls](storage.md#what-travels-with-the-file).
Use `--json` for one object with these fields:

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

## Agent skill setup

```text
doct setup --help
doct setup install [--skills-dir DIR] [--json]
doct setup status [--skills-dir DIR] [--json]
doct setup uninstall [--skills-dir DIR] [--json]
```

Check help first. The v0.17.0 release doesn't include these commands.
See [Install the skill](../integrations/agent-hosts.md#install-the-skill)
for host activation and manual installation.

On Linux and macOS, `DIR` defaults to `$HOME/.agents/skills`. Supply one
absolute path or a path relative to the current directory. doct appends
`doct/SKILL.md`. It doesn't search for a project root or remember `DIR`.
The default requires an absolute `HOME`. Use the exact spelling of a
physical path without `..` components or symbolic links. Blank paths and
URLs aren't valid directories. Don't install inside doct's private storage
or use names reserved for reviews, such as `plan.md.doct.json` or
`plan.md.doct.txn`.

Choose a skills directory owned by you or root. Use a project directory
only if you trust everyone who can change it, including members of a
shared group. Setup rejects world-writable directories without the sticky
bit, which restricts who can rename or remove entries.

`install` creates missing directories privately and writes the bundled
file and a receipt at `doct/.doct-install`. `status` never writes. `uninstall`
removes only an intact managed package, not its parent.

Human output includes the path, state, and reload instructions. With
`--json`, success writes only one object to stdout. For example, after
installation, `doct setup status --json` might return:

```json
{"path":"/home/sam/.agents/skills/doct/SKILL.md","status":"current","changed":false}
```

`path` is absolute. `changed` is true only when this command changed the
installation. `status` describes the package **after** the operation:

| State | Meaning and next action |
| --- | --- |
| `absent` | No package. Install to add it. Another uninstall changes nothing. |
| `current` | Intact package matches this binary. Another install changes nothing. |
| `outdated` | Intact package differs from this binary. Install to refresh it. |
| `modified` | The receipt is valid, but the skill changed, is missing, or the package contains extra entries. Preserve your changes. |
| `unmanaged` | The package lacks a valid receipt. Even an identical manual copy stays manual. |

Install and uninstall refuse `modified` and `unmanaged` packages. Invalid
arguments, conflicts, and unsafe paths produce a nonzero exit, a diagnostic
on stderr, and empty stdout, even with `--json`. Even status can fail on
an unsafe path. See [skill setup troubleshooting](../troubleshooting.md#skill-setup-fails-or-the-host-cant-find-doct).

## Review commands

Run `doct --help` for usage. In the syntax below, replace uppercase words
with your values. Brackets mark optional arguments. Except for `reference`,
you can append `--json` to each command.

- **Local file:** `PATH` is the source, not `PATH.doct.json`. Prefix a
  filename starting with `-` with `./`. Single-file commands don't look up
  [workspace storage](../guides/workspaces.md#move-review-storage).
- **Live session:** use the trusted base URL as `PATH` except for the
  local-only commands below. On [protected HTTPS](../guides/sharing.md#join-from-the-cli-or-terminal),
  your credentials determine your identity and permissions. A human
  `reader` can inspect, a `commenter` can post and manage their own verified
  messages, and an `editor` can also initialize, change status, reattach,
  and moderate. [Agent grants](../guides/sharing.md#give-an-agent-access) differ.
- **Writes:** add `--revision REV` to require the exact source revision
  from `doct read --json PATH`. This doesn't detect new replies. Where
  shown, `--guard TOKEN` checks the state of the specified message or thread.
  A guard isn't an access token. If a check fails, inspect again before deciding.
- **IDs:** pass the exact ID, not a quote, row number, or abbreviation.
  Positional IDs must be nonblank UTF-8 and can't start with `-`.

### Find and inspect discussions

```text
doct search PATH [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved]
doct threads PATH [--open|--resolved] [--asset RELATIVE ...]
doct thread PATH THREAD_ID [--asset RELATIVE ...]
doct link PATH MESSAGE_ID
doct artifacts PATH [--asset RELATIVE ...]
```

[Search](../guides/discussions.md#find-a-discussion) reads one snapshot;
`--author` filters results. `threads` lists visible discussions in creation
order. Use a thread ID with `thread` to inspect its messages, placement,
and controls. `link` produces a [message link](../guides/discussions.md#link-to-a-message),
not a GitHub reference.

`artifacts` lists [targets for comments](../integrations/agents.md#ask-about-an-artifact)
without initializing a review. To verify images, repeat `--asset` for each
approved file relative to the local document directory. Grants apply to
one command only. Never pass `--asset` for a URL or workspace.

### Start or continue a discussion

```text
doct init PATH
doct highlight PATH --quote TEXT [--start N] [--author NAME]
doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct comment PATH --target JSON --revision REV --expected-document-id ID [--instance INSTANCE] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct reply PATH THREAD_ID --body TEXT [--author NAME]
doct resolve PATH THREAD_ID
doct reopen PATH THREAD_ID
doct reattach PATH THREAD_ID --quote TEXT [--start N]
```

- `init` starts an empty review or keeps the existing one. It's optional:
  the first successful `highlight` or `comment` also starts a review.
- `highlight` opens a thread without a message. `comment` opens one with
  a message. `reply` adds to any open thread, including a highlight.
  Bodies must be nonblank. [Display names](../guides/discussions.md#remember-a-display-name)
  don't override authenticated authorship.
- For a [text selection](#selecting-and-finding-a-passage), use `--quote`.
  For an artifact, use `--target` **instead of** `--quote` and `--start`.
  From the same `doct artifacts PATH --json` result, supply `revision` and
  `document_id` (use `--expected-document-id ''` if empty). On a URL,
  `--instance` is also required. Omit it locally.
- `resolve` and `reopen` set status. Repeating either is safe. Reopen a
  resolved thread before replying.
- `reattach` selects new text and restores a removed mark, even on a
  resolved text thread. It preserves the thread ID, original quote, messages,
  status, and suggestion targets. You can't reattach artifact threads.

### Manage messages and threads

CLI writes don't prompt. Check the ID and [matching guard](../guides/discussions.md#correct-a-reply-and-undo-a-withdrawal)
before you submit.

```text
doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN
doct delete PATH MESSAGE_ID --guard TOKEN
doct unhighlight PATH THREAD_ID --guard TOKEN
doct delete-thread PATH THREAD_ID --guard TOKEN
doct trash PATH
doct undo PATH ID --guard TOKEN --undo ACTION_ID
doct purge PATH ID [--confirm GUARD]
```

`delete` withdraws one message. `unhighlight` removes only the mark.
`delete-thread` hides the discussion; `trash` lists recoverable threads
without their text. For `undo`, use the message or thread ID, its guard,
and the action ID from its `undo` control. See [which actions are reversible](../guides/discussions.md#manage-a-discussion).

**Local only:** `purge` previews permanent removal of retained history for
a message or a deleted thread. Only a separate `--confirm` with the
[preview guard](../guides/discussions.md#purge-retained-content) discards it.
You can't undo a purge.

### Share a reference or guard a local reply

These commands require a local `.md` or `.markdown` path (case-insensitive,
no `://`) and its initialized adjacent review.

```text
doct reference PATH THREAD_ID
doct follow PATH REF
doct reply PATH THREAD_ID --revision REV --guard TOKEN (--body TEXT | --body-stdin) [--author NAME]
```

`reference` prints only a `doct:v1:` token and a newline. Use
`follow PATH REF --json` to [check the selection before sharing](../integrations/github.md#choose-and-inspect-locally).
This token isn't a guard, a grant of access, or a [workspace fragment](../guides/workspaces.md#link-to-a-passage-or-discussion).

For a [guarded reply](../integrations/vim.md#guard-a-local-reply), take
`revision` and `thread.controls[0].guard` from the **same** inspected
`thread` or `follow` JSON result. The guard checks the whole discussion.
Only this form accepts `--body-stdin` for exact nonblank UTF-8 text,
including line endings. Don't also pass `--body`.

### Related commands

See [agent review commands](review-commands.md#commands-and-json) for
assignment, review requests, responses, notifications and proposal decisions.
[Presentation and feedback commands](presentations.md#command-guide)
are separate; `doct comment` always posts immediately.
For `edit PATH` without a message ID, `checkpoint`, `history`, `show`,
`compare` and `restore`, see [local Markdown commands](../guides/revision-history.md#command-reference).
[Sync commands](../guides/offline-sync.md#command-reference) are local only and
guard both file pairs with a plan rather than `--revision`.

### Selecting and finding a passage

Quote the **exact source**, including syntax, whitespace, and line endings.
If an option value starts with `--`, join it to the option with `=`.
Shell quotes alone don't stop doct from reading a separate `---` argument
as an option. For example, to highlight the first delimiter in a local
`plan.md` that begins with `---`:

```sh
doct highlight plan.md --quote='---' --start 0
```

The same rule applies to other review values, such as
`--body='--verbose shows more detail'`.

If the text occurs more than once, doct reports candidate starts. Choose
one with `--start N`, a zero-based UTF-8 byte offset, not a character
count or screen column. In `éaaa`, the two starts for `aa` are 2 and 3.
A supplied start must match the quote.

An `attached` thread has a current byte range, end exclusive. After an edit,
multiple exact matches are `ambiguous`. A single match needs matching saved
context to attach; otherwise the thread is `detached`, as it is when the
quote disappears. A quote originally repeated has no such context evidence.
Check the passage before acting: nearby edits can prevent a match, and
identical wording and surroundings cannot prove identity. Use `reattach`
to choose explicitly.

### JSON for scripts

The [review commands](#review-commands) that accept `--json` return one
object with `revision`, an opaque `document_id`, and `path` (omitted for a
local `link`). Use `document_id` to check review identity and `revision`
to check source bytes. [Source reads](#read-a-document) have a different shape.

| Command | Additional fields |
| --- | --- |
| `init` | None |
| `threads` | `threads` array. Before initialization, `threads` is `[]` and `document_id` is `""`. This read creates no files. |
| `thread`, `follow`, writes returning one visible thread | `thread` and, if there are suggestions, `diffs` keyed by suggestion ID. `delete-thread` doesn't return the hidden thread. |
| `artifacts` | `artifacts` array and, on a URL, `instance` |
| `search` | `source` and `threads` arrays of [search hits](review-commands.md#read-less-and-follow-changes), not the full controls below |
| `link` | `link` |
| `trash` | `trash` controls without discussion text |
| `purge` | `id`, `scope` (`message` or `thread`), and for a message, `thread_id`. Preview adds `warning` and `guard`; confirmation reports `purged: true`. |

The separate preference command `doct author --json` returns `author`,
empty when unset.

#### Thread fields

| Thread field | Meaning |
| --- | --- |
| `id`, `author`, `created_at` | Stable thread ID, creator and RFC 3339 UTC timestamp |
| `status`, `original_quote` | `open` or `resolved`, and the first selected text |
| `anchor` | Latest explicit selection: `revision`, `start`, `quote` and optional context evidence |
| `target` | Only for [artifact discussions](../guides/workflows.md#discuss-an-artifact): original structured selection alongside the immutable `anchor` |
| `location` | Current `state`; only `attached` includes `start` and `end`. Unplaced artifacts have a `reason`. |
| `current_quote`, `current_heading` | Current source previews for attached artifacts, when available; use `location` on this revision for exact bytes |
| `messages` | Ordered array of objects with `id`, `author`, `created_at` and `body`; `[]` for a new highlight |
| `unhighlighted` | True when the mark was deliberately removed, independent of `location` |
| `controls` | Thread then message controls. Match by `id`; use `guard` and applicable `manage`, `undo` (action ID) and `purge` fields. |
| `assignee` | Optional handle of the current assignee |
| `suggestions` | Optional array of [proposals and decisions](review-commands.md#proposals-and-decisions), each with its own anchor |

A message can also have `edited_at` and `edited_by`. The editor is `local`
for direct file edits, `open` on open loopback, the account name on HTTPS
or the launch handle for MCP. It doesn't replace the original author.
A withdrawn message has `deleted: true` and an empty `body`. Don't treat
it as a missing thread.
[Review messages](review-commands.md#requests-and-responses) can include
`request` or `response`. `agent: true` marks a remote agent's contribution
on a message or suggestion, not the whole thread.

Use `location`, not `anchor.start`, for current offsets.

#### Errors and retries

Argument errors, invalid input, and stale revisions produce a nonzero exit
status, a diagnostic on stderr, and no stdout, including with `--json`.
If output delivery fails after a write, inspect the review before retrying:
the change may already be saved.
