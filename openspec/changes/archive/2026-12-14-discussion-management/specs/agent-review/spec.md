## MODIFIED Requirements

### Requirement: Enforce capabilities on every tool call

Default readers SHALL have `read`, `outline`, `section`, `threads`, `thread`, `inbox`, `changes` and `link`. Commenters add `comment`, `reply` and `suggest`. Editors add `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo`. Enforce launch path, identity, role, revision and target checks on every call. Reject unexpected arguments. No tool SHALL manage preferences or purge.

#### Scenario: Bind the commenter's identity and target

- **GIVEN** a commenter launched as `sam` on one document
- **WHEN** it calls `comment` with a matching quote and body
- **THEN** the message is attributed to `sam` and the `inbox` tool uses the same handle
- **AND** a call supplying `author`, `path` or a different inbox identity, or attempting `accept`, fails without mutation

#### Scenario: Require explicit edit authority and inspect conflicts

- **WHEN** a commenter submits a proposal and an editor invokes `accept` after a human save
- **THEN** the tool reports the stale edit as an error, leaving the source intact and the proposal pending

#### Scenario: Deny a matching handle and an implicit purge

- **GIVEN** a commenter launched with the same name as a legacy, protected or just-posted message's author
- **WHEN** it lists tools and attempts direct calls to edit, withdraw or undo a message or moderate its thread
- **THEN** those operations are neither offered nor executable by that commenter, even with valid IDs and guards
- **AND** no role including editor can call purge, override the launch role or supply an ownership proof

#### Scenario: Use stable targets through MCP

- **WHEN** a reader requests a link to one of two matching replies and an editor inspects the thread, edits and withdraws that reply and undoes the withdrawal
- **THEN** the link identifies the selected message without a path, the editor sees the same guards, edited state and action IDs as other authorized clients and only the edited reply returns
- **AND** a stale guard, missing undo ID or repeated undo fails without retry

#### Scenario: Recover a thread through tools

- **WHEN** an editor removes a highlight, deletes that thread with a fresh guard and then uses `trash` to restore it by ID and action
- **THEN** the hidden thread is absent from ordinary tool results until restored, trash contains no retained text and the restored discussion remains unmarked

## ADDED Requirements

### Requirement: Derive agent results from current discussion only

CLI and MCP inspection, inbox, `changes` and `watch` SHALL use current visible threads and message bodies only. Suppress mentions from withdrawn and superseded bodies, retain independent assignments and exclude hidden threads. Report edits, withdrawals, highlight changes and restoration as changes even at an unchanged source revision. Report thread deletion by removed ID. No record, cursor, stream or error SHALL carry retained discussion payloads, secrets or ownership proofs.

#### Scenario: Move a mention without losing an assignment

- **GIVEN** an open thread assigned to `lee` with a reply mentioning `@sam`
- **WHEN** the reply is edited to mention `@jo` instead, then withdrawn
- **THEN** Sam's mention disappears at the edit, Jo's at the withdrawal and Lee's assignment still routes the thread
- **AND** deleting the entire thread removes it from all inboxes until restored

#### Scenario: Follow current changes and removals

- **GIVEN** an observer saves a cursor before a distinctive private reply is withdrawn
- **WHEN** the observer resumes after withdrawal, then observes mark removal, deletion and targeted restoration of the thread
- **THEN** changes and watch report the changed thread without the body, the mark change, a `removed_threads` ID and the restored thread with the message still withdrawn
- **AND** no retained string reappears in results or encoded cursors, including after purge

### Requirement: Keep management separate from suggestion decisions

Managing discussion SHALL NOT retarget, apply, discard or reverse proposals. Deleted threads SHALL NOT accept contributions, assignments, suggestions or decisions. A pending suggestion SHALL prevent thread deletion. Interrupted acceptance SHALL block conflicting review writes including undo and purge until safely recovered.

#### Scenario: Leave a suggestion independent

- **WHEN** a reviewer edits a comment, removes the mark and attempts to delete the thread while its suggestion is pending
- **THEN** the proposed replacement, bytes, revision and pending status are unchanged and deletion fails with an actionable explanation
- **AND** a separate explicit decision remains final across later thread deletion and undo

#### Scenario: Preserve interrupted publication

- **GIVEN** an acceptance changed source bytes but could not record the decision
- **WHEN** a reviewer tries to withdraw, restore or purge discussion before recovery
- **THEN** the write cannot replace the review or damage recovery evidence and resuming the verified acceptance does not apply the edit twice
