## MODIFIED Requirements

### Requirement: Derive agent results from current discussion only

CLI and MCP inspection, inbox, `changes`, `watch` and local CLI `follow PATH REF --json` SHALL use only current visible threads and bodies. Suppress mentions from withdrawn and superseded bodies, retain independent assignments and exclude hidden threads. Report edits, withdrawals, mark changes and restoration even on unchanged source. Report thread deletion by removed ID. No record, cursor, stream or error SHALL carry retained discussion payloads, secrets or ownership proofs.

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

#### Scenario: Inspect a PR destination locally

- **WHEN** a script follows a reference after one reply is corrected and another withdrawn
- **THEN** JSON identifies the same `document_id`, `revision` and `thread` as current local thread inspection, with the corrected body and empty withdrawn slot, not their earlier text
- **AND** hiding the thread leaves no result or retained detail in a diagnostic

### Requirement: Exchange workspace destinations across clients

CLI `doc ID link` and workspace MCP `link` SHALL produce a document, thread, visible message or exact passage reference. CLI `doc ID follow FRAGMENT` and workspace MCP `follow` SHALL resolve the same fragments as interactive clients, returning the authorized current target identity and applicable revision, coordinates or discussion IDs without launching a viewer. Require the explicit authorized document ID and current visible evidence. GitHub references SHALL NOT extend workspace or MCP access.

#### Scenario: Exchange a precise destination

- **WHEN** an agent builds a link for the second occurrence of a phrase using its inspected revision and byte range and a reviewer follows the same fragment from CLI or TUI
- **THEN** both identify the same document and occurrence and the link can also be used at the workspace browser root
- **AND** changing the addressed document, mixing selector kinds, using a stale revision or supplying a withdrawn message cannot resolve an alternate target

#### Scenario: Keep single-file references out of agent grants

- **WHEN** an agent offers a PR reference instead of a workspace fragment or requests local PR reference operations through MCP
- **THEN** neither discovery nor direct calls allow that navigation, publication or access to another file
- **AND** the existing authorized workspace fragments and single-review message links still work in their own scopes
