## ADDED Requirements

### Requirement: Report addressed feedback with explicit evidence

`doct address` and MCP `address` SHALL append one immutable evidence message to a visible open thread for an earlier comment, ordinary reply or request question. Require nonblank evidence, the reviewed revision and the whole-thread guard, rechecked under lock. Store `address` with `message_id`, `feedback_digest`, `revision` and at most one link. Label it **reported addressed**. It SHALL NOT answer, assign, resolve, approve, decide or edit Markdown, and SHALL never be inferred.

#### Scenario: Supply exact address arguments

- **WHEN** a caller runs `doct address TARGET THREAD_ID --message MESSAGE_ID --revision REV --guard TOKEN` with exactly one of `--body TEXT` or `--body-stdin`, or calls MCP `address` with thread `id`, `message`, `body`, `revision` and `guard`
- **THEN** it may add one link, either `--suggestion SUGGESTION_ID` (MCP `suggestion`) or both `--start N` and `--end N` (MCP `start` and `end`) as UTF-8 byte offsets on that revision
- **AND** under the write lock doct rechecks the document binding, current source revision, whole-thread guard and live instance where applicable before storing `feedback_digest` for the target message's exact current state and the optional `suggestion_id` or `start` and `end`
- **AND** detached, ambiguous and artifact discussions are eligible, and agent attribution comes only from the caller's access

#### Scenario: Report a fix without closing the reviewer's question

- **GIVEN** an open thread assigned to `lee` with Lee's comment, an outstanding request to `sam` and a pending suggestion
- **WHEN** an agent with comment access addresses Lee's comment by message ID with evidence linked to that suggestion, using the inspected revision and guard
- **THEN** the new message identifies the comment, its exact state, the revision and the suggestion, with agent attribution from the agent's access, not its display name
- **AND** the thread stays open and assigned to Lee, the request stays outstanding, the suggestion stays pending and the source is unchanged
- **AND** the work projection in review-rounds lists the comment as reported addressed with a proposed edit awaiting verification and a decision, not as complete, approved or applied
- **AND** clients present it as a contributor's claim, not a verified change or the reviewer's conclusion

#### Scenario: Never infer an address

- **WHEN** a reply says “fixed”, a nearby passage changes, the suggestion is accepted or the thread is resolved without an address
- **THEN** no client reports the feedback as addressed from text, proximity, matching bytes, acceptance or resolution

#### Scenario: Report an edit made in another tool

- **GIVEN** an author revised a paragraph in an external editor after a question
- **WHEN** the author addresses the question with `--start` and `--end` naming the revised bytes on the current revision
- **THEN** the evidence identifies that range and revision as reported addressed in the source, distinct from a proposed edit and from an accepted proposal with a recorded result
- **AND** an explicit `--start 0` is required for a range at the start of the file; an omitted endpoint is not zero

#### Scenario: Refuse inferred, ambiguous or unguarded evidence

- **WHEN** a caller omits the guard, revision or target message, supplies a blank or invalid body, both link kinds, only one range endpoint, a range that is reversed, outside the source or splits a UTF-8 character, or a suggestion from another thread
- **OR** the target is a later message, the new message itself, a response, another address, withdrawn, on a hidden or resolved thread or in another review, or the revision, guard, binding or instance is stale
- **THEN** the command or tool fails before posting, without a message, version upgrade or change to either file
- **AND** a reader, or any role without reply permission for that review, can neither discover nor execute the action

#### Scenario: Keep evidence tied to the feedback it answered

- **GIVEN** an address for a reply that was later corrected, then withdrawn
- **WHEN** a reviewer inspects the discussion after each change
- **THEN** the address is first `stale` and then `unavailable`, never transferred to the corrected text or another message, and the withdrawn body stays absent
- **AND** a contributor can address the corrected reply afresh with a new message, leaving the earlier evidence in place

#### Scenario: Reconcile a lost result instead of posting twice

- **GIVEN** an address succeeded but its acknowledgement was lost
- **WHEN** the same actor reconnects
- **THEN** repeating the request with the old guard fails because the thread changed
- **AND** the actor identifies its own result by inspecting the thread for its message with the same target, link, revision and body, never by display name or recency alone, and reports conflicting or inconclusive evidence instead of retrying

### Requirement: Follow evidence in either direction

CLI and MCP `thread` results SHALL show each address with a derived `address_state` of `current`, `stale` or `unavailable`, and list `addressed_by` IDs on each addressed message and suggestion. Evidence SHALL lead from feedback to its linked change and back to the original quote or artifact target. Derive this only from the current visible review; never expose private pass history, retained bodies, other actors' guards or hidden discussions over HTTP or MCP.

