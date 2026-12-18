# review-rounds Specification

## Purpose

Let each reviewer return to a revised document and see what changed since their own deliberate pass, which feedback is new, reported addressed or still waiting, and what remains to decide. Keep passes private and independent, summaries coherent and bounded, and applied source changes distinct from proposals and reports across every client.

## Requirements

### Requirement: Keep an independent review pass for each reviewer

A review pass SHALL be one reviewer's private observation of one local review: the history entry inspected and the discussion records then visible. Scope it to the review binding and exact, case-sensitive handle. A pass is not an approval, delivery, visit, read state or shared counter, and it grants nothing. Create or advance a pass only by a deliberate mark. Never infer one from matching bytes, times, revisions or another reviewer's pass.

#### Scenario: Keep durable and live passes alike

- **WHEN** Jo marks a pass with the local CLI or terminal, and in a browser or connected terminal for the same document, listener and reviewer
- **THEN** the local pass is durable as in revision-history "Mark a personal review pass deliberately" and "Keep personal pass records private and bounded", and the client pass lives in that open client as in review-experience "Keep a live comparison pass in the open client"
- **AND** the client pass survives closing only through "Save a live comparison pass only on request", and every view labels the pass's lifetime, origin and baseline state

#### Scenario: Return at different revisions

- **GIVEN** Jo marks a pass at revision A, a writer saves revision B, and Lee marks a pass at B
- **WHEN** the writer saves revision C and both reviewers inspect the round
- **THEN** Jo's round compares A with C and Lee's compares B with C, each listing only discussion records that are new or changed since their own pass
- **AND** Lee's mark changed neither Jo's pass nor any review, source or history entry visible to Jo

#### Scenario: Treat similar handles as different reviewers

- **WHEN** `Jo` has marked a pass and someone inspects the round with `--as jo` or a matching display name
- **THEN** the round reports a missing baseline for `jo`, and nothing about `Jo`'s pass is disclosed or advanced
- **AND** the handle only selects a pass; it authorizes no action the caller could not already take

#### Scenario: Keep activity from advancing a pass

- **GIVEN** Jo has a pass at revision A
- **WHEN** Jo opens, reads and compares in the browser and terminal, replies, reports evidence, accepts one proposal, rejects another, requests another round, refreshes, reconnects, restores, syncs and exits without marking
- **THEN** Jo's next round still compares from A and lists Jo's own new reply, evidence and both decisions as new or changed since that pass
- **AND** none of those actions authenticated Jo's handle, granted authority or changed another reviewer's pass

#### Scenario: Keep passes out of shared surfaces

- **GIVEN** Jo has a durable pass and a live pass in Jo's own browser
- **WHEN** a remote reader, a bound MCP client, a workspace session or a managed presentation peer inspects the review
- **THEN** neither pass, its existence, its baseline entry nor its prior source becomes available to it
- **AND** its summary, notifications and work are the same as if no reviewer had marked a pass

### Requirement: Summarize a round from one coherent observation

`doct round PATH --as HANDLE` SHALL report, from one observation of the source, granted images, review and pass, the `baseline` state (`missing`, `available` or `unavailable`), source changes with the sections touched on each side, discussion records new or changed since the pass, the current `work` and a mark guard. Never combine separately raced reads, substitute another baseline or write while reading. A live pass SHALL present the same content.

#### Scenario: Script a round

- **WHEN** a caller runs `doct round PATH --as Jo --json`
- **THEN** one object identifies `path`, `document_id`, current `revision`, `handle`, `baseline`, the selected pass entry ID and its revision when available, the source changes and touched sections, the `new` and `changed` record IDs, `work` and the mark guard
- **AND** it adds the local `history_directory` and `pass_file` locations whenever they can be determined, as places the user can manage, not new operations or grants
- **AND** human output gives the same content terminal-safely, and neither form writes anything
- **AND** neither location reaches another client, the standalone report or any shared surface

#### Scenario: Read a live round

- **WHEN** Jo inspects a round against a live pass in the browser or connected terminal
- **THEN** the client presents the same baseline states, source changes, new and changed records and work, using only data the client is currently authorized to see
- **AND** it labels the baseline as in live-review "Label the browser comparison baseline" and terminal-review "Label the terminal comparison baseline"
- **AND** because a live pass holds no image evidence, image changes since that pass are reported as unavailable, never inferred equal from matching Markdown

#### Scenario: Read a round before a review exists

