# revision-history Specification

## Purpose

Let local writers edit ordinary Markdown, keep private checkpoints and compare designs alongside the current discussion. Preview and restore earlier Markdown without rolling back decisions, replacing external images or silently overwriting newer work.

## Requirements

### Requirement: Choose a local review explicitly

`doct edit PATH`, `checkpoint`, `history`, `show`, `compare` and `restore` SHALL address one trusted local Markdown file with an initialized adjacent review. Scope private history to the file's location, containing directory identity and `document_id`, not the source digest. Keep message correction separate. Never start a review, follow a link to another file or search for history at other locations on the user's behalf.

#### Scenario: Start without a discussion

- **WHEN** a writer tries to checkpoint or edit `plan.md` without a sidecar
- **THEN** doct explains how to start with `doct init plan.md` for adjacent storage or move a project review back first, without creating anything
- **AND** after explicit initialization the writer can edit without first commenting or checkpointing

#### Scenario: Avoid accidental source editing

- **WHEN** a reviewer omits the message ID from a correction with `--body` or `--guard`, or supplies a session URL instead of a file to the source editor
- **THEN** the command fails without opening an editor, changing a message or saving Markdown

#### Scenario: Distinguish replacement from an ordinary save

- **GIVEN** a writer has recorded checkpoints and an external editor replaces the Markdown at the same location
- **WHEN** the writer reopens history with the same review
- **THEN** the earlier entries remain selectable alongside the new current version
- **AND** copying both files elsewhere, replacing the containing directory or switching review IDs does not reveal those entries, even on identical Markdown

### Requirement: Keep explicit checkpoints of exact source and images

`doct checkpoint PATH` SHALL record a new private entry for the current exact Markdown and only its referenced, explicitly granted images. Use repeated `--asset RELATIVE` for live evidence on checkpoint, edit, compare with `current` and restore. Retain immutable entries in recording order with distinct IDs, UTC times, origins, Markdown revisions and captured image names and digests. A recorded image SHALL NOT supply a live grant.

#### Scenario: Record an image-only revision

- **WHEN** a writer runs `doct checkpoint plan.md --asset map.png` before and after replacing the referenced image without changing Markdown
- **THEN** the two results have different selectable IDs and image digests but the same revision as `doct read plan.md --json`
- **AND** comparing them after deleting the image still shows both captured designs

#### Scenario: Do not fill gaps from today's files

- **WHEN** a writer checkpoints a reference with no grant for it and a grant for an unused image, then compares that entry with a newly granted current version
- **THEN** the earlier reference is visibly unavailable, only the live side can display today's file and neither image was retained in that entry

### Requirement: Keep both sides of a deliberate source change

Before replacing Markdown on editor save, confirmed restore or sync, doct SHALL preserve the outgoing version unless the latest entry already has the same source and captured images. Record the successful result as a new entry, even when returning to earlier content. An unchanged save or restore SHALL report no source change without replacing the file or recording history. Reading, drafting, comparing, ordinary review activity and cancellation SHALL NOT create checkpoints.

#### Scenario: Round-trip a first edit

- **GIVEN** an initialized review with no checkpoints
- **WHEN** the writer corrects one paragraph in `doct edit plan.md`, saves and reopens the file externally
- **THEN** the file contains just the corrected Markdown, and both the previous and saved sources are available by ID
- **AND** reopening the editor and leaving without changes adds nothing

#### Scenario: Preserve unrecorded external work

- **WHEN** an external editor saves twice after a checkpoint and a writer then changes that file in doct
- **THEN** history includes the last external version before the doct save and the new result, without claiming to capture the unseen intermediate version

#### Scenario: Restore a design whose Markdown already matches

- **WHEN** only an external image differs from a chosen entry
- **THEN** preview explains that restoring Markdown will not recover the old image and completing the operation changes neither file nor history

#### Scenario: Keep each writer's last save

- **GIVEN** a hub and a checkout with different unrecorded Markdown edits
- **WHEN** synchronization replaces both sources with a combined design
- **THEN** each writer can compare their exact outgoing Markdown with the new entry using that file's own history
- **AND** neither binding inherits the other's checkpoints, images or discussion recovery

