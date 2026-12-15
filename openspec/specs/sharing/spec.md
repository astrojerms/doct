# sharing Specification

## Purpose

Let reviewers send an editable document with selected assets or a standalone reading copy. Include current discussion only by explicit choice, without retained recovery payloads. Combine compatible sidecar histories in Git without editing the source, discarding conflicting decisions or reviving withdrawn or purged content.

## Requirements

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

### Requirement: Unpack a closed and bounded inventory

`doct unpack FILE.doct -o NEW_DIRECTORY` SHALL restore the document, optional review and assets to a new directory. Require a supported manifest and exactly the declared regular files at unique portable relative paths. Bound entry counts and expanded bytes. Pack and unpack SHALL stage output, reject existing targets, reserved review or journal names and input aliases, and print the output path on success. Errors SHALL leave no partial output.

#### Scenario: Restore relative links

- **GIVEN** a packed Markdown file with CRLF endings and a nested binary asset
- **WHEN** a recipient runs `doct unpack plan.doct -o copy`
- **THEN** `copy/plan.md` and `copy/img/map.png` have their original bytes and no link rewriting is needed
- **AND** a package without discussions creates no sidecar

#### Scenario: Refuse an untrusted archive

- **WHEN** the ZIP has an unsupported manifest version, a missing or extra entry, duplicate entries, a file/directory collision, an escaping path, a link, an invalid review, corrupt data or excessive expanded size
- **THEN** unpacking fails with a diagnostic, creates no destination and writes no file outside the staging area

#### Scenario: Protect existing work

- **WHEN** a pack or unpack target already exists, even as an empty directory or symlink
- **THEN** the command exits unsuccessfully and the target and inputs are unchanged

### Requirement: Export an offline reading copy

`doct export PATH --html -o NEW.html [--with-discussions]` SHALL render one local document into a new standalone, read-only HTML page. The page SHALL need no server or external resources and SHALL NOT execute markup or scripts supplied by the document or discussion. Without `--with-discussions` export SHALL NOT load or embed the review. Neither mode SHALL modify the source, initialize a review or replace an existing file.

#### Scenario: Send only the reading copy

- **GIVEN** the sidecar contains a distinctive private message and a quote removed from the source
- **WHEN** the author exports without `--with-discussions`
- **THEN** neither string nor any review metadata is present in the exported file
- **AND** an unreadable review does not prevent a document-only export

#### Scenario: Read and navigate the discussion offline

- **GIVEN** a review with attached, ambiguous and detached threads, including a resolved thread and a proposal
- **WHEN** a recipient opens the opt-in export offline on a narrow screen
- **THEN** they can filter by status or placement, visit threads and read quotes, authors, full messages, assignments and proposals with decisions
- **AND** they can jump to headings and navigate between a highlighted passage and its thread with the keyboard or pointer without a server
- **AND** unplaced threads remain accessible without guessed highlights

#### Scenario: Open hostile content

- **WHEN** a recipient opens an export containing untrusted HTML input, a remote resource reference and a reply containing closing tags and script text
- **THEN** no supplied code executes, no remote resource is fetched and the reply is readable as text

#### Scenario: Export before reviewing

- **WHEN** an author exports with `--with-discussions` and no sidecar exists
- **THEN** the page has no threads and the source directory gains no sidecar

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

### Requirement: Export only current, readable discussion

An opt-in standalone HTML export SHALL show current messages as passive Markdown with edit attribution and time, withdrawn slots and visible threads only. Keep deliberately unmarked threads accessible without painting their highlights. Exclude private history, deleted threads, ownership proofs, recovery controls, credentials, preferences, read state and drafts everywhere including embedded data. Treat edited text as untrusted.

#### Scenario: Inspect the entire reading copy

- **GIVEN** distinctive private text only in withdrawn, superseded, hidden and purged content, and markup in a current edit
- **WHEN** a reviewer exports with discussions and inspects the HTML and offline view
- **THEN** no private string occurs anywhere, the current edit shows passive formatting with its edit metadata and a suppressed mark does not return
- **AND** separately visible source, quotes, proposals and surviving replies remain readable

#### Scenario: Read a formatted reply offline

- **WHEN** the exported reply contains emphasis, code, supplied HTML, links and remote images
- **THEN** the reader sees emphasis and code and literal HTML text without executable markup, active message links or image requests

### Requirement: Preserve review requests without manufacturing decisions

Git merge SHALL preserve valid request and response annotations by message identity, retain the required review version and reject conflicting outcomes or rewrites of immutable evidence. Sharing with discussion SHALL retain current review relationships without reintroducing stripped recovery data or granting access to the original session.

#### Scenario: Extend an older review on two branches

- **GIVEN** an older common review, one branch adding a request and its response and another adding an ordinary reply
- **WHEN** the driver reconciles the branches in either order
- **THEN** the valid version 3 result preserves the original document ID, the request before its response, the outcome and the independent reply exactly once
- **AND** merging a shared response present on both branches does not duplicate it

#### Scenario: Refuse competing answers

- **GIVEN** a base request and two branches each adding a different response to it, even if both report completion
- **WHEN** either side is chosen as the merge destination
- **THEN** the driver reports a conflict without replacing any input or selecting a winner by timestamp
- **AND** rewriting the recipient, reviewed revision, request reference or outcome of an existing message also fails, even if both branches agree on the rewrite

#### Scenario: Share only current evidence

- **GIVEN** a review with a visible request and answer, superseded text, withdrawn messages and a hidden thread
- **WHEN** a reviewer packs it with discussions and another unpacks and inspects it
- **THEN** visible identities, revision and outcome survive, but no retained body, undo payload, access credential or private notification history travels with it
- **AND** the recipient cannot append a second answer to an already answered request or revive stripped text by merging an otherwise compatible earlier copy

#### Scenario: Recognize evidence in a reading copy

- **WHEN** a reviewer exports a standalone HTML copy with discussions including a request, agent answer and proposed replacement
- **THEN** the visible question, outcome and agent attribution remain distinguishable in passive content without live actions, private history or credentials
- **AND** exporting without discussions omits that data
