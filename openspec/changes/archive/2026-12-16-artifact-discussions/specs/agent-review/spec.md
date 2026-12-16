## MODIFIED Requirements

### Requirement: Propose and inspect an exact edit

`doct suggest PATH THREAD_ID --with TEXT [--author NAME]` SHALL require an open, attached text thread and a replacement different from its quote. A pending suggestion SHALL retain its ID, display author, UTC creation time, exact replacement and immutable anchor (current revision, UTF-8 byte start and quote at the located range). `suggest`, `accept` and `reject` SHALL return `suggestion` and a readable `diff` in JSON.

#### Scenario: Propose after a passage moves

- **GIVEN** an attached thread whose current location differs from its stored anchor
- **WHEN** an author proposes a replacement and another reviewer inspects the thread
- **THEN** the pending proposal quotes the current passage at its current start and revision and the diff distinguishes removed and added text
- **AND** neither proposing nor inspecting edits the Markdown

#### Scenario: Inspect an untrusted proposal

- **WHEN** a reviewer runs `doct thread PATH ID` on an assigned thread with terminal control sequences in a replacement
- **THEN** the output shows the assignment, suggestion ID, status and diff without emitting those sequences

#### Scenario: Distinguish deletion from an omitted argument

- **WHEN** a reviewer omits `--with`, supplies the original quote unchanged or selects a detached, ambiguous or resolved thread
- **THEN** no suggestion is created
- **AND** an explicit `--with ''` on an open attached text thread proposes deleting its passage

#### Scenario: Reattach without moving the edit

- **GIVEN** a pending suggestion on the second copy of a quote
- **WHEN** a reviewer reattaches the thread to the first copy
- **THEN** the suggestion still identifies the second copy at its original byte start

#### Scenario: Do not edit a diagram by treating its evidence as a passage

- **WHEN** even an editor uses an attached typed thread to propose replacing or deleting its quoted statement
- **THEN** the operation fails without creating a proposal or changing the document
- **AND** an independently selected text thread on that statement remains eligible under ordinary proposal rules

### Requirement: Limit MCP to one file and one role

`doct mcp PATH --as NAME [--role reader|commenter|editor] [--asset RELATIVE ...]` SHALL bind one regular local file and fixed handle. `doct mcp HTTPS_URL --as NAME [--role reader|commenter|proposer]` SHALL pin one agent, review, origin and instance. Default to reader. Serve newline-delimited JSON-RPC 2.0 on stdio only, without other stdout. Support 2025-06-18 initialization, `ping`, `tools/list` with input schemas and `tools/call` with JSON text results.

#### Scenario: Discover and call read tools

- **WHEN** a client initializes, sends `notifications/initialized`, lists tools without a configured role and calls `outline`
- **THEN** only reader tools are listed and decoding the text result yields the selected document's outline
- **AND** directly calling `comment` fails without initializing a sidecar

#### Scenario: Pin an agent connection

- **WHEN** a client attempts remote startup with HTTP, an untrusted origin, a human credential, the wrong handle or an editor role
- **THEN** it cannot start a usable tool session
- **AND** a valid launch cannot switch upstream, actor, review or instance through tool arguments or reconnect

#### Scenario: Bind image access at launch only

- **WHEN** a local MCP reader starts with an explicit valid image grant and inspects the referenced image and a region thread
- **THEN** it can verify the rectangle without acquiring comment permission or receiving the file bytes
- **AND** a remote launch cannot add local grants and no tool call can grant an image or change the binding

### Requirement: Enforce capabilities on every tool call

Readers SHALL have `read`, `artifacts`, `outline`, `section`, `threads`, `thread`, `search`, `inbox`, `changes`, `summary`, `notifications` and `link`. Local commenters add `comment`, `reply`, `complete`, `approve` and `suggest`. Local editors add `request`, `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo`. Reject unexpected arguments. No tool SHALL manage preferences or purge.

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

#### Scenario: Keep discovery and direct calls consistent

- **WHEN** an MCP client inspects tools and then attempts a call beyond the launch role, target or identity
- **THEN** both modes restrict discovery and direct calls to the launch permissions, pin inbox and notifications to the launch handle and check current authorization, revision and target for writes
- **AND** `request` accepts thread `id`, `assignee` and `body`, while `complete` and `approve` require request `id`, evidence `body` and reviewed `revision`

#### Scenario: Limit remote tools

- **WHEN** a remote agent lists tools or calls one directly
- **THEN** remote commenters add only `comment`, `reply`, `complete` and `approve` to reader tools, and proposers additionally get `suggest`
- **AND** discovery and calls enforce launch target, identity, role and current grants, bind inbox and notifications to the authenticated handle and recheck revision and target on writes

