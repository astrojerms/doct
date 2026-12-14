# doct

doct is a local-first tool for Markdown discussions between humans and agents.

Highlight a passage, discuss it and follow the thread across edits. doct
keeps the review in a JSON file beside your Markdown, never in the document.
Use the [interactive terminal](#terminal-review) or CLI offline, join
a [live browser review](#live-browser-review), [review proposed edits
with an agent](#agent-review) or [share a copy](#share-a-review).

## Install or upgrade

With Go 1.25 or later, install the latest release and check which copy runs:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
command -v doct
doct version
```

If `doct` is missing or stale, put Go's install directory first on `PATH`.
If `go env GOBIN` prints nothing, Go uses `bin` under the first `GOPATH`
entry. In a Unix shell:

```sh
doct_bin=$(go env GOBIN)
if [ -z "$doct_bin" ]; then
  go_path=$(go env GOPATH)
  doct_bin="${go_path%%:*}/bin"
fi
export PATH="$doct_bin:$PATH"
command -v doct
doct version
```

To keep the change, put that directory first on `PATH` in your shell's
startup file. Restart any running doct servers and MCP sessions to use
the new binary.

`doct version` and `doct --version` work offline. Both print `doct` followed
by the version Go embedded in the binary, including the leading `v` on a
release tag. A checkout build may show a pseudo-version or a `+dirty` suffix.
Without version information, as when building from a source ZIP, you'll see
`doct devel`.

## Try a review

Run this Bash example from the repository root with Go 1.25 or later and
`jq` (used here to extract JSON fields). It builds `doct` and creates a
sample document in a new temporary directory on a [supported system](#storage-and-safety).

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  printf 'Review files: %s\n' "$work"
  go build -o "$work/doct" ./cmd/doct
  cd "$work"
  printf 'Use one database per worker.\n' > plan.md

  rev=$(./doct read --json plan.md | jq -er .revision)
  id=$(./doct comment plan.md --quote 'one database per worker' \
    --body 'Who coordinates writes?' --author Sam --revision "$rev" \
    --json | jq -er .thread.id)
  ./doct reply plan.md "$id" --body 'Each worker owns its writes.' --author Jo
  ./doct threads plan.md --open

  # Simulate an editor replacing the passage.
  printf 'Each worker owns a separate database.\n' > plan.md
  ./doct thread plan.md "$id"
  ./doct reattach plan.md "$id" --quote 'Each worker owns a separate database'
  ./doct resolve plan.md "$id" --json
)
```

After the edit the thread is `detached`, not deleted. Reattaching selects a
new passage while keeping the first quote and both messages in `plan.md.doct.json`.

## Agent review

Use a **local file** to assign work, propose an exact Markdown replacement
and inspect it before accepting or rejecting it. In a directory with a
`plan.md` containing `one database per worker`, try this with `doct` on your
`PATH` and `jq` installed:

```bash
rev=$(doct read --json plan.md | jq -er .revision)
id=$(doct comment plan.md --quote 'one database per worker' \
  --body '@sam, please clarify ownership.' --revision "$rev" --json | jq -er .thread.id)
doct assign plan.md "$id" --to sam
doct inbox plan.md --as sam
doct suggest plan.md "$id" --author sam --revision "$rev" \
  --with 'a separate database owned by each worker'
doct thread plan.md "$id"
```

Use the **suggestion ID**, not the thread ID, with `doct accept plan.md ID`
or `doct reject plan.md ID`. Only acceptance writes Markdown. Even an edit
elsewhere in the file makes the proposal stale. To propose a deletion, pass
`--with ''` explicitly.

`doct outline plan.md` lists section IDs for `doct section plan.md ID`.
Use `doct changes plan.md --json` to get a snapshot and cursor, or
`doct watch plan.md --json` for one JSON object per update. An MCP client
can launch `doct mcp plan.md --as sam` for read-only access over stdio.
Add `--role commenter` to allow proposals without allowing acceptance.

See the [agent review guide](docs/agent-review.md) for a complete handoff,
JSON fields, cursor examples, MCP roles and a runnable protocol exchange.
These commands do not accept session URLs.

## Terminal review

From the repository root with Go 1.25 or later, try a review without a server:

```sh
work=$(mktemp -d)
printf 'Use **one database** per worker.\n' > "$work/plan.md"
go run ./cmd/doct tui "$work/plan.md" --author Sam
```

Move to the `o` in **one**. Press `v`, then `l` twice to select **one**,
including the character under the cursor. Press `c`, type a question and
press Enter. Press `r` to reply or `x` to resolve the thread. Quit with
`q` and inspect the result with `go run ./cmd/doct threads "$work/plan.md"`.

To join a [live review](#live-browser-review) instead, use its printed base
URL, for example `go run ./cmd/doct tui http://127.0.0.1:7331 --author Jo`.
For a local file or an open session, `doct tui PATH|URL [--author NAME]`
uses `DOCT_AUTHOR`, then `local`, if you omit `--author`. These are display
labels. A [protected session](docs/sharing.md#join-from-the-cli-or-terminal)
uses your authenticated name and role instead.

`tui` needs a terminal for both input and output. In narrow windows the
panes stack; if only one fits, press Tab to switch between them. For scripts
or pipes, use [`read`](#read-a-document) and the [review commands](#review-commands).

| Keys | Action |
| --- | --- |
| `?` / `q` | Show help / quit in normal mode; Ctrl-C quits from any mode |
| `h` `j` `k` `l` or arrows | Move left, down, up, right |
| `g` / `G`, `0` / `$` | Go to top / bottom, start / end of row |
| `t` | Switch between rendered Markdown and raw source |
| `v`, then movement | Select a passage in either direction |
| `c` / `H` | Comment on the selection / highlight it without a message |
| `[` / `]` | Visit the previous / next thread and follow its passage when attached |
| Tab | Switch focus between document and discussion; scroll with `j` / `k` |
| `r` / `x` | Reply to an open thread / resolve or reopen the current thread |
| Up / Down, Home / End while typing | Scroll the discussion by line or jump to its start / end without leaving the draft |
| Backspace / Enter / Esc | Edit / send / cancel a message; Esc also cancels a selection |
| `e` | Open the local file in `$EDITOR` at the passage |

Selections include the exact Markdown **between** the first and last
selected characters, including intervening markup and original line endings.
Screen wraps add no bytes. A tab or a wide character takes one cursor step.
If a rendered boundary can't be mapped to source, cancel the selection
with Esc, press `t` and select in raw mode. Use the browser or
`doct reattach` to move a thread.

When someone replies to the thread you're answering, the discussion
scrolls to the latest message. Tab switches panes without leaving the draft.

The terminal follows saved edits and discussion changes and reconnects
after a live session is interrupted. If the Markdown changes or the server
restarts while you type, review the new snapshot. Press Esc to leave the
stale draft, then select again and press `c`, or choose the thread and
press `r`, to recover the text. Check the target before pressing Enter.

If a comment or reply is **unconfirmed**, pressing Enter again won't resend
it. Press Esc to keep the text and inspect the discussion. Use `[` and `]`
to visit threads and `G` to see the latest message. To recover the text,
select a passage with `v` and press `c`, or choose a thread and press `r`.
If the message was saved, press Esc in the recovered draft to discard the
copy. Only press Enter if you're sure the message is missing.

For local editing, set `EDITOR` to a program that accepts `+LINE` and an
absolute path, for example `export EDITOR=vi`. Arguments are split on
whitespace without shell expansion. Save and exit the editor to return to
the review. If the rendered row has no known source line, press `t`
and move to the line in raw mode. URL sessions never open a local editor.

## Live browser review

From the repository root with Go 1.25 or later, start a review of a sample
file. Leave this terminal running:

```sh
work=$(mktemp -d)
printf '# Plan\n\nUse **one database** per worker.\n' > "$work/plan.md"
go run ./cmd/doct serve "$work/plan.md"
```

Open the printed URL (default `http://127.0.0.1:7331`) in a browser. Select
**one database** and choose **Comment** from the selection controls or the
right-click menu. Enter a question and choose **Post comment**. **Highlight**
starts a thread without a message.

In another terminal at the repository root, use the printed URL and `jq`
to reply to the first open thread:

```sh
url=http://127.0.0.1:7331
go run ./cmd/doct read --json "$url"
review=$(go run ./cmd/doct threads "$url" --open --json)
id=$(printf '%s' "$review" | jq -er '.threads[0].id')
rev=$(printf '%s' "$review" | jq -er .revision)
go run ./cmd/doct reply "$url" "$id" --revision "$rev" \
  --body 'Each worker owns its writes.' --author Jo
```

The reply appears in the margin without reloading. Use a thread link
(`#thread-ID`) to return to it, reply, resolve or reopen it. Save changes
in your usual editor: the page refreshes the text and thread locations.
To move a thread, select the new passage and reattach it from its card.
When source changes during a selection, review the new text before posting.

Browser selections refer to the exact Markdown **between** their endpoints.
Selecting just `one database` inside the bold text omits the surrounding
`**`; selecting the whole sentence includes them. Not all displayed text
maps back to source. If a boundary is unsupported, select a different range
or use the CLI with the exact source quote. The preview does not run raw
HTML or fetch external images.

To [discuss existing HTML](docs/sharing.md#discuss-existing-html), run
`doct serve plan.html`. The preview shows passive formatting, not a working
website. Comments anchor the original source in `plan.html.doct.json`.
Live readers can see the entire file, even content hidden in the preview.

`doct serve PATH [--addr ADDRESS]` defaults to **unauthenticated loopback
HTTP**. Use `--addr 127.0.0.1:0` for a free port. Anyone who can reach the
port can read the document and discussion and post under any name. Use a
trusted machine and don't expose or forward the port. Press Ctrl-C to stop;
the discussion remains beside the document.

To [invite reviewers over HTTPS](docs/sharing.md#invite-reviewers-over-https),
use `doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY`.
A non-loopback listener requires all three security options. Use a dedicated
trusted host. Even a reader sees the entire review; an editor can manage
the discussion but cannot edit the source. Sign in through the browser or
set [both `DOCT_ORIGIN` and `DOCT_TOKEN`](docs/sharing.md#join-from-the-cli-or-terminal)
for CLI and terminal access. Never put a token in a URL or command argument.

Use a trusted HTTP or HTTPS session base URL instead of `PATH` in `tui`,
`read` or any [review command](#review-commands) your role permits. CLI JSON
keeps the supplied URL as `path`. For scripted URL writes without `--revision`,
the CLI fetches a revision just before writing. Pass the revision you inspected
to guard against earlier edits. If the connection fails during a write, inspect
the thread before trying again: the change may already be saved.

## Share a review

To send an editable copy or a page someone can read offline, use new output
paths. For a reviewed `plan.md` with an asset at `img/map.png`:

```sh
doct pack plan.md -o plan.doct --asset img/map.png --with-discussions
doct unpack plan.doct -o copy
doct export plan.md --html -o plan.html
```

`pack` and `export` **omit discussions by default**. Add `--with-discussions`
to include them, even resolved threads and quotes from deleted passages.
Repeat `--asset` for each file to pack, relative to the document directory.
Unpacking requires Linux or macOS. Export a standalone HTML page with
discussions to browse threads and highlighted passages without a server.

See [sharing](docs/sharing.md) for limits and examples, including how to
[configure `doct merge BASE OURS THEIRS` in Git](docs/sharing.md#merge-sidecars-with-git)
to combine independent replies and report conflicting decisions.

## Read a document

From the repository root with Go 1.25 or later:

```sh
go run ./cmd/doct read README.md
go run ./cmd/doct read --json README.md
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

Run `doct --help` for usage. Every command below accepts `--json`. Every
command except `threads` and `thread` can write review data and accepts
`--revision REV` to require the Markdown revision from `doct read --json PATH`.
If it no longer matches, reread and reconsider the action before retrying.
This guard checks Markdown, not whether someone else has replied.

```text
doct init PATH
doct highlight PATH --quote TEXT [--start N] [--author NAME]
doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME]
doct threads PATH [--open|--resolved]
doct thread PATH ID
doct reply PATH ID --body TEXT [--author NAME]
doct resolve PATH ID
doct reopen PATH ID
doct reattach PATH ID --quote TEXT [--start N]
```

- `init` is optional. It starts an empty review or keeps the existing one.
  The first successful `highlight` or `comment` also initializes a review.
- `highlight` opens a thread without a message. `comment` opens one with a
  message. `reply` adds to any open thread, including a highlight. Bodies
  must not be blank. Local and open-session author names default to
  `DOCT_AUTHOR`, then `local`. An authenticated session uses the name
  associated with the token, not `--author`.
- `threads` lists all threads in creation order unless filtered by status.
  Use the thread ID with `thread` to see the whole discussion. `resolve` and
  `reopen` set status; repeating either is safe. Reopen before replying to a
  resolved thread.
- `reattach` changes the selection, even on a resolved thread. It does not
  change the thread's ID, original quote, messages or status.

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

Review commands return one object with `path`, the current Markdown
`revision` and an opaque `document_id`. `init` returns just these fields.
`threads` adds a `threads` array; without a review it returns `[]` and an
empty `document_id` without creating files. All other review commands add a
single `thread` object.

| Thread field | Meaning |
| --- | --- |
| `id`, `author`, `created_at` | Stable thread ID, creator and RFC 3339 UTC timestamp |
| `status`, `original_quote` | `open` or `resolved`, and the first selected text |
| `anchor` | Latest explicit selection: `revision`, `start`, `quote` and optional context evidence |
| `location` | Current `state`; only `attached` includes `start` and `end` |
| `messages` | Ordered array of objects with `id`, `author`, `created_at` and `body`; `[]` for a new highlight |
| `assignee` | Optional handle of the current assignee |
| `suggestions` | Optional array of [proposals and decisions](docs/agent-review.md#proposals-and-decisions), each with its own anchor |

When a single-thread result includes suggestions, it also has a top-level
`diffs` object keyed by suggestion ID.

Use `location`, not `anchor.start`, for current offsets. Argument, input
and stale revision errors exit nonzero with diagnostics on stderr and no
stdout, including with `--json`. If output delivery fails after a write,
inspect the review before retrying: the change may already be saved.

## Storage and safety

- For a local file, doct appends `.doct.json` to name the version 1
  sidecar. Move or copy both files to carry a review. Share just the Markdown
  to omit discussions. The sidecar can reveal **deleted passages**, names,
  messages, assignments, proposed edits and context hashes. Treat both
  files as untrusted; plain `read` and `section` output raw bytes, including
  terminal controls.
- Writes support Linux, macOS, FreeBSD, OpenBSD, NetBSD and DragonFly BSD
  on local filesystems with directory `flock` and atomic rename. The directory
  must be readable, writable and searchable. Reads do not need locking.
  Use a regular sidecar file, not a symlink. doct refuses to overwrite
  corrupt or unsupported reviews.
- Version 1 uses exact, case-sensitive field names and rejects unknown or
  duplicate keys, `null` values and malformed Unicode. Creation times use
  RFC 3339 UTC with at most nine fractional digits.
  Older strict readers reject the optional `assignee` and `suggestions`
  fields. Upgrade clients sharing a review before using these features.
- Cooperating doct writers serialize updates in the same directory and
  recheck the Markdown before publishing. This cannot lock out editors or
  make two files change atomically. Avoid concurrent manual sidecar edits;
  don't rely on this coordination on network filesystems.
- Acceptance replaces a regular, non-symlink Markdown file and then records
  the decision in the sidecar. `PATH.doct.txn` is reserved for recovery.
  If interrupted, [inspect both files before retrying](docs/agent-review.md#interrupted-acceptance).

See [Contributing](CONTRIBUTING.md) for development and testing instructions.
