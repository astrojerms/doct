# Edit Markdown and compare designs

Use a trusted local file on Linux or macOS and [doct v0.14.0 or
later](../../README.md#install-or-upgrade). You don't need Git, a server,
or an account. A **checkpoint** is a private copy of the exact Markdown
and optionally the images you choose. It doesn't save the discussion.

- [Try editing a design](#try-a-design-review), or use the [command reference](#command-reference)
  with your own file.
- [Restore only the Markdown](#restore-only-the-markdown) or [handle a competing save](#if-someone-else-saves).
- [Review what changed since your own last pass](#review-since-your-last-pass)
  (doct v0.20.0 or later).
- [Manage private history](#keep-or-remove-history) or [recover an interrupted write](#interrupted-writes).

Before using your own document, check [files and permissions](#files-and-permissions).
**History is plaintext and isn't a backup of every save.** A checkpoint
can include original image metadata. Keep the history directory private.

## Try a design review

What should happen to a late result from a worker? Save two versions of
the [queue design](../examples/queue.md) and compare them with today's
discussion. From the repository root, use a terminal with `doct` and `jq`
on `PATH`. Keep this shell open for the examples.

1. Copy the design and status panel to a private directory and start a
   review there:

   ```sh
   work=$(mktemp -d) || exit 1
   cp docs/examples/queue.md "$work/" && cp -R docs/examples/img "$work/" || exit 1
   cd -P "$work" || exit 1
   pwd -P
   doct init queue.md
   doct comment queue.md --author Jo --quote 'stops responding' --body 'How can we tell?'
   doct comment queue.md --author Jo --quote 'Both checks must pass.' --body 'Even on retry?'
   ```

2. Capture the first version, including the panel. Save its full
   `entry.id` in `first` and open the Markdown editor:

   ```sh
   first=$(doct checkpoint queue.md --asset img/queue.svg --json | jq -er .entry.id)
   doct edit queue.md --asset img/queue.svg
   ```

3. Change `the worker stops responding` to `the claim expires`. Press
   Ctrl-D to compare, Esc to return, Ctrl-S to save, and Ctrl-Q to quit.
4. In your usual editor, open `queue.md` and check the correction. In the
   flowchart, change `D[Discard result]` to `D[Ignore late result]` and
   save. In `img/queue.svg`, change the panel background from `#142338`
   to `#403050` and save.
5. Compare the first checkpoint to `current` (the file on disk). External
   editors don't record checkpoints. Keep this second design explicitly:

   ```sh
   doct compare queue.md "$first" current --asset img/queue.svg
   second=$(doct checkpoint queue.md --asset img/queue.svg --json | jq -er .entry.id)
   doct history queue.md
   doct show queue.md "$second"
   ```

6. Create a standalone comparison. **Treat the HTML as a sensitive copy.**
   It can disclose old source, images, and discussion targets. Choose a
   new `.html` or `.htm` file in a trusted directory outside doct storage.
   Existing files aren't replaced.

   ```sh
   doct compare queue.md "$first" "$second" --html -o changes.html
   doct tui queue.md --asset img/queue.svg
   ```

7. In the terminal, visit the questions with `[` and `]`, then press `q`
   to quit. Open `changes.html` offline. Follow the **no** arrow in both
   drawings and check the panel colors. The page needs no server, fetches
   no missing pictures, and can't apply changes.

### Read the differences

The comparison shows source changes, including line endings. Unsupported
drawings stay readable as source. Very different files may show a whole
block replaced rather than a minimal set of edits.

**Both designs show today's visible discussions.** The first quote is
gone from the second design. The second quote moved but still has its
context. Reverse the comparison and the first quote regains placement.
Competing matches aren't a move. An image reference can still match when
a region can't because the pixels changed or the image wasn't captured.

Use `doct thread queue.md THREAD_ID` for current messages. A comparison
doesn't tell you whether the thread existed then, restore removed marks,
or include trash.

## Restore only the Markdown

A restore changes the source, not images or discussions. Take turns saving.
Make room for the outgoing and restored versions in [private history](#keep-or-remove-history).

1. Preview the first version from the [sample review](#try-a-design-review):

   ```sh
   doct restore queue.md "$first" --asset img/queue.svg
   ```

   Check the proposed Markdown and placements. Both sides use **today's**
   granted images, not the old panel. Stop here to cancel. Preview creates
   no checkpoint, draft, or pending request.
2. Only if you want that change, check the path, full entry ID, and grants
   in the printed confirmation command. Run it in Bash or Zsh with the
   `--confirm` guard from this preview. The guard identifies this choice,
   not your permission to write. If the Markdown already matches, no
   confirmation is needed and nothing changes.
3. Check the result:

   ```sh
   doct compare queue.md "$first" current --asset img/queue.svg
   doct threads queue.md
   doct history queue.md
   ```

The Markdown should now match exactly, but the panel still has the new
color. Both questions remain. Replies, resolution, suggestion decisions,
submitted feedback, finish state and purges stay as they are. Check live
readers as after any external save: the listener still has its own image
snapshot. Restart with fresh grants to change that snapshot.

## If someone else saves

- **While editing:** Ctrl-D compares disk with your draft. Esc returns
  without changing your starting version. Note or copy the changes you
  want to keep privately. Ctrl-R then `y` discards the draft on successful
  reload. Reapply the intended edits to the newer file, compare and save.
  If the path or review changed, stop and check the original files. Don't
  transfer the draft to a replacement review.
- **After a restore preview:** don't resubmit a refused confirmation.
  Run `doct compare queue.md current "$first" --asset img/queue.svg` for
  the historical comparison and preview the restore again for the actual
  effect. Decide again before using a new guard. Use the same full ID and
  grants as that preview. A file replacement even with identical bytes,
  a different review, another entry or changed image evidence can invalidate
  a pending write. An ordinary reply in the same review doesn't.

There is no force option or automatic merge. **Take turns saving.** doct
coordinates its own writers and rechecks before replacement. An independent
editor can still write after the last check. Don't rely on advisory locks
on network filesystems or against someone controlling the directory.

## Review since your last pass

A **review pass** records what one reviewer deliberately inspected: one
history entry and the discussion records that were visible then. Each
reviewer has their own pass. Marking yours never moves anyone else's.
Requires doct v0.20.0 or later.

1. Inspect the round. Use your own handle, exactly as you type it each
   time. `Jo` and `jo` are different reviewers:

   ```sh
   doct round queue.md --as Jo --asset img/queue.svg
   ```

   The first time, the baseline is **missing**: doct shows the full current
   document and all remaining work, not "everything changed".
2. Read the changes and remaining work. Nothing is marked yet. To mark
   the state you inspected, run the exact `--mark-reviewed` command at the
   end of that output.

   For scripts, add `--json` to step 1 instead. Review that result and use
   its `guard` with `--mark-reviewed`, the same handle, and the same image
   grants. Don't run a second inspection just to get a guard: it might
   cover changes you haven't seen.

   If the current source isn't in history yet, doct records a checkpoint
   first so that the pass points at an entry you can select later.
3. After the next revision, repeat the command in step 1. doct
   compares your pass entry with the current file and lists the sections
   touched on each side, the discussion records that are new or changed
   since your pass, and the remaining work.

A round also works on a Markdown file without a review. Neither reading
nor marking creates one, and there's no discussion to compare yet. The
other history commands (`history`, `show`, `compare`, `restore`, and
`edit`) still require a review.

Running `doct init` or a first comment later gives the file a new review
identity. Earlier passes and a guard read before then no longer apply,
and the new review starts with a **missing** baseline. The earlier history
and passes stay privately on disk. **Before you start the review**, run
`doct round PATH --as HANDLE` and note `history_directory` and `pass_file`
if you want to keep or remove them later. Afterward, both fields stay
empty until the new review has its own history and pass. See [Recover an interrupted mark](../troubleshooting.md#recover-an-interrupted-mark)
if a mark stops partway.

To keep a private offline copy of the round, add `--html -o round.html`
with a new file name. Treat it like a [standalone comparison](#try-a-design-review):
it contains old source.

### What a pass records

A pass stores only:

- The selected history entry ID.
- SHA-256 fingerprints of each discussion record that was visible to you,
  covering its ID and current state, including a submitted design answer
  or a proposal's decision and applied revision.

A pass **doesn't** store message bodies, hidden or withdrawn discussions,
image bytes, guards, or keys. It isn't an approval, a read receipt, a
delivery, or a notification state. It grants nothing and doesn't
authenticate your handle. Nobody else, including remote readers, MCP
clients, workspaces, and presentation peers, can see that it exists.

Only `--mark-reviewed` advances a durable pass. Opening, reading,
replying, deciding a proposal, requesting another round, refreshing,
syncing, and quitting don't. Any write after your inspection, including
your own reply or decision, makes the guard stale. Inspect again and
mark with the new guard.

If doct reports that pass durability is uncertain, the new pass might
already be visible. Run `doct round` with the same path, handle, and image
grants to check your baseline before deciding whether to mark again.

### Baseline states

| `baseline` | Meaning | What you see |
| --- | --- | --- |
| `missing` | You have no pass for this review and handle. A copied or moved pair also starts without one. | The full current document and all remaining work. |
| `available` | Your pass entry exists in this file's history. | Changes from your entry to the current file. |
| `unavailable` | The entry was removed, or the pass record is damaged or too large. | The reason, the current document, and all remaining work. doct never substitutes the latest entry or one with the same revision. |

### Read a round

- **Source changes** compare exact bytes, whatever caused them. Each
  change is `added`, `removed`, or `changed`. A change too large for the
  bounded comparison appears as one **coarse** replacement, labeled as such.
- **Proposals** stay pending until someone decides them. The round and its
  HTML report show decisions on new or changed proposals even after someone
  resolves the thread. An acceptance recorded by v0.20.0 or later names
  the `applied_revision` it produced.
  Older acceptances report an unknown result. Later edits can remove
  accepted text, so a round never claims it's still there.
- **Reported addressed** marks [address evidence](../reference/review-commands.md#report-addressed-feedback)
  from an author. It's a claim, not a change or a verification, and it
  never closes the thread.
- **Design answers** appear as `kind: "answer"` for visible opening messages
  in `new` or `changed`. The pass and round report don't store their values.
  Inspect [current answers](../reference/cli.md#design-questions) by thread
  ID. Earlier source in a comparison can't collect a new answer or restore a
  withdrawn one. Restoring Markdown leaves all submissions in place.
- **Work** lists every open thread and pending proposal, whatever your pass.

doct never links a source change to a proposal or a report by matching
text, position, or time.

Each new or changed discussion record includes its thread ID. If those
IDs together exceed 16 MiB in UTF-8, counting each occurrence, `doct round`
and the terminal comparison stop without showing a partial result or
replacing your pass. Use `doct summary PATH` to check current work. To
compare source separately, use `doct history PATH` to choose an entry,
then run `doct compare PATH ID current`.

## Command reference

```text
doct round PATH --as HANDLE [--asset RELATIVE ...] [--json | --html -o NEW.html]
doct round PATH --as HANDLE [--asset RELATIVE ...] --mark-reviewed GUARD [--json]
doct edit PATH [--asset RELATIVE ...]
doct checkpoint PATH [--asset RELATIVE ...] [--json]
doct history PATH [--json]
doct show PATH VERSION [--json]
doct compare PATH FROM TO [--asset RELATIVE ...] [--json | --html -o NEW.html]
doct restore PATH ID [--asset RELATIVE ...] [--confirm GUARD] [--json]
```

Use `--help` on any command for usage. `PATH` is the Markdown file, not
the sidecar, workspace ID, or URL.

### Choose a version

Run `doct history PATH` for the full entry IDs in recording order.
Use a whole listed ID or `current` for the file on disk, never an ID
prefix or the Markdown SHA-256 `revision`. Restore requires an entry ID.
`show` gives a terminal-safe view of either source. `compare` shows the
change from `FROM` (before) to `TO` (after).

### Edit in a terminal

Use a real terminal, not a pipe. Unsaved source stays in memory, separate
from saved discussion drafts.

| Task | Keys |
| --- | --- |
| Move | Arrows, Home, End, Page Up, Page Down |
| Remove characters | Backspace or Delete |
| Compare disk with the draft | Ctrl-D, then Page Up or Page Down to scroll. Esc returns. |
| Save or reload | Ctrl-S saves. Ctrl-R reloads from disk. At a discard prompt, `y` confirms. Esc or `n` keeps the draft. |
| Get help or quit | Ctrl-G for help, Ctrl-Q to quit |

Bracketed paste inserts text, not commands. Enter and pasted line breaks
use the first line ending in the opened file (LF if there isn't one).
Untouched tabs, trailing spaces, Unicode, line endings, and a missing final
newline stay intact.

In local `doct tui`, `e` still opens your external editor. The [Vim plugin](../integrations/vim.md)
works on discussions, not checkpoints. To [correct a message](discussions.md#correct-a-reply-and-undo-a-withdrawal)
instead of editing source, use `doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN`.

### Choose pictures

Repeat `--asset` for each approved image relative to the Markdown, only on
the commands shown above. `compare` accepts grants only when one side is
`current`. All grants must pass the [image checks](diagrams-and-images.md#choose-the-images-readers-can-see):
at most 32 PNG, JPEG, or passive SVG files, 8 MiB each, 16 MiB total.

Each version captures original bytes, including metadata, only for exact
references to granted files. Old entries never borrow a missing picture
from disk or grant access today. Checkpoint before and after an image-only
change. Expect different IDs and image digests but the same Markdown revision.

### JSON for scripts

Add `--json` except for interactive source editing and HTML output. Each
result identifies `path`, `document_id` and the current on-disk `revision`.
Errors exit nonzero with diagnostics on stderr. Don't retry a write blindly.

| Command | Inspect |
| --- | --- |
| `checkpoint` | `entry.id` for the new choice |
| `history` | `directory` and `entries` in recording order with `id`, UTC `created_at`, `kind`, `revision` and captured image paths and SHA-256 digests. Check `incomplete_staging` and `interrupted` before writing; either flag adds [recovery guidance](#interrupted-writes). |
| `show` | `version.selector`, `version.revision` and exact `version.markdown` |
| `compare` | `before`, `after`, source changes, image evidence and placements by thread ID |
| `restore` | `state` (`preview`, `unchanged` or `restored`), `selected`, preview `guard` for a change or new `entry` with `restored_from` on success |
| `round` | `handle`; `baseline.state` with `reason` when unavailable and the pass `entry` and `revision` when available; `current`; `comparison` (pass entry to current, with `inline` edits and `touched.before` and `touched.after` sections) only when available; `new` and `changed` records by `id`, `kind`, and `thread_id`; `work`; and the mark `guard` |
| `round --mark-reviewed` | `handle`, the pass `entry` (with `id`, `kind`, and `revision`), and `checkpointed` (`true` if doct recorded a new checkpoint, `false` if it reused a matching one) |

In `round` output, `new` and `changed` records of `kind` `suggestion`
include `status` (`pending`, `accepted`, or `rejected`). A decided proposal
also has a `result`: `applied` with its `applied_revision`, `unknown` for a
legacy acceptance, or `rejected`. Check these lists even if `work` is empty.

`round` also reports two local paths when they exist:
`history_directory`, the private history for this file's current identity,
and `pass_file`, your pass record. Both are top-level JSON fields, omitted
when absent. Human output shows them as **Private history** and **Your pass
file** below the baseline, and warns you to note them for a file without
a review.
They help you find plaintext to keep or remove, even for a file without a
review. They aren't operations or grants. doct never sends them to another
client, an MCP or HTTP caller, or the HTML report. Don't paste them into
shared places.

`compare` and `round` add an ordered `inline` list beside the unchanged
diff hunks. Each edit has `kind` (`added`, `removed`, or `changed`) and
half-open UTF-8 byte ranges on `before` and `after`, each with `start` and
`end`. An empty range is an insertion point. Each touched section has `id`,
`heading`, `level`, `start`, and `end` on its own side.

`compare`, restore previews, and rounds check the outline separately for
each side. For a source over 256 KiB or 4,096 lines, doct skips the outline
and labels that side **not listed (outline limit)**. In JSON, check
`touched.before_limited` and `touched.after_limited`. When a flag is `true`,
the corresponding empty list doesn't mean that no sections changed.
If the source contains no `#`, `=`, or `-`, doct can still identify the
preamble as the only section. Either way, the exact source changes remain
available.

To recover exact bytes, write to **a new private file**, not your terminal.
Raw source can contain controls. Never redirect onto the original: the
shell can truncate it before doct reads it. For example, with Bash and
the first sample checkpoint, create a new directory and extract the Markdown:

```bash
(
  set -euo pipefail
  umask 077
  saved=$(mktemp -d)
  doct show queue.md "$first" --json | jq -ej .version.markdown > "$saved/queue.md"
  printf 'Saved Markdown: %s/queue.md\n' "$saved"
)
```

`-j` preserves the final newline choice. Keep the resulting copy private.

## Files and permissions

`doct round` also works on a plain Markdown file without a review. It
doesn't create one. The six history commands above,
**including history inspection and recovery**, require
the original review beside the Markdown:

- Choose an existing UTF-8 `.md` or `.markdown` file (case-insensitive)
  and its adjacent `PATH.doct.json`. Use physical paths and regular files
  without hard links or symlinks anywhere in the path. Keep files outside
  private doct storage, managed presentations, and `.doct/reviews`.
- Allow **16 MiB per file**. The sidecar must also fit within
  [32,768 array entries in total](sharing.md#archive-and-review-limits),
  including nested history. A Git merge can exceed the record limit even
  under 16 MiB. Preserve the files privately. Don't truncate the sidecar
  or start a new review to regain access.
- For a new review, run `doct init PATH` first. For project storage,
  [move the existing review back](workspaces.md#move-review-storage) instead.

Only local single-file commands provide these operations. A URL, workspace
role, MCP tool or presentation doesn't grant access. Even HTTPS
`source_write` only permits exact proposal acceptance. A preview isn't
permission: saving and restoring require a writable source and a readable,
searchable, writable directory with locking and atomic rename. Replacement
preserves ordinary permission bits. Don't count on preserving other file
metadata or open handles to the old file.

## Keep or remove history

Review passes are also plaintext, under `doct/rounds/` beside history.
They hold only entry IDs and fingerprints, one file per binding and handle.
Removing a pass affects only
that reviewer's next round; it doesn't touch history, the review, or the
source. See [troubleshooting](../troubleshooting.md#a-round-says-the-baseline-is-unavailable).

History is **plaintext** under `doct/revisions/` in your user configuration
directory (`$XDG_CONFIG_HOME` or `~/.config` on Linux,
`~/Library/Application Support` on macOS). Own the configuration directory
and its `doct` directory. Neither can be group- or world-writable. Keep
revision directories private (`0700`) and files `0600`. Don't use `sudo`.

### What creates an entry

| Action | What doct keeps |
| --- | --- |
| Explicit checkpoint | A new entry every time, even for identical Markdown. |
| Changed save or confirmed restore | The outgoing version (`before`) unless the latest entry already matches both Markdown and captured images. A separate result (`edit` or `restore`). |
| [Sync](offline-sync.md) that replaces source | Outgoing Markdown and a separate `sync` result at each changed location. No images. If the latest entry has images, sync still keeps a text-only outgoing version. |
| Save or restore with identical Markdown | No replacement or entry, even if an image changed. |
| `doct round --mark-reviewed` | A checkpoint of the current file only if no existing entry matches it, then the pass record under `doct/rounds/`. Works without a review. |
| External edits, suggestion acceptance, reading, comparing, `doct round` without a mark, serving, ordinary discussion, or discussion-only sync | No new versions. |

History contains no sidecar snapshots. Packing, exporting a reading copy,
merging reviews, and purging discussions leave it alone.

Each history can hold **256 entries and 256 MiB** of Markdown plus original
images counted across entries. Make room for both sides of a change. If
they won't fit, neither is added and the source stays put. Sync checks
both histories. Nothing is pruned automatically. Don't edit individual
records to make space.

### Before moving or deleting files

History belongs to the user, source path, containing directory identity,
and adjacent `document_id`. A renamed or copied pair doesn't take it along.
Returning to the original location with the same directory and review
can make it available again.

1. Stop writers and editors. Finish any [interrupted operation](#interrupted-writes)
   before cleanup.
2. On each machine, run `doct history PATH` at the original path. Record
   the exact **Private history** directory. Preserve wanted versions privately
   before moving or deleting files, including the sample project.
3. Optional: To start fresh, move that entire inactive history directory
   to private storage. To discard those versions permanently, remove
   **only that one directory**. This doesn't remove the Markdown or review.

Old locations, comparison copies, backups, and exports can persist. This
isn't secure erasure.

## Interrupted writes

**Stop writers and preserve the files and private history.** Never remove
a marker to unblock writes.

1. If `PATH.doct.txn` exists, resolve [interrupted suggestion acceptance](../reference/review-commands.md#interrupted-acceptance)
   or [pending sync](offline-sync.md#recover-after-interruption) first.
   Either blocks checkpoints, saves, and restore confirmation. For sync,
   keep **both** histories in place and use `doct sync recover WORK HUB`,
   not the cleanup steps below.
2. After an uncertain checkpoint, save, or restore, inspect `doct show PATH current`
   and `doct history PATH`. Source replacement and private history are
   separate writes. Check the warnings before taking further action:

   - **Incomplete staging** (`incomplete_staging: true` in JSON): Private
     files may contain plaintext, even if no versions are listed. Staged
     files aren't selectable. Only committed entries appear. Don't assume
     the latest entry is the version just before the attempt.
   - **Interrupted write** (`interrupted: true`): The last listed entry is
     the verified **previous** version. Run `doct compare PATH ID current`
     with that ID. The result is unknown. Even matching bytes don't prove
     who wrote them.

3. Either warning blocks new checkpoints, saves, and restores that would
   change the file. Preserve all wanted versions separately. To start
   fresh, move the entire inactive history directory shown by `history` to
   a private location. Don't remove pieces or roll back over newer work.
   If storage is damaged, don't trust or overwrite it. Recover from a
   verified backup.

JSON includes a `recovery` message with the warning. If neither flag is set,
there's no staging or pending history write to recover. `doct read --json PATH`
works independently of history.
