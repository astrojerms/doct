## ADDED Requirements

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