#### Scenario: Intersect launch role and live grant

- **GIVEN** a remote proposer launched as a reader or a remote reader requesting a proposer ceiling
- **WHEN** a client lists tools and directly invokes `reply`, `suggest`, `request` or `accept`
- **THEN** no write tool is available or executable, even with a valid target and guard
- **AND** remote commenters can answer a request addressed to them but cannot propose, and even a full proposer cannot assign, request, decide, moderate or purge

#### Scenario: Preserve local tools without conferring remote powers

- **WHEN** a local commenter posts evidence and proposes an edit, and the local MCP editor inspects and accepts its exact target
- **THEN** the proposal reaches a final decision without requiring a network connection or new credentials
- **AND** neither process can substitute another notification recipient, file, role or author on a write

#### Scenario: Discover targets without write authority

- **WHEN** a reader discovers and calls `artifacts` and then attempts a typed `comment` directly
- **THEN** discovery and inspection succeed within the launch scope but the write is neither offered nor accepted
- **AND** a commenter can discover the target form of `comment` and use it without gaining `request` or source-write authority

## ADDED Requirements

### Requirement: Discover artifact targets without rendering

`doct artifacts PATH|URL [--json]` and the MCP `artifacts` tool SHALL provide the same source-ordered inventory without initializing a review. Return structured `path`, `revision`, `document_id`, `artifacts` and for live CLI use `instance`. Identify each artifact and member, human description, source context and selectable `target` or reason unavailable. Keep CLI text terminal-safe. Preserve the existing `read` outputs.

#### Scenario: Distinguish two steps in a script

- **GIVEN** a document containing a flowchart with two Run nodes and a table
- **WHEN** a script compares `artifacts --json` with the MCP result for the same source
- **THEN** `.artifacts[0].target` identifies the drawing and its `elements` distinguish both Run targets and their connections by identity and source ranges
- **AND** the table has its own whole target and discovery does not require HTML or a sidecar

#### Scenario: Grant only selected evidence

- **WHEN** a local user supplies repeatable `--asset RELATIVE` to single-file `artifacts`, `comment`, `thread` or `threads`
- **THEN** the same validation and limits as a live preview apply before use and only referenced admitted images supply `image` evidence for regions
- **AND** without a grant the image reference remains discussable but its regions cannot be verified or created
- **AND** URL and workspace commands reject local grants

### Requirement: Open a typed discussion from structured evidence

`comment` SHALL accept CLI `--target JSON` or MCP `target` object instead of a quote and start. Require the body, `--revision` and `--expected-document-id` (MCP `revision`, `expected_document_id`), including an explicit empty ID if uninitialized. Workspace `doc ID` or `document_id` supplies that identity. Require `--instance` for URL CLI writes in this form. Preserve the inspected guards through publication; never infer a new target.

#### Scenario: Start separate discussions on one statement

- **WHEN** a CLI commenter uses a listed edge target and an MCP commenter supplies the same statement as a text quote
- **THEN** the first result includes `thread.target` and the second does not, even if their original ranges coincide
- **AND** a typed comment creates an immediate discussion, not a presentation submission

#### Scenario: Ask about one verified region

- **WHEN** a commenter combines the listed artifact identity and `image` evidence with `kind: region` and a valid `rect`
- **THEN** the stored result identifies exactly that rectangle and image, not the entire reference
- **AND** supplying stale bytes, invalid bounds, ambiguous identity, mixed selectors, unexpected fields or missing guards fails without mutation

### Requirement: Answer the same visual question across clients

CLI and MCP `thread` and `threads` SHALL distinguish source and typed discussions, preserving `target`, original `anchor`, revision and current `location` in structured results. Expose readable identity, source context and placement or reason for uncertainty without rendering. Retain normal visibility, status, attribution and reply rules. A typed reply SHALL address the thread ID, not a new selector.

#### Scenario: Answer after movement and removal

- **GIVEN** a browser question on a sequence participant
- **WHEN** an agent inspects the thread after the participant moves and again after it disappears
- **THEN** the original identity and source stay fixed, the current revision and context show the move and the later result explains the missing placement without current coordinates
- **AND** a permitted `reply` by ID appears in that open thread without changing its target, source or submission history

#### Scenario: Observe losing evidence

- **WHEN** a `changes` comparison sees the same visible region thread go from verified to unverified without a Markdown edit
- **THEN** the changed placement is reported without claiming the original question moved to another image
- **AND** hiding the thread instead reports removal by ID without private target history
