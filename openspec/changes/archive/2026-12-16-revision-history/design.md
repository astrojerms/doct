# Local Markdown revisions

## One file, three different identities

The Markdown remains authoritative. `revision` still means the SHA-256 of the exact source, not an event, a document or its illustrations. A checkpoint ID selects one immutable observation, even if its source is identical to another's. The adjacent `document_id` identifies the review, not a grant to read history.

Use the same trusted single-file boundary as an in-place presentation: an existing `.md` or `.markdown` (case-insensitive), valid UTF-8, up to 16 MiB each for source and adjacent review, on a supported local filesystem. Start on Linux and macOS with checked directory access. Require ordinary single-link files, refuse symlink components (including a final link), special files and private doct storage including managed sessions. Direct the owner to the trusted real path; never resolve an alias and guess which sidecar to use. Don't create a sidecar as a side effect of opening or saving. For a genuinely new review run `doct init PATH`; if using project storage, move the review back first. No workspace discovery, session URL, remote credential, MCP tool or additional listener.

- **History binding:** an absolute clean path under the checked parent, parent filesystem identity and exact adjacent review ID. Validate these before exposing data, not merely when opening an editor. A relocated pair or new review starts separately. A fresh open after an ordinary external editor's rename can still find checkpoints. Moving the same pair back to its original, unchanged binding can recover that history.
- **Pending intent:** also pin the observed regular source file identity and exact bytes by revision. Compare stable filesystem evidence across invocations, including replacement-sensitive metadata, not just name, size or modification time. A replacement with identical bytes invalidates the pending intent. Recheck actual authority; a comparison token is not a credential. Don't pin the sidecar inode: an ordinary reply replaces that file without changing the review identity.
- These checks assume a trusted local directory and user, not adversarial control of the filesystem, forged review IDs or protection against every unobservable change away and back. Never trust stored data to name a different file to open.

## Command journey

```sh
# Only for a new adjacent review:
doct init plan.md
doct checkpoint plan.md --asset img/map.png
doct edit plan.md --asset img/map.png
# Also edit in another application, then:
doct history plan.md
doct show plan.md current
doct show plan.md ID --json
doct compare plan.md ID current --asset img/map.png
doct checkpoint plan.md --asset img/map.png
doct compare plan.md FIRST SECOND --html -o changes.html
doct restore plan.md FIRST --asset img/map.png
# Stop here to cancel; otherwise use the guard from that preview:
doct restore plan.md FIRST --asset img/map.png --confirm GUARD
```

`FIRST`, `SECOND` and `ID` stand for whole IDs printed by `history` or checkpoint results, not hashes to compute. `current` is reserved, always disk, never “last saved”, and cannot be a restore target. Preserve the argument order for before/after. Offer repeated `--asset RELATIVE` only for `checkpoint`, source `edit`, `restore` and `compare` with a live side. No cross-document lookup, ambiguous prefixes, implicit newest, `--force` or general command taking replacement text. Require both `--html` and `-o NEW` for a standalone comparison; publish a new private regular file exclusively, never over source, sidecar, transaction, history or another destination. A comparison is itself a sensitive copy.

`doct edit PATH` is an interactive source editor, not a second meaning of a message operation with missing arguments. Only a single path and optional image grants on a terminal qualify. Keep `doct edit PATH MESSAGE_ID --guard TOKEN --body TEXT` and its options, `tui`'s external editor handoff and MCP message editing unchanged. Show the file, unsaved state, commands and retention consequence before saving. Use raw source coordinates, visible safe representations of controls and whole character boundaries. Do not normalize unchanged spans, trailing whitespace, tabs, Unicode or line endings; use the document's line style for inserted breaks. Treat paste as text, never as commands. Leave an abandoned draft out of history.

### Output contract

Use existing CLI error and help conventions. Escape untrusted output for terminal display including diagnostics. Unlike raw `doct read`, `show` gives a safe labeled view; use JSON for exact source. All noninteractive operations except HTML offer one `--json` object with the supplied `path`, current `document_id` and on-disk `revision` (after publication for writes). Distinguish the following data:

- `history`: private `directory` for local cleanup and `entries` in recording order. Each entry has `id`, `created_at` (RFC 3339 UTC), `kind` (`checkpoint`, `before`, `edit` or `restore`), `revision` and `images` with relative `path` and `sha256`. A restore identifies its selected ID with `restored_from`. `checkpoint` returns the new `entry`. Neither dumps source or image bytes.
- `show`: `version` with selector, selected revision and exact `markdown`. A caller can retrieve any two sources without interpreting terminal escapes or reversing a patch.
- `compare`: identify `before` and `after` separately with selectors, revisions and referenced image evidence, source changes and visible thread placements keyed or labeled by thread ID. No encoded images in JSON. Keep this data usable without HTML.
- `restore`: distinguish preview, unchanged and restored results. Preview identifies the selected entry, compares current to proposed, explains scope and returns `guard` for a change. Confirmation identifies the saved `entry` and resulting revision. For identical Markdown report unchanged, no replace or new entry, even if the historical illustration differs. An empty or repeated confirmation option is an error, not a request for a fresh preview.

## What to keep