- **GIVEN** a local Markdown file without an adjacent review
- **WHEN** Jo inspects the round and marks it with that guard
- **THEN** the round reports `baseline: missing`, the full current document, no discussion and `work: []`, and neither reading nor marking creates a review
- **AND** the local round names the `history_directory` and `pass_file` holding the retained plaintext, while `history`, `show`, `compare`, `restore` and the editor still require an initialized review
- **WHEN** someone then initializes the review
- **THEN** the binding has changed, so the earlier guard can no longer mark and the new review's round reports `baseline: missing` until Jo marks it afresh
- **AND** the earlier history and pass stay privately on disk, and the guide explains how to note their locations from `round` before switching so the user can preserve or remove them without guessing or running a command that would fail

#### Scenario: Start a first pass

- **WHEN** Jo inspects the round for a review with checkpoints, open discussions and a pending proposal, but has never marked a pass
- **THEN** the result reports `baseline: missing`, no selected entry and no source changes, and offers the full current document, every open discussion and the pending proposal as current work
- **AND** human output states that there is nothing to compare against yet, rather than reporting every section as changed or nothing as left

#### Scenario: Return to a revised design

- **GIVEN** Jo's pass is at entry E with revision A, and the writer then rewrote one section, deleted another and moved a third
- **WHEN** Jo inspects the round
- **THEN** the result reports `baseline: available` with E and A, the current revision, the sections touched on the before side and the after side separately, and the discussion records that are new or changed since E
- **AND** a full-document view and the original source of both sides remain available, as required by revision-history "Describe source changes as inline edits"

#### Scenario: Return after the pass entry disappears

- **WHEN** Jo's pass refers to an entry that is no longer in history
- **THEN** the result reports `baseline: unavailable` with the reason and the current content
- **AND** it never substitutes the latest entry, an entry with the same revision, a nearest match or another reviewer's pass
- **AND** a fresh guard from this round can mark a new pass that replaces it, while an older guard cannot
- **AND** a copy of the files in another binding has no pass of its own, so its round reports `baseline: missing`

#### Scenario: Refuse a damaged pass record

- **WHEN** Jo's pass record is damaged, unsafe or bound to another document
- **THEN** the result reports `baseline: unavailable` with the reason and the current content, without disclosing the record
- **AND** marking is refused, without replacing that record, until Jo removes just that pass as in revision-history "Keep personal pass records private and bounded"

#### Scenario: Observe once during concurrent work

- **WHEN** another client saves the source, replies and decides a proposal while Jo's round is being computed
- **THEN** the result describes either the state before or the state after each write, never source changes from one state with discussion or placement from another
- **AND** the mark guard returned with it identifies exactly the state the result describes

#### Scenario: Separate image evidence from Markdown changes

- **WHEN** only a granted image changed since the pass, or an image the pass captured is no longer granted
- **THEN** the round reports an unchanged Markdown revision with a separate image change or explicitly unavailable image evidence
- **AND** it never treats a recorded image as a live grant or the current file as evidence for the old one

### Requirement: Compare discussion by current visible record state

A round SHALL classify each currently visible thread, message, suggestion with its decision and applied revision, request and address evidence as `new`, `changed` or unchanged by its ID and current state against the pass. Never classify by time, revision or the whole-thread guard alone. Content removed, withdrawn, hidden or purged since the pass SHALL stay absent, uncounted and unreconstructed.

#### Scenario: Keep an old decision from looking new

- **GIVEN** Jo's pass saw an accepted suggestion on a thread
- **WHEN** an agent later replies on that thread
- **THEN** Jo's round lists just the reply as new; the acceptance is unchanged

#### Scenario: Notice a corrected or decided record

- **WHEN** after Jo's pass an author edits a message, a reviewer rejects a pending proposal and an agent reports a comment addressed
- **THEN** the edited message and the rejected proposal are changed and the address evidence is new, each identified by ID
- **AND** the round shows only their current visible content

#### Scenario: Leave removed discussion out

- **WHEN** after Jo's pass someone withdraws a reply, hides a thread and purges another
- **THEN** Jo's round neither shows nor counts them and does not reveal that they existed
- **AND** restoring the hidden thread unchanged makes it reappear as unchanged, not as new
- **AND** the round never reconstructs an earlier review, claims to know intervening saves or reports who saw what

### Requirement: Keep round summaries bounded