#### Scenario: Replace only the changed file

- **WHEN** sync updates just the checkout's Markdown and both discussions
- **THEN** only the checkout gains source history and the hub source is not replaced
- **AND** checkout creation, preview, deferral, discussion-only sync and reconnecting unchanged add no entries

#### Scenario: Require room at both ends

- **WHEN** either history cannot safely retain the required versions before sync
- **THEN** neither pair changes and no saved choice is discarded to make room

#### Scenario: Distinguish a pending result

- **WHEN** sync stops after a source replacement but before completion
- **THEN** the previous Markdown is recoverable and matching bytes alone do not establish a successful sync
- **AND** finishing recovery records the result once, without duplicate versions on retry

### Requirement: Inspect current and recorded versions without writing

`doct history PATH` SHALL identify the current revision separately from ordered entries and give the private history location. `doct show PATH VERSION` SHALL show the selected source. `doct compare PATH FROM TO` SHALL compare in the requested direction in the terminal or, with `--html -o NEW`, in a new standalone reading copy. Each version is a listed entry ID or `current` for the file on disk. Never require a guessed digest or an extra checkpoint to inspect external edits.

#### Scenario: Inspect work outside doct

- **WHEN** a writer changes a diagram and prose externally, lists history and compares a listed ID to `current`
- **THEN** the writer can read the changes and current discussion placements, inspect either source and generate a visual comparison without retaining the external save in history
- **AND** choosing `checkpoint` now makes that version selectable after the next external edit

#### Scenario: Choose two older versions

- **GIVEN** three recorded versions and another edit on disk
- **WHEN** a reviewer compares the second entry to the first
- **THEN** the second is the before side and the first is the after side; neither the latest entry nor current source substitutes for either choice

#### Scenario: Start with empty history

- **WHEN** the writer lists an initialized review with no history and inspects `current`
- **THEN** the list is empty and the current source is available without creating storage
- **AND** an unknown ID, a digest in place of an entry ID or a missing selected entry fails without defaulting to the latest version

### Requirement: Preview and confirm one exact restoration

`doct restore PATH ID` SHALL preview replacing current Markdown with one checkpoint's exact source, report the change and projected placement using current image grants, warn that images and discussions are not restored and supply a separate `--confirm GUARD` for that choice. Preview alone SHALL write nothing. Bind confirmation to the file and review, observed source version, selected entry and granted image evidence. Check local write authority separately.

#### Scenario: Reconsider an earlier design

- **WHEN** a reviewer previews a version with different prose, diagram source and image bytes, then stops without confirming
- **THEN** they can see what would change, including which current targets would lose placement, and how to confirm
- **AND** source, images, review and history are untouched; a historical image cannot verify a region in the proposed file

#### Scenario: Return without reversing decisions

- **GIVEN** an older version with CRLF, Unicode and no final newline and a later review with submitted feedback, a resolved thread, a decided suggestion and a purged discussion
- **WHEN** the writer confirms the preview with `doct restore PATH ID --confirm GUARD` and reopens the review
- **THEN** the Markdown matches the chosen bytes exactly and history retains both the outgoing work and a new restore entry identifying its origin
- **AND** current discussions project onto the restored source without rewriting the review, reopening decisions, reviving purged content or replacing images

#### Scenario: Keep intervening discussion

- **WHEN** a reviewer posts a reply between preview and confirmation while the same file, source, review identity, entry and image evidence remain valid
- **THEN** restoration preserves the reply and subsequent inspection uses the latest visible discussion

### Requirement: Resolve stale intent by comparing again

An editor save or restore confirmation SHALL reject a changed file identity, revision, review binding or stale evidence without force, automatic retry or recording a successful change. On a source conflict offer a comparison of the pending version with the new file. Require a deliberate fresh choice against the new state before replacing it. Never transfer a pending write or disclose another binding's history through a conflict.

#### Scenario: Compare before trying again

