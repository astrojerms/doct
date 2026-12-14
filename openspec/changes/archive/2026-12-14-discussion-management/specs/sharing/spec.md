## MODIFIED Requirements

### Requirement: Pack one document with explicit local assets

`doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]` SHALL create a ZIP with v1 `manifest.json` describing `document` (basename), `assets` (relative paths) and `discussions` (boolean). Preserve UTF-8 document and asset bytes under `files/` without following source links. Resolve assets relative to the document directory. Only `--with-discussions` SHALL include a validated editable sharing copy of `PATH.doct.json`.

#### Scenario: Send a clean document

- **GIVEN** a reviewed `notes/plan.md` referencing `img/map.png`, another file and a remote resource
- **WHEN** the author runs `doct pack notes/plan.md -o plan.doct --asset img/map.png`
- **THEN** the inventory contains `plan.md` and `img/map.png` only, with `discussions` false
- **AND** the archive contains neither sidecar data nor other dependencies and packing makes no network request

#### Scenario: Include a review explicitly

- **GIVEN** a review with resolved and detached threads, replies, assignments and suggestions
- **WHEN** the author packs the document with `--with-discussions` and unpacks it
- **THEN** the restored sidecar retains the review ID, thread IDs, anchors, visible discussion and proposal decisions
- **AND** a missing, invalid or unsupported review or interrupted acceptance prevents packing with that option

#### Scenario: Reject unsafe inputs

- **WHEN** a caller requests a URL, an absolute or traversing asset path, a symlink, a special file, the review or its recovery journal as an asset, or two colliding names
- **THEN** packing fails without publishing an archive or changing the inputs

#### Scenario: Send an editable copy without recovery

- **GIVEN** distinctive text in a superseded edit, a withdrawn message, a deleted thread and an already purged history
- **WHEN** a reviewer packs with discussions, inspects decompressed entries and unpacks into a new directory
- **THEN** none of those payloads is present, even in hidden history, and the recipient cannot undo the sender's withdrawals or recover a deleted thread
- **AND** visible bodies, withdrawn slots, deliberate mark suppression and stable identities survive, new replies are possible and the sender's recoverable actions remain available locally
- **AND** the copy keeps merge evidence but no prior undo capability, preferences or credentials

### Requirement: Merge sidecar history by stable identity

`doct merge BASE OURS THEIRS` SHALL accept three valid regular sidecars with one document ID. Combine thread, message and suggestion additions once by ID in deterministic history order. Merge compatible status, assignee, whole anchor and pending decisions independently against the base. Require coherent per-target evidence extending the base for managed changes. Validate and atomically replace only `OURS` on success. Never edit source, apply proposals or configure Git.

#### Scenario: Preserve concurrent contributions

- **GIVEN** two branches of one initialized review each add a thread and a reply to the same existing thread
- **WHEN** Git invokes the configured driver on the three sidecars
- **THEN** the merged review includes each contribution once, preserving the original discussion and each branch's reply order
- **AND** the same inputs produce the same ordering

#### Scenario: Combine compatible decisions

- **GIVEN** one branch reattaches a thread and changes its assignment, while the other resolves it and decides a pending suggestion
- **WHEN** the driver merges the review
- **THEN** the result has the new explicit anchor, assignee, status and decision, with the original quote and the suggestion's own target unchanged

#### Scenario: Do not invent a resolution

- **WHEN** the branches choose different assignees or anchors for one thread, give one suggestion opposite decisions or add different content under one ID
- **THEN** the command reports a conflict and exits nonzero without modifying any input or inserting conflict markers

#### Scenario: Reject unsafe history or files

- **WHEN** an input is corrupt, has duplicate IDs, belongs to a different review, drops required evidence, directly rewrites a message or final decision without a valid transition, or the output aliases another input
- **THEN** the command exits nonzero and leaves all three inputs unchanged

#### Scenario: Merge independently by message ID

- **GIVEN** a v1 base with several messages, one branch withdrawing the opener and correcting a reply and the other adding a reply and correcting a different message
- **WHEN** Git invokes the driver in either branch order
- **THEN** both corrections, the withdrawal and the new reply survive once with stable IDs and deterministic order
- **AND** an unchanged old copy cannot restore a body, removed mark or deleted discussion

#### Scenario: Reject competing intentions

- **WHEN** branches edit the same message differently, edit versus withdraw it, delete a thread versus reply or otherwise change that thread, or remove a highlight versus reattach it
- **THEN** the driver conflicts in either direction without choosing by timestamp or writing a partial result
- **AND** a rewritten base transition, missing record, incompatible history or invalid downgrade also fails even if both sides repeat the change

#### Scenario: Refuse resurrection after redaction

- **GIVEN** one branch purged retained content or stripped it for sharing and another carries a compatible pre-deletion v1 review, pre-purge recovery payloads or a competing stale undo
- **WHEN** the driver reconciles each pair with its common base in either direction
- **THEN** compatible merges preserve the redaction and independent replies without reimporting content even into hidden history
- **AND** divergent restores or unprovable ancestry conflict without replacing inputs

## ADDED Requirements

### Requirement: Export only current, readable discussion

An opt-in standalone HTML export SHALL display current message bodies, edit attribution and time, withdrawn slots and visible threads only. Preserve access to deliberately unmarked threads without painting their highlights. Do not include private history, deleted threads, ownership proofs, controls for recovery, credentials or personal preferences anywhere in the page, including embedded data. Treat edited text as untrusted.

#### Scenario: Inspect the entire reading copy

- **GIVEN** distinctive private text only in withdrawn, superseded, hidden and purged content, and markup in a current edit
- **WHEN** a reviewer exports with discussions and inspects the HTML and offline view
- **THEN** no private string occurs anywhere, the current edit renders as text with its edit metadata and a suppressed mark does not return
- **AND** separately visible source, quotes, proposals and surviving replies remain readable
