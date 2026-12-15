## MODIFIED Requirements

### Requirement: Enforce capabilities on every tool call

Default readers SHALL have `read`, `outline`, `section`, `threads`, `thread`, `search`, `inbox`, `changes` and `link`. Commenters add `comment`, `reply` and `suggest`. Editors add `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo`. Enforce launch path, identity, role, revision and target checks on every call. Reject unexpected arguments. No tool SHALL manage preferences or purge.

#### Scenario: Bind the commenter's identity and target

- **GIVEN** a commenter launched as `sam` on one document
- **WHEN** it calls `comment` with a matching quote and body
- **THEN** the message is attributed to `sam` and the `inbox` tool uses the same handle
- **AND** overriding authorship on a write, supplying `path` or a different inbox identity, or attempting `accept` fails without mutation

#### Scenario: Filter by author without impersonating anyone

- **WHEN** a reader lists tools and calls `search` with another reviewer's `author` name
- **THEN** the tool is listed and returns matching visible discussions for its launch file without changing the launch identity
- **AND** only `search` accepts `author` as a filter, and attempts to supply a different path, a session URL or personal unread state fail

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