- **WHEN** a writer saves externally between restore preview and confirmation
- **THEN** confirmation fails with guidance to compare `current` and the selected ID and preview again, preserving the external work and the checkpoint
- **AND** only a newly confirmed preview against that work can replace it, with the external version still available afterward

#### Scenario: Keep an unsaved correction

- **WHEN** an external save conflicts with an edit in doct
- **THEN** the writer can compare the draft with disk, cancel comparison without losing the draft and deliberately restart from the fresh file to make a new correction
- **AND** another external save before that correction is saved still conflicts

#### Scenario: Decline a substituted choice

- **WHEN** someone reuses a confirmation for another entry with identical Markdown, replaces the file with an identical copy, changes a granted image or presents the guard against another review
- **THEN** the old confirmation authorizes no replacement or new entry

### Requirement: Make version choices usable by people and scripts

`checkpoint`, `history`, `show`, `compare` and `restore` SHALL give terminal-safe human output and offer `--json` instead of interactive or HTML output. Return one object identifying `path`, `document_id` and current `revision`. Distinguish entry `id` from `revision`. Invalid requests and conflicts SHALL exit nonzero with a safe diagnostic on stderr and no success output. Never expose private discussion recovery data.

#### Scenario: Read exactly what was selected

- **WHEN** a script takes an `id` from `history --json` entries and runs `doct show PATH ID --json`
- **THEN** the selected version includes its own revision and `markdown` decoding to the original UTF-8 bytes, including controls, trailing spaces and line endings
- **AND** human inspection does not execute those controls

#### Scenario: Automate a deliberate choice

- **WHEN** a caller compares two IDs as JSON and previews restoring one
- **THEN** the comparison distinguishes the versions, source changes, image evidence and current thread placements on both sides
- **AND** restore preview identifies the selected entry, before and proposed revisions and confirmation guard, while successful confirmation identifies the resulting revision and new entry for a change

#### Scenario: Do not confuse output modes

- **WHEN** a caller combines JSON and HTML, provides an existing HTML destination or confirms with an empty guard
- **THEN** doct fails without replacing output, source or history or treating a malformed confirmation as a preview

### Requirement: Mark a personal review pass deliberately

`doct round PATH --as HANDLE --mark-reviewed GUARD` and the local terminal's Mark reviewed control SHALL be the only ways to record a durable personal pass for one history binding and exact, case-sensitive handle. Accept only a guard for the exact inspected state, rechecked under the source directory lock. Never mark implicitly, infer a pass from matching bytes, guess success or offer marking outside the trusted local file.

#### Scenario: Keep two reviewers' passes apart

- **GIVEN** Ana marks a pass at one revision and Jo at a later one on the same file
- **WHEN** each runs `doct round PATH --as` with their own handle after another save
- **THEN** each compares against their own marked entry, and neither mark moves the other's pass or any shared review state
- **AND** `--as jo` and `--as Jo` are separate passes, and neither handle is a credential or grants authority beyond the local file

#### Scenario: Bind the guard to the inspected state

- **WHEN** a reviewer inspects a round and receives a mark guard
- **THEN** the guard covers the history binding, observed source file identity and exact revision, admitted image names and digests, the fingerprints of visible discussion records, the reviewer's prior pass entry or its absence and the handle
- **AND** marking reloads and recomputes every part under the source directory lock before writing anything

#### Scenario: Refuse a mark on a changed state

- **WHEN** an external save, a replaced image, a new reply, a decision or the same reviewer's competing mark changes any guarded part between inspection and marking
- **THEN** marking fails without adding a checkpoint or changing the pass, and tells the reviewer to inspect again
- **AND** a guard issued for another handle, file, review or prior pass, or an empty or repeated guard, authorizes nothing

#### Scenario: Never mark as a side effect

- **WHEN** a reviewer opens, reads, compares, checkpoints, saves, restores, replies, sends, accepts, refreshes or exits
- **THEN** no pass is created or advanced, even when the current bytes equal a checkpoint
- **AND** HTTP, MCP, workspaces, session URLs and managed presentations offer no marking

