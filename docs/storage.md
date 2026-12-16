# Storage and safety

The rules below cover individual files. For a workspace, check the
[additional filesystem and size limits](workspaces.md#choose-the-documents).
Single-file commands look for adjacent reviews even when the project uses
a separate review directory. [Move the review back](workspaces.md#move-review-storage)
before using those commands or you could start a second discussion history.

## What travels with the file

- For a local file, doct appends `.doct.json` to name the sidecar.
  Move both files to carry a private discussion. Share just the source to omit
  discussions. The raw sidecar can reveal **deleted passages, withdrawn
  messages and earlier edits**, names, assignments, proposals and hashes. Treat both
  files as untrusted; plain `read` and `section` output raw bytes, including
  terminal controls.

## Supported systems and permissions

- Ordinary review writes support Linux, macOS, FreeBSD, OpenBSD, NetBSD and DragonFly BSD
  on local filesystems with directory `flock` and atomic rename. The directory
  must be readable, writable and searchable. Reads do not need locking.
  Use a regular sidecar file, not a symlink. doct refuses to overwrite
  corrupt or unsupported reviews.
- [Local Markdown editing and history](revision-history.md#files-and-permissions)
  require Linux or macOS and an initialized adjacent review. They don't
  upgrade or rewrite it. Checkpoints can contain removed source and original
  images in plaintext. [Inspect and remove them](revision-history.md#keep-or-remove-history)
  separately, preferably before moving the file.

## Presentation files and sessions

- [Presentations](conversational-reviews.md#permissions-and-limits)
  require Linux or macOS. Use regular files without hard links or symlinks
  in the path. Extensions `.md` and `.markdown` are case-insensitive.
  Allow up to 16 MiB each for UTF-8 Markdown and the review, 256 bytes for
  `document_id` and 4,096 UTF-8 bytes each for nonblank title and presenter.
- For presentations, you must own your [configuration directory](preferences.md#reading-preferences)
  and its `doct` directory. Neither may be group- or world-writable (`0775` fails,
  for example). Keep `doct/sessions` private (`0700`). On Linux, choose a
  private `XDG_CONFIG_HOME` you own rather than using `sudo` or changing
  permissions recursively. Use the same directory for later session commands.
- Keep in-place files and promotion destinations **outside** `doct/sessions`.
  To save a temporary pair, stop serving and use `doct promote REVIEW_ID NEW_DIR`
  rather than moving the files yourself.
## Review format versions

[Upgrade everyone sharing a review](install-go.md#upgrade-a-shared-review)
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

- Cooperating doct writers serialize updates in the same directory and
  recheck the Markdown before publishing. This cannot lock out editors or
  make two files change atomically. Avoid concurrent manual sidecar edits;
  don't rely on this coordination on network filesystems.
- Acceptance replaces a regular, non-symlink Markdown file and then records
  the decision in the sidecar. `PATH.doct.txn` is reserved for recovery.
  For interrupted acceptance, [inspect both files before retrying](agent-review.md#interrupted-acceptance).
  A **pending sync** uses the same marker name but needs
  [`doct sync recover WORK HUB`](offline-sync.md#recover-after-interruption),
  not `accept`. Don't move files or delete markers during recovery.

See [Contributing](../CONTRIBUTING.md) for development and testing instructions.
