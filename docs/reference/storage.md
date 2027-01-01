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
`.md`, `.markdown`, `.html`, and `.htm` extensions are case-insensitive.

| Item | Limit |
| --- | --- |
| UTF-8 source and review sidecar | 16 MiB **each**, including after writes |
| Sidecar array entries | 32,768 **total** across all arrays, including array-valued answers in current or retained messages, history, deliveries, and references to openers and replies |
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
| 6 | Send a queued reply in a presentation, alone or in a batch (requires doct v0.19.0 or later) | v0.18.0 |
| 7 | Report feedback addressed, or accept a proposal so that the review records its applied revision (requires doct v0.20.0 or later) | v0.19.0 |
| 8 | Send a [design answer](../guides/questions.md), alone or with other feedback (requires doct v0.21.0 or later) | v0.20.0 |
| 9 | Post or send a comment on a [technical artifact member](../guides/diagrams-and-images.md#review-a-technical-design) | v0.24.1 |
| 10 | Post or send a comment on a whole HTML figure, table, or preformatted code block | v0.29.0 |

Reading, listing targets, following references, presenting and drafting don't
upgrade a review. Ordinary local assignments and proposals don't require an
upgrade either, but older strict readers can reject `assignee` and
`suggestions` even in version 1. Undo and purge never downgrade the format.
**Don't change the version by hand.**

All versions use exact, case-sensitive field names and reject unknown or
duplicate keys, `null` and malformed Unicode. Times use RFC 3339 UTC with
at most nine fractional digits.

### Presentation delivery records

The first committed **queued reply** requires at least v6. The first
committed **design answer** requires v8, even with no explanation. Posting
an immediate reply, saving a draft, or rejecting a batch doesn't require
either upgrade. Answer-free requests retain their earlier digest rules.
Sends without replies and finish omit reply fields, even in a v8 file.

`deliveries` is an append-only array. Each record includes `review_id`,
`submission_id`, `cursor`, reviewer `author`, reviewed `revision`, and
request `digest`. Within each presentation, submission IDs are unique
and cursors start at 1 without gaps. A final `finish: true` carries no
feedback. A submission includes one or more of:

| Field | Stored evidence |
| --- | --- |
| `note` | Permanent shared cover note. |
| `items` | Ordered openers: `thread_id`, `message_id`, original byte `start`, `section_id`, and `section_start`. An artifact adds `target_digest`; a design answer adds `answer_digest`. Never both. |
| `replies` | Ordered references: original combined `index`, existing `thread_id`, and new `message_id`. No second selection, guard, or copy of the body. |

Reply indices start at zero if a reply comes first. They must be explicit,
strictly increasing, and below the combined count (at most 100). Fill the
remaining positions from `items`. One thread can receive multiple replies,
but a submitted message belongs to only one delivery in the document.
Invalid history, including a v6 file missing its reply history, prevents
opening the review.

Moderation can change [visible feedback](presentations.md#reply-fields-and-order)
without changing stored positions or receipts. Sharing with discussion
preserves delivery evidence and notes, not private undo payloads, host
state, or [encrypted presentation drafts](configuration.md#presentation-draft-recovery).
Digests can confirm guesses about removed content. They aren't encryption.

### Submitted design answers

In format 8, a submitted text thread's opening message can hold one
[`answer`](cli.md#design-questions). Its body is an editable explanation
or generated summary. The choice is immutable. The thread's `original_quote`
preserves the original fence even after reattachment. The delivery's
`revision` and item's `start` refer to that fence, not the current anchor.
`answer_selection` is a read result, not stored data.

`answer_digest` is `sha256:` and 64 lowercase hexadecimal digits binding
the original opener, revision, byte start, quote, and typed choice.
Delivery records don't repeat the value, body, or question. A substituted
choice, conflicting retained versions, or a v8 file without answer delivery
evidence invalidates the review. A changed document makes answers stale,
not corrupt. Retrying a committed send checks the original evidence, even
after correction, withdrawal, or purge.

The **raw sidecar** can contain withdrawn choices and previous explanations.
[Purging selected recovery data](../guides/discussions.md#purge-retained-content)
doesn't remove permanent notes, independent replies, delivery boundaries,
or the hashes needed to check history. Predictable answers like Yes or No
can be guessed from hashes. [Share an appropriate copy](../guides/sharing.md#check-what-the-recipient-can-keep)
rather than sending the raw file.

### Address evidence and applied revisions

The first committed [address evidence](review-commands.md#report-addressed-feedback),
or the first acceptance that records `applied_revision`, requires at least
v7 in the same write. Rejections and ordinary replies don't require that
upgrade. A pending acceptance journal written by an
earlier release still recovers: doct records only the legacy `accepted`
decision, with an unknown result, and doesn't upgrade the review.

An address is stored on its reply message as `address` with the target
`message_id`, the `feedback_digest` of that message's exact state, the
reviewed `revision`, and at most one link: `suggestion_id` or `start` and
`end`. An accepted suggestion adds `applied_revision`. Merge, history, and
[sync](../guides/offline-sync.md) compare `status` and `applied_revision`
together as one decision. Sync refuses to introduce address evidence or a
decision from an offline copy.

### Review passes

[Review passes](../guides/revision-history.md#review-since-your-last-pass)
never enter the sidecar. A durable pass lives under `doct/rounds/` in
your user configuration directory, beside `doct/revisions/`, with the same
`0700` directory and `0600` file permissions. Each record is keyed by the
history binding and exact handle and holds only the entry ID and sorted
SHA-256 fingerprints of visible discussion records, at most 32,768 records
and 8 MiB per file. Packing, exporting,
merging, syncing, and sharing never carry passes. Browser and connected
terminal passes stay in the client unless the reviewer saves them encrypted,
separately from drafts: the browser in its `doct-passes` IndexedDB
database, the terminal under `doct/passes/`. Like `doct/revisions/`,
both `doct/rounds/` and `doct/passes/` are reserved private storage and
can't hold a review or source file.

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