A round SHALL complete within the existing comparison, history, image and review limits, reporting a limited result explicitly instead of growing without bound. Reuse the bounded source alignment, which falls back to one exact coarse replacement, and the existing image comparison limit. Bound the pass set by the review record limit. Never omit current work, a changed record or a touched section silently. Never compute or store per-record body differences or keep prior discussion bodies.

#### Scenario: Fall back on a large rewrite

- **WHEN** the source changed too much for bounded alignment
- **THEN** the round reports a coarse replacement covering the exact changed source on both sides, labeled as coarse rather than as a precise inline change
- **AND** each side lists every touched section or explicitly reports the outline limit as in revision-history "Describe source changes as inline edits"

#### Scenario: Compare a long line

- **WHEN** the first character of a 16 MiB ASCII line changes
- **THEN** the browser and local comparison identify the same one-byte replacement without storing a list of grapheme boundaries

#### Scenario: Report a limited image comparison

- **WHEN** both sides reference more images than the comparison limit
- **THEN** the round flags the image comparison as limited, and an omitted image never looks removed or unchanged

#### Scenario: Refuse an oversized pass

- **WHEN** a stored pass exceeds the record limit or cannot be decoded strictly
- **THEN** the round reports `baseline: unavailable` without reading other passes or shortening the stored record
- **AND** marking refuses to replace that record until it is removed

### Requirement: Show all remaining work by kind

The CLI and MCP summary, `doct round`, rendered snapshots and `Doct-Work: 1` source snapshots SHALL return the same `work` without changing `summary`. Group every open thread and pending proposal by visible thread in review order. Identify feedback, request, address evidence and proposal IDs and the kinds `needs_response`, `awaiting_verification`, `placement_check` and `pending_decision`. Include decided proposals as context. Address evidence never removes a thread from work.

#### Scenario: Include work regardless of state

- **GIVEN** open threads that are unmarked, unassigned, detached, unplaced or stale, a stale pending proposal and a pending proposal on a resolved thread
- **WHEN** a reader requests work
- **THEN** every one appears, independent of any pass, mark, assignee, placement or staleness
- **AND** `placement_check` covers ambiguous, detached and unplaced discussions and unverified artifacts, and, checked independently of the discussion, each request or proposal whose saved target is stale or moved
- **AND** a discussion that its context relocated with confidence remains attached and needs no placement check for its own placement

#### Scenario: Keep a confidently moved passage attached

- **WHEN** an unrelated edit above a commented passage shifts its offset while its quote and context still match
- **THEN** the discussion remains attached at its new place and is not reported as uncertain
- **AND** an outstanding request and a pending proposal saved at the old offset are each flagged as moved for a placement check, and the proposal also remains `pending_decision`

#### Scenario: Show decided context and bodies

- **WHEN** a thread has an accepted proposal with an applied revision, a legacy accepted proposal and a rejected proposal
- **THEN** its work group identifies the applied revision, the unknown legacy result and the rejection as decided context, not as pending
- **AND** message bodies are fetched through `thread`, not repeated in `work`

#### Scenario: Keep addressed feedback open

- **WHEN** an agent reports that a question was addressed, as in agent-collaboration "Report addressed feedback with explicit evidence", and links a proposal
- **THEN** the thread remains in work as `awaiting_verification` with `pending_decision`, the address evidence and proposal IDs
- **AND** it leaves work only after a permitted resolution, withdrawal or hiding, and once no proposal on it is pending

#### Scenario: Keep displaced feedback discoverable

- **WHEN** one discussion's passage moves, a second's passage repeats so that its placement becomes ambiguous, and a third's passage is deleted
- **THEN** all three remain in work with their original quotes or typed targets reachable; the moved one is attached at its new place, while the ambiguous and detached ones carry `placement_check`
- **AND** a stale pending proposal on the deleted passage remains `pending_decision` and is flagged for a placement check

#### Scenario: Agree across clients

- **WHEN** a resumed agent reads work through the CLI and bound MCP while reviewers watch the browser and terminal
- **THEN** each returns the same groups, IDs and kinds for that state, within the caller's visibility
- **AND** an empty review returns `work: []`

### Requirement: Distinguish applied source from proposals and reports

Rounds and work SHALL keep apart source changes, found only by comparing exact bytes; proposals, pending until decided, with accepted ones identifying the revision their acceptance produced or an unknown legacy result; and address evidence, labeled **reported addressed**, never applied or verified. Never attribute a source change to a proposal or report by matching text, proximity, time or acceptance.

#### Scenario: Read three kinds of change