#### Scenario: Guard what the terminal displayed

- **WHEN** an image is replaced on disk after a local terminal reviewer inspected changes and then marks
- **THEN** the guard covers the displayed source and the image snapshots taken at launch, so the mark is refused rather than recording images reopened by path after inspection

#### Scenario: Mark an unchanged file again

- **WHEN** a reviewer marks twice with no source or image change in between, or marks a state matching an earlier checkpoint
- **THEN** the pass names the most recent existing entry with that exact revision and admitted image names and digests, and history gains no entry
- **AND** only when no entry matches does marking record a new explicit checkpoint under existing grant validation, before replacing the pass

#### Scenario: Refuse a mark when history is full

- **WHEN** a mark needs a new entry that would exceed the existing 256-entry or payload limit
- **THEN** the mark is refused with the existing limit guidance, the previous pass still applies and no entry is pruned or evicted

#### Scenario: Recover an interrupted mark

- **WHEN** marking stops after publishing a new checkpoint but before replacing the pass
- **THEN** the new entry remains an ordinary checkpoint, the previous pass still applies and doct reports that the mark did not complete
- **AND** a retry rereads the pass and requires a fresh guard rather than assuming the earlier attempt succeeded

#### Scenario: Stop a mark during checkpoint staging

- **WHEN** marking stops before its new checkpoint is committed
- **THEN** history reports incomplete staging exactly as for any interrupted checkpoint, the staged version is not selectable and the previous pass still applies
- **AND** new checkpoints, including those a mark needs, stay refused until the reviewer follows the existing recovery guidance; doct never removes unknown or unverified staged files to let a retry succeed

### Requirement: Keep personal pass records private and bounded

Store each pass in owner-only private storage under `doct/rounds/`, separate from the history ledger and keyed opaquely by binding and exact handle. A record SHALL contain only its verified binding, the selected entry ID and bounded, sorted SHA-256 fingerprints of visible discussion records. A missing entry, unsafe or damaged record or binding mismatch SHALL make the baseline `unavailable` without substitution. Never overwrite an unsafe, damaged or mismatched record.

#### Scenario: Store only fingerprints

- **WHEN** a reviewer marks a pass on a review with replies, decisions, hidden and withdrawn messages
- **THEN** the record holds one fingerprint per visible record over its ID and current state, including decisions, within the review's existing record limits
- **AND** it holds no message or proposal bodies, quotes, selections, hidden, withdrawn or purged discussion, images, guards, credentials or drafts

#### Scenario: Write the record safely

- **WHEN** doct creates or replaces a pass
- **THEN** it uses checked parents, directories (`0700`) and files (`0600`) without links, strict bounded decoding and atomic replacement, outside the ledger's inventory
- **AND** `doct/rounds/` is reserved like other private storage and cannot be chosen as a review or source location

#### Scenario: Return after history disappears

- **WHEN** a reviewer's pass names an entry that was removed with the binding's history directory
- **THEN** the round reports `baseline: unavailable` and still shows the current document and all outstanding work
- **AND** it does not compare against the latest entry, current file or another reviewer's pass
- **AND** a fresh guard from that round can mark a new pass replacing the record

#### Scenario: Refuse a damaged or redirected pass

- **WHEN** a pass file is corrupt, oversized, readable by others, a link or bound to another document
- **THEN** doct reports `baseline: unavailable` and refuses to use or replace it without disclosing its contents, explaining how to remove just that pass
- **AND** history, review and Markdown remain usable through their own commands

#### Scenario: Keep copies and new reviews separate

- **WHEN** the file and review are copied elsewhere or a new review starts at the same path
- **THEN** no pass from the original binding applies there and the baseline is `missing`, even with identical Markdown and handles
- **AND** an ordinary external editor's save by rename at the same binding keeps the pass

#### Scenario: Purge discussion after a pass

- **WHEN** a thread fingerprinted in a pass is withdrawn, hidden or purged
- **THEN** later rounds neither show it as new or changed nor describe it as removed, and no stored record can reconstruct it
- **AND** the guide explains that pass records are plaintext fingerprints, retained until removal of `doct/rounds/` entries, and that removing them affects only passes, not history, review or source

