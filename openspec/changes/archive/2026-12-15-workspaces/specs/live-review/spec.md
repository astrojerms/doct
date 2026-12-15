## ADDED Requirements

### Requirement: Serve separate reviews under one workspace origin

`doct workspace ROOT serve` SHALL keep listener, TLS, origin, request, rendering and login protections. Serve the navigator at `/`, `GET /api/workspace` for the tree, `POST /api/workspace` for bounded JSON `list`, `search` or `inbox`, and `GET /d/ID/api/document`, `POST /d/ID/api/threads` and `GET /d/ID/api/events` for an exact canonical ID. Bind responses to that document and session. No file server, default document or global selection.

#### Scenario: Keep two clients independent

- **WHEN** one client inspects A and another opens B under the same server, then both post to equal thread IDs
- **THEN** each receipt identifies the intended review, instance and revision and each event stream refers only to its own review
- **AND** neither connection changes where the other reads or writes

#### Scenario: Reject alternate paths to data

- **WHEN** a caller tries a basename, ID prefix, noncanonical escaped or traversing route, legacy unscoped review endpoint, foreign origin, query-string credentials or arbitrary path argument
- **THEN** no review, path, credential, redirect to file content or mutation is available through that request
- **AND** sending a document link never changes the origin to which a client sends a credential

### Requirement: Authorize before reading a workspace candidate

Open HTTP SHALL remain loopback-only without acceptance. Protected users SHALL require distinct explicit `documents` IDs in the private access file alongside a human role. Keep agent `grants` separate and bearer-only. Intersect project, principal and any `allow` subset before per-document I/O. Enforce roles on every endpoint. No authority from labels, paths, links or posted actors. Never expose private storage details, raw filesystem errors or credentials.

#### Scenario: Require explicit human scope

- **WHEN** a human access entry lacks `documents`, contains duplicates, has an empty list or requests a wildcard in workspace mode
- **THEN** protected startup fails without falling back to open service
- **AND** an existing valid human-only single-review access file still works in single-file mode without gaining workspace access

#### Scenario: Protect workspace credentials at startup

- **WHEN** a workspace access, certificate or key file is non-regular, hard-linked or reached through any symlink, or either certificate chain or key exceeds 16 MiB
- **THEN** startup fails without exposing private data or opening an unprotected listener

#### Scenario: Bound workspace identities without changing them

- **WHEN** a human or agent name exceeds 4,096 UTF-8 bytes in workspace access configuration
- **THEN** startup rejects it instead of truncating the identity or repeating an oversized actor in each catalog entry
- **AND** the workspace name limit does not apply to single-review mode

#### Scenario: Intersect before querying

- **GIVEN** an agent with grants for A and B and a query restricted to A
- **WHEN** the agent lists, searches or requests its inbox while B is missing or contains a distinctive match
- **THEN** only A is opened for that query and neither results, pagination nor errors reveal B
- **AND** a direct request for an ungranted review cannot return a snapshot, confirmation, event, snippet, cursor, name or indication of its existence

#### Scenario: Preserve different roles in one login

- **GIVEN** an agent reader of A and proposer on B and a human editor with `source_write: true` for A only
- **WHEN** the agent tries to suggest on each and the human tries to accept on each
- **THEN** only the agent suggestion on B and an otherwise valid human acceptance on A are permitted
- **AND** the agent cannot log in through the browser, decide a proposal or moderate either review, and an ordinary editor without source permission cannot accept

### Requirement: Bind every workspace write and subscription through completion

Every workspace write SHALL bind route ID, inspected document ID, displayed instance, revision and operation-specific preconditions. Check authority and actual identity under lock and before disclosure. Never replace a precondition or automatically retry. Reauthorize queries, snapshots, events and reconnects including idle subscriptions. Distinguish credential loss from one unavailable review.

#### Scenario: Change targets while a write waits

- **WHEN** a client submits a highlight, reply, status change, reattachment, moderation or collaboration action with conflicting route and inspected identity, changed instance, stale revision or stale required guard
- **THEN** the operation fails without changing either review even when both are allowed and have matching thread IDs
- **AND** substituting a review between authentication and acquiring the lock cannot redirect a valid request or return the substituted review's revision

#### Scenario: Lose a single document

- **WHEN** an active review becomes invalid, inaccessible or bound to a different ID
- **THEN** subscriptions to that review end without emitting replacement data, stale catalog entries disappear and fresh access to that binding is denied
- **AND** eligible human login, logout and access to other authorized reviews still work

#### Scenario: Revoke an idle client

- **WHEN** access configuration changes, is replaced, disappears or becomes unsafe
- **THEN** protected access stops including existing cookies, bearer calls and idle streams, and restoring the file cannot revive the server without restart
- **AND** a changed browser login invalidates its previous instance and cannot inherit previously displayed content, drafts or permissions
