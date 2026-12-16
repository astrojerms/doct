# Edit Markdown and compare designs

Use a trusted local file on Linux or macOS and [doct v0.14.0 or
later](../README.md#install-or-upgrade). You don't need Git, a server
or an account. A **checkpoint** keeps exact Markdown and optionally the
images you choose. It's a private copy, not a snapshot of the discussion.

## Try a design review

What should happen to a late result from a worker? From the repository
root, copy the [queue design](examples/queue.md) and its status panel to a
fresh directory. Use a terminal with `doct` and `jq` on `PATH` and keep
this shell open for the examples.

```sh
work=$(mktemp -d) || exit 1
cp docs/examples/queue.md "$work/" && cp -R docs/examples/img "$work/" || exit 1
cd -P "$work" || exit 1
pwd -P
doct init queue.md
doct comment queue.md --author Jo --quote 'stops responding' --body 'How can we tell?'
doct comment queue.md --author Jo --quote 'Both checks must pass.' --body 'Even on retry?'
first=$(doct checkpoint queue.md --asset img/queue.svg --json | jq -er .entry.id)
doct edit queue.md --asset img/queue.svg
```

1. Change `the worker stops responding` to `the claim expires`. Press
   Ctrl-D to compare, Esc to return, Ctrl-S to save and Ctrl-Q to quit.
2. Open `queue.md` in your usual editor. Check the correction. In the
   flowchart change `D[Discard result]` to `D[Ignore late result]` and save.
   In `img/queue.svg`, change the panel background `#142338` to `#403050`.
3. Compare disk to the first checkpoint, keep this second design, then
   compare the two saved designs:

```sh
doct compare queue.md "$first" current --asset img/queue.svg
second=$(doct checkpoint queue.md --asset img/queue.svg --json | jq -er .entry.id)
doct history queue.md
doct show queue.md "$second"
doct compare queue.md "$first" "$second" --html -o changes.html
doct tui queue.md --asset img/queue.svg
```

In the terminal review, visit the questions with `[` and `]`. Open
`changes.html` offline. Follow the **no** arrow in both drawings and check
the panel colors. The comparison also shows the source, including changed
line endings. Unsupported drawings stay readable as source. Very different
files may show a whole block replaced rather than a minimal set of edits.

**These are today's visible discussions on both designs.** The first quote
is gone; the second moved but still has its context. Reverse the comparison
and the first quote regains placement. Competing matches aren't a move.
A question on an image reference can still attach when one about a region
can't: the pixels changed or the image wasn't captured. See the current
messages with `doct thread queue.md THREAD_ID`. A comparison doesn't tell
you whether a thread existed then, restore removed marks or include trash.

Treat the HTML file as a **sensitive copy**. It can disclose old source,
images and discussion targets. It needs no server, fetches no missing
pictures and can't apply changes. Choose a new `.html` or `.htm` file in
a trusted directory, outside doct storage. Existing files aren't replaced.

## Restore only the Markdown

```sh
doct restore queue.md "$first" --asset img/queue.svg
```

Read the preview. It compares disk with the proposed Markdown using
**today's** granted images for both, not the old panel. **Stop here to
cancel.** No checkpoint, draft or pending request is created. Only if you
want that change, replace `GUARD` with the guard from this preview:

```sh
doct restore queue.md "$first" --asset img/queue.svg --confirm GUARD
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

Use `--help` on any of these commands for usage. The restore preview's
confirmation command uses Bash or Zsh quoting. Check the path, ID and
grants before running it.

- **Edit:** use a real terminal, not a pipe. Ctrl-G shows help. Move with
  arrows, Home/End or Page Up/Down. Backspace and Delete edit characters;
  bracketed paste inserts text, not commands. Enter and pasted line breaks
  use the first line ending in the opened file (LF if there isn't one).
  Untouched tabs, trailing spaces, Unicode, line endings and a missing final
  newline stay intact. Scroll Ctrl-D comparisons with Page Up/Down. At a
  discard prompt `y` confirms; Esc or `n` keeps the draft. Unsaved source
  stays in memory, not saved discussion drafts. `e` in local `doct tui`
  still opens your external editor. The [Vim plugin](editor.md) works on
  discussions, not checkpoints. `doct edit PATH MESSAGE_ID --body TEXT
  --guard TOKEN` [corrects a message](discussions.md#correct-a-reply-and-undo-a-withdrawal).
- **Choose a version:** use a whole listed entry ID or `current` for the
  file on disk, never an ID prefix or the Markdown SHA-256 `revision`.
  `FROM` is before, `TO` after. Restore requires an entry ID. Use `show`
  for a terminal-safe view of either source.
- **Choose pictures:** repeat `--asset` for each approved image relative
  to the Markdown, only on the commands shown and only with a `current`
  side for `compare`. All grants must pass the [image checks](rich-documents.md#choose-the-images-readers-can-see):
  at most 32 PNG, JPEG or passive SVG files, 8 MiB each, 16 MiB total.
  Only exact references in each version capture original bytes, including
  any metadata. Old entries never borrow a missing picture from disk or
  grant access today. Checkpoint before and after an image-only change:
  expect different IDs and image digests but the same Markdown revision.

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

To recover exact bytes, pipe `doct show queue.md "$first" --json` to
`jq -j .version.markdown` **into a new private file**, not your terminal.
Raw source can contain controls. `-j` doesn't add a final newline. Don't
redirect onto the original: the shell can truncate it before doct reads it.

## Files and permissions

Use the physical path to an existing UTF-8 `.md` or `.markdown` file
(case-insensitive) and its adjacent `PATH.doct.json`, at most 16 MiB each.
Use regular files without hard links or symlinks anywhere in the path.
For a new review run `doct init PATH` first. For project storage,
[move the review back](workspaces.md#move-review-storage) instead. Keep
files outside private doct storage, managed presentations and `.doct/reviews`.

Only local single-file commands provide these operations. A URL, workspace
role, MCP tool or presentation doesn't grant access. Even HTTPS
`source_write` only permits exact proposal acceptance. A preview isn't
permission: saving and restoring require a writable source and a readable,
searchable, writable directory with locking and atomic rename. Replacement
preserves ordinary permission bits. Don't count on preserving other file
metadata or open handles to the old file.

## Keep or remove history

- An explicit checkpoint always adds a choice. A changed save or confirmed
  restore keeps the outgoing version (`before`) unless the latest entry
  already matches both Markdown and captured images. It records the new
  result (`edit` or `restore`) separately. Identical Markdown on save or
  restore means no replacement or new entry, even if an image changed.
- [Sync](offline-sync.md) also keeps outgoing Markdown and records the
  result (`sync`) separately wherever it replaces source. Sync captures
  no images. If the latest entry includes images, sync still keeps a text-only
  outgoing checkpoint. Each location needs room in its **own** history.
  Discussion-only exchanges and unchanged files add nothing.
- External edits, accepting suggestions, reading, comparing, serving and
  ordinary discussion don't record versions. This is **not a backup** of
  every save. History contains no sidecar snapshots. Packing, exporting
  a reading copy, merging reviews and purging discussions leave it alone.
- Allow up to **256 entries and 256 MiB** of Markdown plus original images
  counted across entries per history. Make room for both sides of a change.
  If they won't fit, neither is added and the source stays put. Nothing is
  pruned automatically. Don't edit individual records to make space.
- History is **plaintext** under `doct/revisions/` in your user configuration
  directory (`$XDG_CONFIG_HOME` or `~/.config` on Linux,
  `~/Library/Application Support` on macOS). Own that configuration directory
  and its `doct` directory; neither may be group- or world-writable. Keep
  revision directories private (`0700`) and files `0600`. Don't use `sudo`.
- Run `doct history PATH` and note the exact directory **before moving or
  deleting files**. History follows the path, containing directory identity
  and adjacent `document_id`. A renamed or copied pair doesn't take it
  along. Returning to the original location with the same directory and
  review can make it available again.
- To remove it, stop writers and editors, preserve wanted copies privately,
  then remove **only that one history directory** while inactive. This loses
  those versions, not the Markdown or review. Old locations, comparison
  copies, backups and exports can persist. This isn't secure erasure.

## Interrupted writes

Stop writers. Preserve the files and private history before acting.
`PATH.doct.txn` can indicate [interrupted suggestion acceptance](agent-review.md#interrupted-acceptance)
or [pending sync](offline-sync.md#recover-after-interruption). Resolve that
operation first; it blocks checkpointing, saving and restore confirmation.
For a sync interruption, keep **both** histories in place and use
`doct sync recover WORK HUB`, not the cleanup steps below.

Source replacement and private history are separate writes. After an
uncertain checkpoint, save or restore, inspect `doct show PATH current`
and `doct history PATH`. Look for one of these warnings:

- **Incomplete staging** (`incomplete_staging: true` in JSON): private
  files may contain plaintext, even if no versions are listed. Staged
  files aren't selectable. Only committed entries are listed; don't assume
  the latest one is the version just before the attempt.
- **Interrupted write** (`interrupted: true`): the last listed entry is
  the verified **previous** version. Run `doct compare PATH ID current`
  with that ID. The result of the write is unknown. Even matching bytes
  don't prove who wrote them.

Either warning blocks new checkpoints and changes through save or restore.
JSON includes a `recovery` message with the warning; when neither flag is
present, there's no staging or pending write to recover. Preserve all wanted
versions separately. To start fresh, move the entire inactive history
directory shown by `history` to a private location. Don't remove pieces
or roll back over newer work.
If storage is damaged, don't trust its contents or overwrite it; recover
from a verified backup. `doct read --json PATH` works independently of history.
