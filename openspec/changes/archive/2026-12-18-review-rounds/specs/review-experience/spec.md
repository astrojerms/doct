## MODIFIED Requirements

### Requirement: Read a comparison before choosing what to do

Terminal, standalone HTML and live browser and terminal comparisons SHALL identify both sides in the chosen order and show additions, changes and removals inline in the rendered document from "Describe source changes as inline edits", labeled in text, not color alone. Keep removed text inert, give a source fallback and full view, and separate applied changes from proposals and reports. Comparison is never permission to restore, accept or mark a pass.

#### Scenario: Read the change in either direction

- **WHEN** a reviewer compares two checkpoints in a terminal and opens the corresponding HTML offline in a narrow browser
- **THEN** both show the same paragraph replacement and changed arrow in context, including the end of a long statement, with long changes reachable by keyboard
- **AND** reversing the choices reverses the additions and removals and the reader can identify which version to open next

#### Scenario: See a deletion where it happened

- **WHEN** a reviewer compares a version whose last paragraph was deleted, then one with every line deleted
- **THEN** each client shows the removed text as inert rendered runs or rows of the old side, labeled as removed at its insertion point at the end of the after side, and can open its exact old source
- **AND** selecting, searching or commenting in the current document never selects or targets the removed text, which never enters selectable current source or a terminal selection range

#### Scenario: Move between rendered and source views

- **WHEN** a reviewer reads a prose and diagram change in the rendered comparison
- **THEN** they can see where prose and diagram source changed, jump to the exact source of each side and switch to the full current document and back
- **AND** the current review's placement on each side stays distinct from historical discussion

#### Scenario: Tell applied changes from proposals and reports

- **GIVEN** one accepted proposal applied between the sides, one pending proposal and a reply reporting that feedback was addressed by an external edit
- **WHEN** the reviewer reads the comparison
- **THEN** only the accepted proposal and the external edit appear as source changes; the pending proposal is labeled as a proposal and the report as reported addressed, not verified as applied
- **AND** an earlier accepted result is shown as today's exact range only when the revision and bytes still match

#### Scenario: Fall back to source honestly

- **WHEN** a change affects only hidden syntax, an entity spelling, a link destination, trailing whitespace, a generated diagram or an unmappable boundary
- **THEN** the rendered view states that the change is visible only in source and links to the exact bytes on both sides, without guessing a rendered position

#### Scenario: Reconsider a restore

- **GIVEN** a reviewer has disabled optional confirmations and previewed an earlier design
- **WHEN** the reviewer stops at the preview or cancels instead of explicitly confirming
- **THEN** the source, discussion and history remain unchanged
- **AND** the preview distinguishes replacing Markdown from recovering an image or undoing review decisions

#### Scenario: Review a stale restore

- **WHEN** an external save prevents a previewed restore
- **THEN** the refusal tells the reviewer how to compare the current file with the intended checkpoint and obtain a fresh preview for that file
- **AND** merely inspecting the differences cannot confirm, accept or mark anything

## ADDED Requirements

### Requirement: Keep a live comparison pass in the open client

The browser and connected terminal SHALL let a reviewer deliberately keep a comparison pass for the displayed revision in memory only, scoped to the exact reviewer, listener instance, `document_id` and presentation `review_id` where one applies. Never upload or share it. Clear it on any change of access or scope. Report the baseline as `available` while a pass applies and `missing` otherwise, labeled as kept for this session only.

#### Scenario: Compare after a live save

- **WHEN** a browser reviewer keeps a pass on the open view, the host saves a revision and the reviewer opens the comparison
- **THEN** the browser shows the inline changes since that pass and the outstanding work without sending the earlier source to the server, another tab or another client
- **AND** a connected terminal for the same reviewer keeps its own pass and is unaffected

#### Scenario: Hold only what the comparison needs

- **WHEN** a reviewer keeps a live pass
- **THEN** it holds only the inspected Markdown, its revision, the visible-record fingerprints described in "Keep personal pass records private and bounded" and, in the browser, the bounded heading index of that Markdown
- **AND** with no image evidence in the pass, image changes since it are reported as unavailable, never inferred equal from matching Markdown
- **AND** alignment with the current source uses the same inline edit contract and shared fixtures as the CLI within the existing comparison bounds, falling back to a labeled coarse replacement beyond them

