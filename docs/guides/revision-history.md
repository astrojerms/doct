# Edit Markdown and compare designs

Use a trusted local file on Linux or macOS and [doct v0.14.0 or
later](../../README.md#install-or-upgrade). You don't need Git, a server,
or an account. A **checkpoint** is a private copy of the exact Markdown
and optionally the images you choose. It doesn't save the discussion.

- [Try editing a design](#try-a-design-review), or use the [command reference](#command-reference)
  with your own file.
- [Restore only the Markdown](#restore-only-the-markdown) or [handle a competing save](#if-someone-else-saves).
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

## Command reference

```text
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

All six commands, **including history inspection and recovery**, require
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
| External edits, suggestion acceptance, reading, comparing, serving, ordinary discussion, or discussion-only sync | No new versions. |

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