### Requirement: Describe source changes as inline edits

`compare` and `round` SHALL add an ordered `inline` list derived from the same byte changes as their existing hunks, leaving `Diff` and `Hunk` JSON unchanged. Each edit has `kind` (`added`, `removed` or `changed`) and half-open UTF-8 byte ranges on `before` and `after`, where an empty range is an insertion point. Stay within the existing diff bounds, report image changes separately and list touched sections per side.

#### Scenario: Replay a change both ways

- **WHEN** a script compares versions containing Unicode, CRLF, an empty file and a removed final newline in either order
- **THEN** applying the inline edits in order to the before bytes yields the after bytes, and reversing the selections swaps added and removed
- **AND** replacing one word in a sentence reports one `changed` edit narrowed to the differing complete graphemes, never splitting a UTF-8 sequence or CRLF

#### Scenario: Locate deletions and insertions at the edges

- **WHEN** a final paragraph is deleted, text is added to an empty file or every line is removed
- **THEN** each edit's empty range marks the exact insertion point on its side, including the end of the file

#### Scenario: Identify repeated and moved sections

- **WHEN** an edit touches the preamble and the second of two identical headings, and another section is moved
- **THEN** each side lists every touched section, including the preamble, with byte offset and outline ID to distinguish repeated headings
- **AND** the move appears as a removal and an addition, never as a claim that a discussion or placement followed it

#### Scenario: Limit the outline without limiting source changes

- **WHEN** a changed side of `compare`, a restore preview or a round exceeds 256 KiB or 4,096 lines (count CRLF as one line ending, and lone CR or LF as one each)
- **THEN** skip parsing that side's outline, return an empty section list with `touched.before_limited: true` or `touched.after_limited: true` and identify the affected side in human output
- **AND** if the source contains none of `#`, `=` or `-`, report just the preamble without a limit flag because no heading is possible
- **AND** preserve the exact changes and compute the other side independently. Unchanged Markdown needs neither an outline nor a limit flag.

#### Scenario: Keep image changes apart

- **WHEN** only a granted image changed, or an image cannot be verified on one side
- **THEN** the result reports that image change or uncertainty separately and adds no source edit

#### Scenario: Fall back on divergent input

- **WHEN** two large unrelated versions exceed the diff budget
- **THEN** the result reports one complete `changed` edit marked as coarse within the same time and memory bounds, never an empty, equal or partial change list

### Requirement: Write a private round report

`doct round PATH --as HANDLE --html -o NEW` and `doct compare PATH FROM TO --html -o NEW` SHALL create a private standalone file without overwriting anything. Render both sides passively offline under review-experience "Read a comparison before choosing what to do", with a change index, source links and a full-document view. Include only the selected sides, handle, baseline state, generation time, outstanding work by safe ID and status, and the round decisions below.

#### Scenario: Read a round report offline

- **WHEN** a reviewer writes a round report and opens it in a narrow offline browser
- **THEN** they can step through each change, jump to its source on either side, switch to the full current document and see which proposals and threads remain open by ID
- **AND** the file uses the existing passive Markdown, diagram and image rendering under the hashed content policy, with no scripts from the inputs, external resources, write controls or network requests

#### Scenario: Read decisions after resolution

- **WHEN** a reviewer accepts or rejects a proposal after the pass and resolves the thread
- **THEN** the round report lists decisions only on new or changed visible proposals, even on resolved threads, separately from outstanding work
- **AND** each decision identifies the proposal and thread by ID and gives the applied revision or unknown legacy result for an acceptance

#### Scenario: Leave private material out

- **WHEN** the review has other checkpoints, proposal and message bodies, hidden quotes and a mark guard
- **THEN** the report contains none of them, nor storage paths, raw local error messages or credentials

#### Scenario: Report a first pass

- **WHEN** a reviewer with no pass writes a report
- **THEN** it shows the full current document and all outstanding work with the baseline `missing`, without marking everything as added
