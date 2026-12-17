# Storage and safety

For a single file, doct stores discussion next to the source. For example,
`plan.md` and `plan.md.doct.json` form a review pair. The second file is
the **sidecar**.

**Using a workspace?** Single-file commands look next to the source even
if the workspace stores reviews in a separate directory. Use workspace
commands or [move the review back](../guides/workspaces.md#move-review-storage)
first. Otherwise, you could start a second discussion history.

## What travels with the file

To move a private review, move both files together. To share a copy,
choose what the recipient needs:

| What you share | What the recipient gets |
| --- | --- |
| Just the source | Original Markdown or HTML, no sidecar discussion |
| Source and raw `PATH.doct.json` | The review, including **deleted passages, withdrawn messages, and earlier edits** that the sidecar retains, plus names, assignments, proposals, and hashes |
| [Archive with discussions](../guides/sharing.md#pack-an-editable-copy) | An editable copy without undo payloads. Quotes, region details, submitted cover notes, and delivery history can still disclose private content. |

Treat both files as untrusted. Plain `doct read` and `doct section` print
raw bytes, including terminal controls. Use `--json` to inspect unfamiliar
content without printing those bytes directly.

Private source history doesn't move with the pair. Checkpoints can contain
removed source and original images in plaintext. [Inspect or remove them](../guides/revision-history.md#keep-or-remove-history)
separately, preferably before moving the source.

## Supported systems and permissions

Ordinary review writes support Linux, macOS, FreeBSD, OpenBSD, NetBSD,
and DragonFly BSD. Use a local filesystem with directory `flock` and
atomic rename. You need read, write, and search permissions on the directory.
Reads don't require locking. Use a regular sidecar file, not a symlink.
doct refuses to overwrite corrupt or unsupported reviews.

Some operations have stricter limits. Check them **before** moving or
sharing a large review:

- [Local Markdown editing and history](../guides/revision-history.md#files-and-permissions)
  require Linux or macOS and an initialized adjacent review. Editing and
  restoring the source don't upgrade or rewrite the sidecar.
- [Offline sync](../guides/offline-sync.md#before-leaving) checks both file
  pairs, including the merged result.
- [Workspaces](../guides/workspaces.md#choose-the-documents),
  [archives](../guides/sharing.md#pack-an-editable-copy), and
  [Git merge inputs](../guides/sharing.md#merge-sidecars-with-git) have
  their own file, size, and record limits. A successful ordinary local
  write doesn't guarantee that the result fits those limits.

## Presentation files and sessions

Presentations require Linux or macOS. For an in-place presentation, use
regular files without hard links or symlinks anywhere in the path. The
`.md` and `.markdown` extensions are case-insensitive.

| Item | Limit |
| --- | --- |
| UTF-8 Markdown and review sidecar | 16 MiB **each**, including after writes |
| Sidecar array entries | 32,768 **total** across all arrays, including nested messages, history, deliveries, and delivery items |
| `document_id` | 256 bytes |
| Title, presenter, and reviewer | Nonblank UTF-8, at most 4,096 bytes each |

Both the byte limit and the entry limit apply when opening the review
and after each write. A sidecar under 16 MiB can still have too many
entries to open as a presentation or save another submission.
See [submission and request limits](presentations.md#permissions-and-limits).

You must own your [configuration directory](configuration.md#reading-preferences)
and its `doct` directory. Neither may be group- or world-writable (`0775`
fails, for example). Keep `doct/sessions` private (`0700`). On Linux, choose
a private `XDG_CONFIG_HOME` you own rather than using `sudo` or changing
permissions recursively. Use the same directory for later session commands.

Keep in-place files and promotion destinations **outside** `doct/sessions`.
To save a temporary pair, stop serving and use `doct promote REVIEW_ID NEW_DIR`
rather than moving the files yourself. See [session retention and cleanup](presentations.md#retention-and-compatibility).

## Review format versions

[Upgrade everyone sharing a review](../getting-started/installation.md#upgrade-a-shared-review)
before using a feature that requires a newer format. doct creates or upgrades
the review as part of the write. Version numbers in the first column refer
to the `.doct.json` format, not the doct release.

| Minimum format | Action | A release that can't open it |
| --- | --- | --- |
| 2 | Edit or withdraw a message, reattach a thread, remove a mark, delete a thread or post a verified human message in a protected session | v0.5.1 |
| 3 | Request review, respond to a request or post a remote agent message or suggestion | v0.7.0 |
| 4 | **Send review** (submit a batch) or **Finish review**, even without comments | v0.9.0 |
| 5 | Post or send an artifact comment, immediately or in a batch (requires doct v0.13.0 or later) | v0.12.0 |

Reading, listing targets, following references, presenting and drafting don't
upgrade a review. Ordinary local assignments and proposals don't require an
upgrade either, but older strict readers can reject `assignee` and
`suggestions` even in version 1. Undo and purge never downgrade the format.
**Don't change the version by hand.**

All versions use exact, case-sensitive field names and reject unknown or
duplicate keys, `null` and malformed Unicode. Times use RFC 3339 UTC with
at most nine fractional digits.

## Concurrent writes and recovery

Cooperating doct writers update one review at a time in the same directory
and recheck the source before publishing. That lock can't stop an external
editor or make two files change atomically. Avoid concurrent manual sidecar
edits. Don't rely on this coordination on network filesystems.

**If you see `PATH.doct.txn`, don't move files or delete the marker.**
Use the diagnostic to distinguish two kinds of interrupted writes:

- **Suggestion acceptance:** doct replaces the regular, non-symlink
  source file first, then records the decision in the sidecar.
  [Inspect both files before retrying](review-commands.md#interrupted-acceptance).
- **Pending sync:** use [`doct sync recover WORK HUB`](../guides/offline-sync.md#recover-after-interruption),
  not `accept`.
