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
