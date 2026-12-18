# agent-collaboration Specification

## Purpose

Let people and agents request and answer a review of an exact passage on one revision. Show current evidence, outstanding work and proposed changes. Let an authorized reviewer inspect and decide an edit without mistaking a reply, completion or approval for permission to change the source.

## Requirements

### Requirement: Ask a named reviewer about one passage

An authorized reviewer SHALL be able to request a review on an open attached text discussion. Append a discussion message with a nonblank question as its body, a stable message ID as the request ID and `request` metadata containing `to`, `revision`, UTF-8 byte `start` and exact `quote` from the current placement. Use case-sensitive assignment handles. Keep the request distinct from assignment, mention, ordinary reply, thread resolution and proposal status. None of these grants permission.

#### Scenario: Address a question without routing by prose

- **GIVEN** a discussion assigned to `lee` with a mention of `@sam` and a pending suggestion
- **WHEN** an editor requests evidence from `sam` about the second of two identical passages
- **THEN** the new message identifies Sam's handle, that occurrence's exact start and quote and the source revision
- **AND** the earlier mention was not a request, the assignment remains Lee's and neither the proposal nor source changes

#### Scenario: Decline an uncertain question

- **WHEN** a caller supplies a blank question, invalid recipient, stale revision or a hidden, missing, resolved, ambiguous or detached thread
- **THEN** the request fails without adding a message, initializing a review or changing either file

#### Scenario: Discuss a target without requesting a source decision

- **GIVEN** an editor assigns a discussion about a diagram node to `sam` and mentions `@lee`
- **WHEN** Sam follows the inbox entry and Lee follows the notification after the node disappears
- **THEN** both reach the original unplaced discussion and can reply there with comment permission
- **AND** neither client offers a passage request on that thread and even a guarded request while the node was attached would be refused

### Requirement: Answer a request once on the reviewed revision

Only a permitted contributor matching the requested handle SHALL answer a visible request on its open thread. Require the reviewed revision and same exact placement. Append one message with nonblank evidence and `response` metadata containing `request_id` and `outcome` (`complete` or `approve`). Check the relationship and uniqueness under lock. Neither outcome assigns, resolves, decides a proposal or changes source.

#### Scenario: Distinguish a reply, a completion and an approval

- **GIVEN** two requests for the same reviewer on the same revision
- **WHEN** that reviewer replies “approved” in ordinary prose and the editor resolves the thread
- **THEN** neither action records an outcome for either request
- **AND** after reopening, a completion for the first and approval for the second remain distinct and leave any proposed edit pending

#### Scenario: Refuse a mismatched review

- **WHEN** a different handle answers, a caller names an ordinary message, supplies blank evidence, omits the reviewed revision or answers after a source change or reattachment to another copy
- **THEN** no response is recorded, including when the caller supplies the newer source revision
- **AND** the original request remains tied to its original target; the reviewer can ask again against a fresh snapshot

#### Scenario: Recover a lost response

- **GIVEN** a successful answer whose acknowledgement was lost
- **WHEN** the same authorized respondent reconnects, inspects the current review and explicitly repeats the same request ID, revision, outcome and evidence with valid preconditions
- **THEN** the result identifies the existing answer without another write, notification or change record
- **AND** a different body or outcome conflicts; concurrent submissions cannot create more than one answer
- **AND** an obsolete guard can fail without writing; an agent and a human sharing a display label cannot claim each other's retry

### Requirement: Summarize the current review

Clients SHALL distinguish outstanding requests, completions, approvals, stale reviews and pending proposals using current visible data. Identify the thread, request, response or proposal and reviewed revision. A changed revision or placement no longer matching the saved start and quote makes a review stale. Never count a stale approval as current, or resolution as completion.

#### Scenario: Inspect the same grouped result through CLI and MCP

- **WHEN** either client requests a structured summary
- **THEN** the result includes `path`, `revision`, `document_id` and `summary`, an array of nonempty groups with `thread_id`, `outstanding`, `completions`, `approvals`, `stale` and `pending` arrays
- **AND** entries identify the request and any response or the pending suggestion, without duplicating the thread ID per item; a review without relevant activity returns `summary: []`

#### Scenario: Re-evaluate current evidence

- **GIVEN** an outstanding question, a completion, an approval and a pending proposal
- **WHEN** a reader inspects the summary, then a writer changes an unrelated paragraph
- **THEN** the original view distinguishes all four and the next identifies the earlier reviews as stale, not current approvals or completions
- **AND** the pending proposal still needs a decision; rejection removes it from pending without modifying source