Use private per-user configuration under `doct/revisions/<binding>/`, separate from adjacent reviews, managed presentations and portable data. Use the existing owner and trusted-parent checks, private directories (`0700`) and files (`0600`), no links, versioned bounded records and opaque names. Derive the binding key unambiguously from the complete binding and verify the stored binding independently. Validate inventory, IDs, sizes, order, source and image digests and passive content before relying on them. An absent history is empty, not a reason to initialize on read; a missing referenced entry or invalid store is an error, not an empty history to overwrite.

Only explicit checkpoint or changed editor save/confirmed restore opts into persistence. No hook on review reads, external changes, suggestion acceptance, serving, presentations or sync. An explicit checkpoint always records a new observation. Preserve the outgoing version on a write if the last entry is absent or differs in exact Markdown or captured images. Record the new result separately, even for a return to a previous version. Use recording order rather than wall time to order entries. Never store a sidecar snapshot, thread or delivery payload, personal state, draft, credentials or unused grants.

Validate named images with the existing `--asset` rules (32 files, 8 MiB each, 16 MiB combined and existing format, decoding and display budgets). Snapshot original bytes only for exact admitted references in each side's Markdown, not generated thumbnails or path guesses. A grant referenced only after the edit belongs only to the result. Revalidate historical bytes for passive rendering without opening any historical path. Missing evidence stays missing. Never treat an old file as the current picture, even for the same name and Markdown digest.

Limit each binding to 256 entries and 256 MiB of combined Markdown and original captured image bytes counted across entries. Check both sides of a write together before adding either. Bound metadata independently; read only required payloads, not every earlier image to list history. Fail clearly on exhaustion, never prune. The local guide should identify plaintext retention and removal: note the exact private directory from `history`, close writers, preserve wanted copies elsewhere privately, then remove just that binding's directory while inactive. Removing history loses those versions, not ordinary review or Markdown. Old bindings can persist after moves. This is not secure erasure; exports and backups survive. Purging discussion recovery neither erases Markdown checkpoints nor restores their contents into the review.

## Compare designs, not old conversations

Project one current visible review independently onto the two selected source and image snapshots. Reuse exact anchors and semantic target placement. A displaced attached byte range differs from loss of identity, competing matches or unavailable image verification. Show the original choice, both placements and uncertainty without claiming a thread existed at the time of either checkpoint. Don't embed message histories or hidden selections. `thread PATH ID` remains the way to read the current discussion.

Use a bounded line diff with context and explicit line ending and final newline changes, retaining significant whitespace. Avoid quadratic work on divergent inputs; a complete replaced span is preferable to claiming equality or losing changes. Keep long source reachable in terminal and browser. Alongside the source, render both sides locally using the existing bounded Markdown, diagram and passive image paths; identify changed image bytes even when the source matches. Preserve readable fallbacks. Separate the two renderings so identifiers and references cannot cross sides. No active document content, file loads, scripts supplied by the inputs, external resources or write controls. Leave storage paths and unselected material out of the copy.

## Save, restore and refuse stale intent

1. Preview without creating a checkpoint or writing a file. The editor compares draft with disk and retains its original base. Restore compares current Markdown to the chosen source using **today's explicit grants on both sides**, not that checkpoint's historical images. Point to ordinary comparison for historical visuals. Show the Markdown-only scope, effect on placements, retained previous content and exact confirmation command. Stopping after preview cancels.
2. Derive a purpose-separated opaque guard over the complete pending identity, current revision, selected entry ID and verified content identity including its image evidence, and the live grant names and digests. Use an unambiguous encoding. Confirm with the same options; reload and recompute rather than trusting caller-supplied text. No stored preview, authentication claim or dependence on unrelated discussion activity. An editor holds equivalent base evidence in memory and saves only the displayed draft on an explicit command.
3. Serialize with cooperating writers under the source directory lock, including suggestion decisions, review changes and storage moves. Reload and validate the review, binding, current source, selected entry, private store, grants and authority; refuse pending acceptance recovery. Check that the source itself is writable. No sidecar update or upgrade. Prepare complete private entries and a same-directory source replacement preserving ordinary permissions. Recheck file, revision, review ID, grants and permission immediately before publication. Validation, conflict or capacity failure must not append entries or change the file.
4. Keep the previous version durable and recoverable before replacing the source atomically. Source and private history are **not** one filesystem transaction. Stage both observations privately; distinguish an interrupted attempt from an applied result. Publish complete records only. On interruption or I/O failure, retain recoverable prior bytes, identify actual disk state and guide the owner to inspect it and history. Don't report an uncommitted edit as saved, infer success from matching bytes alone, roll back over newer work or discard recovery to clear an error. Document that advisory locks cannot stop an independent editor writing after the last check; avoid simultaneous writes and network filesystems.
5. On conflict, never refresh the guard and resubmit. Keep the draft, offer disk versus draft while still bound to that review, allow returning to the draft or deliberate discard and restart from verified current content. Load successfully before discarding. For a stale restore show how to compare `current` to the selected ID and preview again. Preserve both candidates. Don't transfer work to a different review or follow a changed path.

## Alternatives and limits

A browser editor on the existing listener would turn review access into general source authority; even a dedicated editor server needs another authentication and lifecycle scheme. A local keyboard editor and passive HTML keep those concerns separate. Git history alone misses uncommitted versions, untracked images and users outside repositories. A sidecar log would spread removed source, duplicate private discussion data and couple review migration to editing. This change does not provide a backup service, track every external edit, restore external resources or define offline synchronization.
