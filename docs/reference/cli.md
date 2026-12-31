# Command-line review

Use `doct` to read a file, discuss a passage, and inspect the result as
JSON. Discussion commands write to a separate **sidecar** file, not to
your Markdown or HTML.

[Try a review](#try-a-review) · [Demo](#demo) · [Read a document](#read-a-document) ·
[Review commands](#review-commands) · [Design questions](#design-questions) ·
[Select a passage](#selecting-and-finding-a-passage) ·
[JSON for scripts](#json-for-scripts) · [Agent skill setup](#agent-skill-setup) ·
[Presentations and feedback](presentations.md#command-guide)

## Get help for a command

Run `doct help comment` for the command's arguments, supported targets,
output, and an example. Replace `comment` with the top-level command you
want to look up. Help doesn't open a review or read from stdin. Use
`doct --help` for the complete command list.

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

## Demo

`doct demo [--html] [--json]` starts a fresh
[temporary presentation](presentations.md#command-guide) in the foreground
on Linux and macOS. The default is the built-in Markdown sample (v0.18.0
or later). Use `--html` to try the document-first browser view with an
outline and an expandable walkthrough. Both modes use built-in sources;
neither reads stdin or project files. The command doesn't accept paths,
asset grants, or listener options, and doesn't open a browser or start an
agent. **Anyone who can reach the loopback port can read and participate
without a login.** Don't forward it.

Open the printed URL or run the printed `doct tui` command in another
terminal. [Queue a question on **30 seconds** and send the review](../getting-started/first-review.md).
While submissions are open, follow-up replies queue too. The sample starts
without [host activity](presentations.md#host-activity) or saved drafts.
Ctrl-C stops the server but keeps the files. To discard just that sample,
[archive and clean it up by ID](../getting-started/first-review.md#clean-up).

With `--json`, stdout contains only one newline-terminated
[`review.ready` object](presentations.md#readiness-streams-and-pages)
with `temporary: true`. Read it without waiting for exit. Invalid inputs
or startup failure produce a nonzero exit, a diagnostic on stderr, and
empty stdout.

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
| `markdown` | The original text, even for HTML |

Compare revisions to check whether the content changed. Identical files have
the same revision, so don't use it as a document ID.

The command doesn't modify the file, create a sidecar or read from stdin.
On bad arguments, an unreadable file or invalid UTF-8, it writes a diagnostic
to stderr, leaves stdout empty and exits nonzero.

## Agent skill setup

```text
doct doctor [--host codex|claude | --skills-dir DIR] [--json]
doct setup --help
doct setup install [--host codex|claude | --skills-dir DIR] [--json]
doct setup status [--host codex|claude | --skills-dir DIR] [--json]
doct setup uninstall [--host codex|claude | --skills-dir DIR] [--json]
```

These commands work offline on Linux and macOS starting in v0.18.0.
They don't run a host, edit its settings, or start a review. See
[Install the skill](../integrations/agent-hosts.md#install-the-skill)
for host controls and manual installation.

### Select one directory

| Option | Skills directory |
| --- | --- |
| No option or `--host codex` | `$HOME/.agents/skills` |
| `--host claude` | `$HOME/.claude/skills` |
| `--skills-dir DIR` | Absolute path or path relative to the current directory, such as `.agents/skills` |

doct appends `doct/SKILL.md`. It doesn't search for hosts, other copies,
or a project root. Repeat the same choice on every command. Don't combine
or repeat selectors. The default and both host shortcuts require an
absolute `HOME`. Use the exact spelling of a physical path without `..`
components. Blank paths and URLs aren't valid directories. Don't install
inside doct's private storage or use names reserved for reviews, such as
`plan.md.doct.json` or `plan.md.doct.txn`.

Choose a skills directory owned by you or root. Use a project directory
only if you trust everyone who can change it, including members of a
shared group. Setup rejects world-writable directories without the sticky
bit, which restricts who can rename or remove entries.

### Diagnose an installation

`doct doctor` reports the running executable and version, selected skill
path, [status](#skill-states), and a next step. It never writes files.
For example, `doct doctor --host claude --json` returns one object with
these fields:

| Field | Meaning |
| --- | --- |
| `executable` | Path to the executable that actually ran, not a new search of `PATH` |
| `version` | Output of that copy's `doct version` without the `doct ` prefix or newline |
| `path` | Absolute path to the selected `SKILL.md` |
| `status` | Same state as `doct setup status` for that location |
| `next_step` | Advice for that state, not a script to execute |
| `activation` | Always `"unknown"`. Check discovery and permissions in the host. |

A successful inspection exits zero even if action is needed. A failed
inspection isn't `absent`: invalid arguments, unsafe paths, or I/O errors
produce a nonzero exit, a diagnostic on stderr, and empty stdout.

### Install, inspect, or uninstall

`install` creates missing directories privately and writes the bundled
file and a receipt at `doct/.doct-install`. `status` never writes. `uninstall`
removes only an intact managed package, not its parent.

In a terminal, `install` prompts when a symlink leads to an existing skills
directory. Read the physical destination before entering `y`. Enter `n`
or press Enter to cancel without writing anything. Approval applies only
to that invocation and destination. With `--json`, in a script, or for
`status`, `uninstall`, or `doctor`, pass the physical path with `--skills-dir`
instead. Setup never follows links inside the managed package.

Human output includes the path, state, and reload instructions. With
`--json`, success writes only one object to stdout. For example, after
installation, `doct setup status --json` might return:

```json
{"path":"/home/sam/.agents/skills/doct/SKILL.md","status":"current","changed":false}
```

`path` is absolute. `changed` is true only when this command changed the
installation, so it's always false for `status`. The `status` field
describes the package **after** the operation.

### Skill states

| State | Meaning and next action |
| --- | --- |
| `absent` | Neither `SKILL.md` nor its receipt exists. Uninstall changes nothing. |
| `current` | Intact package matches this binary. Another install changes nothing. |
| `outdated` | Intact package differs from this binary. Install to refresh it. |
| `modified` | The receipt is valid, but the skill changed, is missing, or the package contains extra entries. Preserve your changes. |
| `unmanaged` | The skill has no receipt, or the receipt is invalid. Even an identical manual copy stays manual. |

For `absent`, install can create `doct/` or replace an empty directory you
own with a private package. If `doct/` contains other entries, even hidden
files, install reports a package conflict and leaves them in place.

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
doct questions PATH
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

For a [technical fence](../guides/diagrams-and-images.md#review-a-technical-design),
the parent remains `kind: "code"`. Its `format` identifies the preview
syntax. `preview_reason`, when present, explains why the preview is
unavailable. The whole fence can still be selectable. Copy a member's
`target` to discuss that member rather than the whole fence.

### Design questions

```text
doct questions PATH|URL [--json]
doct workspace ROOT|ORIGIN doc ID questions [--json]
```

Read one authorized document snapshot with doct v0.21.0 or later. This
doesn't initialize a review, change `doct read`, or submit feedback.
A reader can inspect all visible answers, even in a finished presentation.
Use [`feedback`](presentations.md#feedback-format) instead for submissions
to one presentation.

With `--json`, check `path`, `document_id` (empty before initialization),
current `revision`, and, for a live CLI read, `instance`. Check these
three fields from the same result:

| Field | Meaning |
| --- | --- |
| `question_scan` | `complete` for Markdown, even with no valid questions; `unsupported` for non-Markdown; `incomplete` if doct can't establish the [limits or uniqueness](../guides/questions.md#check-discovery-and-limits). |
| `questions` | Eligible definitions in source order, each with `answered: true` if at least one visible answer is current, otherwise `false`. Always `[]` unless the scan is complete. |
| `answers` | One row per visible answer opener in review order, including stale and resolved answers. `[]` if none. No replies or delivery history. |

Each question has numeric `version: 1`, `id`, `kind`, `prompt`, and the
following evidence and [kind-specific fields](../guides/questions.md#question-kinds):

- `start`, `end`, `quote`: exact `[start, end)` UTF-8 byte range and text
  from the first opening fence marker through the closing line. Exclude
  opening indentation and the closing line's final LF or CRLF. Preserve
  interior line endings and closing whitespace.
- `digest`: `sha256:` plus 64 lowercase hexadecimal digits of SHA-256 over
  the quoted bytes, **not** the whole-document revision.
- `options`: ordered `{id, label}` objects for option kinds only.
  `type` appears only for parameters; numeric `min` and `max` only for
  integers. Optional `recommend` uses the answer value's JSON type.

Each answer row has `thread_id`, `message_id`, `author`, current `body`,
and `answer` with exactly `question_id`, `digest`, `kind`, and `value`.
Use `value` even when it's `false`, `0`, or `[]`. Never infer a choice
from a recommendation or the editable body. The row's `revision`, `start`,
`end`, and `quote` describe the **original** question. `location` describes
the discussion **now**.

`stale: false` requires the reviewed revision, a complete scan, a unique
match on ID, digest, kind, range, and quote, and a discussion still anchored
and attached there. An unrelated edit or reattachment elsewhere is enough
to make an answer stale. Without a complete scan, all visible answers are
stale. Inspect the original labels, not today's options. Don't pick a winner
by name, position, or question ID. Use `doct thread PATH THREAD_ID --json`
to follow the exact discussion.

If the listener omits the inventory, the evidence is inconsistent, or the
result exceeds a limit, the command fails without returning a partial list.
The limits for this command and MCP `questions` are **32,768** answer rows and array-value
elements combined, and **16 MiB** of decoded UTF-8 in `thread_id`,
`message_id`, `author`, `body`, `quote`, and all strings in `answer`
combined. Ordinary thread reads don't have these aggregate limits.

### Start or continue a discussion

```text
doct init PATH
doct highlight PATH --quote TEXT [--start N] [--author NAME]
doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct comment PATH --target JSON --revision REV --expected-document-id ID [--instance INSTANCE] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct reply PATH THREAD_ID --body TEXT [--author NAME]
doct resolve PATH THREAD_ID
doct reopen PATH THREAD_ID
doct reattach-candidates PATH THREAD_ID [--start N --revision REV --cursor TOKEN] [--json | --format human]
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
- `reattach-candidates` [shows possible placements](#inspect-possible-placements)
  without changing the thread. Use a local file or a session URL.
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

These commands require a local file with its initialized adjacent review,
not a URL or workspace. `reference` and `follow` accept `.md` and `.markdown`.
Guarded `reply` also accepts `.html` and `.htm`. Extensions are case-insensitive.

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
are separate. `doct comment` and `doct reply` always post immediately,
including on a presentation URL. To submit them in one round, use the
live browser or `doct tui URL`.
[`doct address`](review-commands.md#report-addressed-feedback) reports
feedback addressed with explicit evidence.
For `edit PATH` without a message ID, `checkpoint`, `history`, `show`,
`compare`, `restore` and `round`, see [local Markdown commands](../guides/revision-history.md#command-reference).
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

### Inspect possible placements

Use the thread's latest quote to find exact copies before you move it.
For example, to review a thread about `queue` in `plan.md`:

```sh
doct reattach-candidates plan.md "$id" --format human
```

The human format leads with the read-only result and labels the thread,
context, exact byte ranges and revision. It has no terminal control
sequences and doesn't prompt. Omit `--format human` for the existing text
output, or use `--json` for scripts. Don't combine the two options.

Check the surrounding text. Even one surviving copy might be the wrong
passage. The command shows up to 16 matches in source order, including
overlaps. If there are more, repeat the command with the displayed
`--start`, `--revision`, and `--cursor` together. The start is the **first
match on the next page**. The cursor ties that start to the inspected
selection. If the source, review, session, or thread selection changes,
start again without those three flags.

To move the thread, use the quote and start you chose and the revision
you inspected. For example, if `queue` starts at byte 42, set `rev` to
the reported revision and run:

```sh
doct reattach plan.md "$id" --quote queue --start 42 --revision "$rev"
```

If there are no matches, choose replacement text from the current source
and supply that exact `--quote` and its `--start` instead. A changed
revision stops the write. Inspection doesn't grant permission to reattach.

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
| `reattach-candidates` | `thread_id`, latest `quote`, `guidance`, `candidates` (each with UTF-8 byte `start`, exclusive `end`, and up to 72 bytes each of `before` and `after`), and `instance` on live sessions. If more matches remain, pass `next_start` as `--start`, `revision` as `--revision`, and the opaque `next_cursor` as `--cursor`. No matches returns `candidates: []`. |
| `artifacts` | `artifacts` array and, on a URL, `instance` |
| `questions` | [`question_scan`, `questions`, and `answers`](#design-questions), plus `instance` on live CLI reads |
| `search` | `source` and `threads` arrays of [search hits](review-commands.md#read-less-and-follow-changes), not the full controls below |
| `link` | `link` |
| `trash` | `trash` controls without discussion text |
| `purge` | `id`, `scope` (`message` or `thread`), and for a message, `thread_id`. Preview adds `warning` and `guard`; confirmation reports `purged: true`. |

`thread --json` also returns `work` from the same snapshot as the thread
guard. It's an array with that discussion's [remaining work](review-commands.md#summary-and-notifications)
or `[]` if none remains. On protected HTTPS only, `actor` identifies the
authenticated caller: `name` and `agent` (`true` for an agent, `false` for
a person). Use each message's `author` field to identify who posted it.

The separate preference command `doct author --json` returns `author`,
empty when unset.

#### Thread fields

| Thread field | Meaning |
| --- | --- |
| `id`, `author`, `created_at` | Stable thread ID, creator and RFC 3339 UTC timestamp |
| `status`, `original_quote` | `open` or `resolved`, and the first selected text |
| `anchor` | Latest explicit selection: `revision`, `start`, `quote` and optional context evidence |
| `target` | Only for [artifact discussions](../guides/workflows.md#discuss-an-artifact): original structured selection alongside the immutable `anchor` |
| `answer_selection` | Only for a visible [design answer](#design-questions): reviewed `revision`, `start`, `end`, and derived `stale`. Use `original_quote` for the original fence and `messages[0].answer` for the choice. |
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
