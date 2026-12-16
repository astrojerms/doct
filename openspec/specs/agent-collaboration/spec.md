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