#### Scenario: Distinguish evidence states

- **WHEN** a client inspects an address
- **THEN** it is `current` while the target is visible in the same state and the linked suggestion or range still identifies the reported evidence, `stale` after the target changed or a linked range's revision is no longer current, and `unavailable` after the target was withdrawn
- **AND** a suggestion link reports that suggestion's `status` and any `applied_revision`, and the thread reports the original quote or target with its current placement

#### Scenario: Trace a comment to its change and back

- **GIVEN** two identical passages, a comment on the second, a suggestion for it and an address linking both
- **WHEN** a script follows the comment's `addressed_by` to the address, then to the suggestion and its decision, and back to the thread's original quote
- **THEN** it reaches the same thread, suggestion and second occurrence from either end
- **AND** after the passage moves, repeats or disappears, the discussion stays discoverable as attached, ambiguous or detached with its original quote, never placed on the other occurrence

#### Scenario: Present an old result honestly

- **GIVEN** an address linked to a range on an earlier revision and an accepted suggestion whose applied revision is no longer current
- **WHEN** a reviewer inspects them
- **THEN** both identify their own revision and neither is presented as an exact range in today's source
- **AND** only a range on the current revision is offered as a current source location

### Requirement: Record the applied revision of an accepted proposal

Acceptance SHALL record `applied_revision`, the source revision its replacement produced, in the same publication as `accepted`; rejection records none. Report an acceptance without one as result unknown, never backfilled from equal bytes or a later revision. Clients SHALL distinguish pending proposals, acceptances with an applied revision, acceptances with unknown result, rejections and reported external edits.

#### Scenario: Distinguish applied source from a proposal and a report

- **GIVEN** a thread with a pending proposal, a legacy accepted proposal, a newly accepted proposal and an address with a range on the current revision
- **WHEN** CLI and MCP inspect the thread
- **THEN** the new acceptance reports the revision its replacement produced, the legacy one reports result unknown, the pending one is a proposal only and the range is a report that was not verified as applied
- **AND** a later unrelated edit does not change any of these records

### Requirement: Decide each proposal separately

Each decision SHALL use the existing decision path on one exact inspected suggestion with its own confirmation and fresh guard. Keep existing authority: local authorized editors, including the local terminal, or HTTPS human editors with source-write permission may accept; rejection keeps its roles; remote agents never decide. Never rebase, replay or batch proposals. Explain that cooperating locks cannot exclude an independent save after the final check.

#### Scenario: Accept one proposal and reject its neighbor

- **GIVEN** two pending proposals on one thread, one current and one stale after a source edit
- **WHEN** a local reviewer accepts the current proposal and then rejects the stale one using a fresh inspection
- **THEN** the source changes once for the accepted bytes with its applied revision recorded, the rejection leaves source unchanged, and each decision is final
- **AND** the first decision changed the whole-thread guard, so reusing the earlier guard fails without recording the second

#### Scenario: Refuse to overwrite a concurrent save

- **WHEN** another editor or tool saves the source between inspection and acceptance
- **THEN** acceptance fails, the newer source survives and the proposal stays pending for rejection or a new proposal on the current text
- **AND** only a proposal made afresh after inspecting the new revision can be accepted; the stale one is never accepted blindly or rebased
- **AND** address evidence, an agent's report or completion of a request never grants permission to decide
- **AND** the guidance explains that an editor outside doct can still save after the final check, so the reviewer should inspect the result

### Requirement: Request another round without reopening the previous one

After reviewing evidence, a reviewer SHALL be able to start another round on an attached text thread only with a new guarded `request` on the current revision and placement. Unplaced, detached or artifact discussion SHALL continue through an ordinary reply or a send in an active presentation. Earlier requests, responses, addresses and decisions keep their original targets and states. No address, acceptance, resolution or finish SHALL create a request or reopen a finished presentation.

#### Scenario: Ask again after an addressed comment

- **GIVEN** a completed request whose reviewed passage changed and an address reporting the change
- **WHEN** an editor requests Sam's review again on the current passage with a fresh guard
- **THEN** a new request ID targets the current revision while the earlier completion remains stale and the address remains reported addressed
- **AND** a request on a detached or artifact discussion is refused; the editor can reply there or send through an active presentation instead
- **AND** after a writer replaces a requested passage, doct never infers that the discussion is attached to the replacement text