#### Scenario: Lose the context

- **WHEN** access is lost, the listener restarts, the reviewer name changes, a protected login expires or the document or presentation changes
- **THEN** the client discards the pass, reports the baseline as `missing` and never compares against a pass from the previous context

#### Scenario: Reopen without a pass

- **WHEN** a reviewer closes and reopens the browser without saving the pass
- **THEN** the client shows the full current document and all outstanding work with the baseline `missing`, instead of treating everything as new or nothing as left
- **AND** for a local file it points to the local `doct round` report rather than any server route

### Requirement: Save a live comparison pass only on request

Both interactive clients SHALL offer keyboard-accessible controls to save, restore with its code or discard a live comparison pass, using the existing encrypted presentation recovery primitives in a separate namespace. Offer saving only for ordinary open local or loopback reviews and trusted local presentations. Store only the pass, its binding, listener origin and save time. A failed restore reports the baseline as `unavailable` without substitution.

#### Scenario: Return after closing

- **GIVEN** a reviewer saved a pass in the browser on a loopback review and kept the fresh random code
- **WHEN** they reopen the same review in the same browser profile and origin, enter the code and confirm the displayed origin and save time
- **THEN** the browser authenticates the record bound to the exact reviewer, `document_id` and presentation `review_id` where one applies, and compares that pass with the current revision and outstanding work
- **AND** the restored pass is labeled with its lifetime, origin and save time

#### Scenario: Restore the inspected outline without a preview

- **WHEN** the browser saves or restores a pass
- **THEN** it validates the heading index against the inspected Markdown's byte and line limits, ordered line starts, heading levels and UTF-8 label ranges, rejecting invalid data without replacing a previous save
- **AND** it keeps only offsets and levels or a limit indication in the same encrypted record, with no additional text, rendered markup, grants, storage or lifetime
- **AND** an older pass without an index remains readable and labels the earlier outline unavailable instead of guessing sections or sending earlier bytes to the listener

#### Scenario: Fail to restore without disclosure

- **WHEN** no restore is attempted, or a restore uses a wrong code, another reviewer name even by case, or a damaged, unsafe or mismatched record
- **THEN** the baseline stays `missing` without an attempt and is `unavailable` after a failed one, with nothing substituted
- **AND** the client never reveals whether a saved pass exists or what it contains

#### Scenario: Restore on a new listener

- **WHEN** a terminal reviewer restores a saved pass after the presentation resumes on a new listener
- **THEN** the terminal shows the original origin and asks for deliberate confirmation before use, and labels current images as not verified against the pass

#### Scenario: Store no sensitive extras

- **WHEN** a reviewer saves a pass on a review with granted images, proposals, replies and a mark guard
- **THEN** the saved record contains no image bytes or grants, guards, keys, credentials, message or proposal bodies or drafts

#### Scenario: Keep protected and remote reviews out of storage

- **WHEN** a protected or non-loopback reviewer keeps a live pass
- **THEN** no save control is offered, nothing is written to personal storage and the pass ends with the session

#### Scenario: Keep comparison passes apart from drafts and history

- **GIVEN** an ordinary draft, an encrypted presentation draft and a saved comparison pass for the same reviewer and review
- **WHEN** the reviewer restores, discards or loses one of them
- **THEN** the others are neither offered, unlocked, cleared nor changed, and no code opens more than one kind of record
- **AND** search, settings, the private revision history and the CLI `round` command never read a saved comparison pass
- **AND** the terminal keeps saved passes in their own private profile tree, reserved like other private storage so that it can never be chosen as a review or source location

#### Scenario: Save without side effects

- **WHEN** a reviewer saves, restores or discards a comparison pass
- **THEN** no durable pass is marked and nothing is posted, sent or accepted, and drafts, history and settings are unchanged

#### Scenario: Fail without claiming a save

- **WHEN** encryption is unavailable, storage is denied or full, or a save is interrupted
- **THEN** the client reports that the pass is kept only in memory, never falls back to plaintext and leaves any earlier complete save intact