- **GIVEN** since Jo's pass a writer edited one paragraph externally, a reviewer accepted one proposal, another proposal is pending and an agent reported a comment addressed by a same-thread proposal
- **WHEN** Jo inspects the round
- **THEN** both source changes appear as source changes, with the accepted proposal identifying the revision its acceptance produced, as recorded by agent-collaboration "Record the applied revision of an accepted proposal"
- **AND** the pending proposal and the report are listed separately, and the external edit is not attributed to any proposal or report

#### Scenario: Keep an earlier acceptance honest

- **WHEN** a proposal accepted before the upgrade is shown, or a later edit removed the text an acceptance inserted
- **THEN** the legacy acceptance reports an unknown result, and the later one still identifies the revision its acceptance produced
- **AND** neither claims that the current source still contains the accepted change

### Requirement: Keep passes independent of round actions

Marking a pass SHALL remain separate from deciding proposals, reporting evidence and requesting another round as in agent-collaboration "Decide each proposal separately", "Report addressed feedback with explicit evidence" and "Request another round without reopening the previous one". Each action needs its own current guard. None of them marks a pass, and a mark performs none of them.

#### Scenario: Mark after asking for another revision

- **WHEN** Jo accepts one proposal, rejects another, requests another revision of a still-attached passage and then marks the pass with a guard read before those actions
- **THEN** the mark fails without writing, because the inspected state changed
- **AND** after inspecting the round again, a fresh mark records the state including both decisions and the request, while the request remains outstanding work

### Requirement: Demonstrate review rounds across clients

Release evidence for review rounds SHALL exercise the real binary with two local reviewers, the browser, an interactive terminal, the CLI and bound stdio MCP on one review. Cover returning at different revisions with missing and unavailable baselines, rendered and source comparison in both clients, evidence followed in both directions, independent decisions, another requested round, a concurrent external save and an interrupted mark. Record executed results separately from proposed checks.

#### Scenario: Complete two rounds with two reviewers

- **GIVEN** Jo marks a pass, an agent replies, reports one comment addressed and proposes two edits, and Lee then marks a pass
- **WHEN** a writer edits the source and Jo and Lee each inspect the round in different clients
- **THEN** each sees changes and new records since their own pass, the full document, and in the browser and terminal the rendered additions, changes and deletions with their original source
- **AND** both can follow a comment to its proposal or reported evidence and back to the original quote or artifact
- **AND** the two proposals made before the writer's edit are shown as stale, not as acceptable edits of the new revision

#### Scenario: Decide under concurrent change

- **GIVEN** the agent inspects the writer's revision and proposes three fresh edits
- **WHEN** Jo rejects both stale proposals, accepts one fresh proposal and rejects a second, and an external save then changes the source before Lee confirms acceptance of a third fresh proposal
- **THEN** Jo's acceptance changes only the reviewed bytes and records its applied revision, and Lee's confirmation fails on the changed revision without overwriting the external save
- **AND** Lee can reject that now-stale proposal or wait for a proposal made afresh on the new revision and accept that one; no proposal is rebased or accepted blindly
- **AND** neither decision resolves a thread or advances a pass

#### Scenario: Request the next round where it still applies

- **WHEN** Jo requests another round on a passage that is still attached, and on a discussion whose passage the writer replaced
- **THEN** the first becomes a new guarded request on the current revision, and the second is refused rather than attached to the replacement text, leaving a reply or an active presentation's send
- **AND** no finished presentation is reopened

#### Scenario: Resume an agent from remaining work

- **WHEN** a resumed agent reads `work` through the CLI and bound stdio MCP after these rounds
- **THEN** it can identify every open, stale, detached, reported-addressed and pending item without access to any pass or private history
- **AND** it can answer or report evidence but cannot decide proposals or resolve feedback through these interfaces
- **AND** its local stdio writes carry its launch name as a display name, distinct from the `agent` marker of an access-verified remote agent

#### Scenario: Recover from an interrupted mark

- **WHEN** a mark stops after its checkpoint is committed but before its pass record is replaced, or just after the replacement
- **THEN** the next round reports the complete previous or new pass respectively, never a mixture; after the earlier stop the checkpoint is an ordinary entry and a fresh guard can mark again without recording it twice
- **WHEN** a mark stops while its checkpoint is still staged
- **THEN** history reports the incomplete staging and keeps refusing new checkpoints until the reviewer recovers it as guided, the round still reports the previous pass, and doct never removes unverified files to let a retry succeed