#### Scenario: Do not transfer approval between occurrences

- **WHEN** a discussion with an approval moves between two identical passages without a source change
- **THEN** the approval still identifies its original request and becomes stale rather than applying to the other passage

### Requirement: Derive notifications separately from inbox and visits

Notifications SHALL identify current assignments, mentions, requests to a handle, answers to its requests and others' replies in discussions it participated in, with reason and target. Preserve `inbox` as open discussions assigned to or mentioning the handle. Use existing mention boundaries. Neither query SHALL mark anything read, persist a log, grant authority or return private history.

#### Scenario: Reach the right reviewer

- **GIVEN** Sam participates in one discussion and requests evidence from Jo, while Lee participates only in another discussion
- **WHEN** Jo answers and another participant replies to Sam's discussion
- **THEN** Sam can identify the answer and the other participant's reply, Jo can find the request and Lee receives neither merely for reading the document
- **AND** Sam's own replies are not reply notifications for Sam, and a request alone does not put the thread in Jo's assignment and mention inbox

#### Scenario: Distinguish the open inbox from participation

- **GIVEN** a reviewer created a thread, wrote a visible message or proposed a change
- **WHEN** another person posts an ordinary reply mentioning that reviewer twice and the discussion is resolved
- **THEN** notifications still identify the reply and one mention for that message, while the open inbox excludes it
- **AND** CLI and MCP JSON group `notifications` by `thread_id` with `items` identifying the `reason` and applicable message, request and outcome; no matches gives `notifications: []`

#### Scenario: Recompute instead of replaying

- **WHEN** a contributor edits out a mention, another withdraws a reply and a reviewer clears an assignment, hides an eligible thread and later restores it
- **THEN** obsolete reasons disappear independently, hidden discussions vanish from summaries and notifications and restoration returns only current evidence
- **AND** reading twice or reconnecting to the same state neither duplicates entries nor changes the review or unread state

### Requirement: Review proposed edits in both interactive clients

Browser and terminal SHALL support permitted assignment, unassignment, mentions, inbox, notifications, summary, requests, responses, proposals and decisions. Link each proposal by ID to its discussion, author, status, immutable revision, exact range and inline removed and added text. Distinguish moved, stale and unplaced targets. Make actions keyboard accessible and render untrusted content passively.

#### Scenario: Follow a proposal from a request

- **WHEN** a reviewer assigns a discussion, requests evidence and another client replies, answers and proposes an edit
- **THEN** each interactive client can reach the same discussion from the relevant list, tell the reply from the outcome and inspect the exact proposal beside its passage
- **AND** multiple proposals, an explicit deletion and a replacement containing markup, line breaks or terminal controls remain distinguishable without executing content or loading resources

#### Scenario: Hand off without source authority

- **GIVEN** an open loopback session or a protected editor without source-write permission
- **WHEN** a reviewer inspects a pending proposal in the browser or terminal
- **THEN** acceptance is unavailable and the client explains how a local editor can inspect and decide the identified suggestion against the reviewed source
- **AND** a permitted rejection records a final rejection without changing the source or granting acceptance; a reader cannot submit either choice

### Requirement: Confirm only the inspected proposal

Interactive clients SHALL show the full diff before acceptance and require cancellable confirmation of each decision even when optional prompts are off. Bind collaboration writes to the displayed review, source revision, thread guard and live instance where applicable. Recheck authority, guard, pending status for decisions and target under lock. Never silently refresh a guard, substitute another proposal or replay an uncertain decision.

#### Scenario: Confirm an exact deletion

- **GIVEN** a source-writing human HTTPS editor or a local terminal reviewer inspecting two suggestions on repeated multibyte text with CRLF and no final newline
- **WHEN** the reviewer cancels, then confirms deleting the selected occurrence
- **THEN** cancellation changes nothing and acceptance removes only those bytes
- **AND** another client reads the exact resulting source, one final `accepted` decision, the other proposal unchanged and the original discussion intact

#### Scenario: Invalidate an open confirmation

- **WHEN** another client changes the guarded thread or proposal, moves it to identical text, edits source elsewhere, replaces the review under reused IDs, changes login or restarts the server before confirmation
- **THEN** the old confirmation cannot act on the new state, overwrite intervening work or select a neighboring row
- **AND** after refreshing, an authorized reviewer can still explicitly reject a pending stale proposal without rebasing it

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
