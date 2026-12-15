## MODIFIED Requirements

### Requirement: Work locally with explicit revision guards

`outline`, `section`, `changes`, `watch`, `assign`, `unassign`, `inbox`, `suggest`, `accept`, `reject`, `request`, `complete`, `approve`, `summary` and `notifications` SHALL take a path or session URL. Offer `--json` for one-shot commands. Reads never initialize. Serialize writes, preserve unrelated data, support `--revision REV` and reject bad arguments, unknown IDs, corrupt reviews and stale guards. Remote acceptance requires explicit `--revision` and thread `--guard`.

#### Scenario: Do not turn a URL into editing authority

- **WHEN** a caller tries to accept on open HTTP, supplies a protected URL without source-write authority or omits either required remote acceptance guard
- **THEN** the command fails without changing either file or disclosing credentials
- **AND** a permitted proposal can still be submitted without acquiring source-write authority

#### Scenario: Detect a stale assignment

- **GIVEN** a reviewer read a thread and the Markdown then changed
- **WHEN** the reviewer uses `assign` with the old `--revision`
- **THEN** the command exits nonzero with a diagnostic on stderr, empty stdout and the assignment unchanged

### Requirement: Decide a suggestion without rebasing it

`doct accept PATH SUGGESTION_ID` SHALL require a pending proposal matching its saved revision, byte range, quote and current attached thread range even without `--revision`. Replace only those bytes and record `accepted`. `doct reject PATH SUGGESTION_ID` SHALL mark a pending proposal `rejected` without source edits, even if stale. Across clients both decisions are final and preserve proposal history, thread identity, status, original quote and messages.

#### Scenario: Apply exactly once

- **GIVEN** two identical passages in a file with multibyte text, CRLF endings and no final newline
- **WHEN** an editor accepts a deletion proposed for the second occurrence
- **THEN** only the selected bytes disappear, all other bytes remain identical and inspection reports `accepted`
- **AND** another acceptance or rejection fails without changing either file

#### Scenario: Preserve a human edit elsewhere

- **GIVEN** an editor changed another section after the proposal and the original quote still matches at its saved position
- **WHEN** a caller accepts the suggestion, even with the new revision supplied explicitly
- **THEN** acceptance fails, the human edit survives and the proposal remains pending
- **AND** a reviewer can reject the stale proposal and a later attempt to accept it fails

#### Scenario: Check the passage as well as the revision

- **WHEN** a proposal has the current revision but its quote does not match the saved range
- **THEN** acceptance fails without searching for the quote elsewhere or changing either file

#### Scenario: Refuse a move without a source edit

- **GIVEN** an edit proposed for the second copy of a quote and a discussion reattached to the first copy on the same source revision
- **WHEN** a local CLI or MCP editor attempts acceptance by proposal ID, even without a guard
- **THEN** both copies survive unchanged, the original target remains pending and rejection remains possible
- **AND** a new proposal made after the move can still target the first occurrence explicitly

### Requirement: Limit MCP to one file and one role

`doct mcp PATH --as NAME [--role reader|commenter|editor]` SHALL bind one regular local file and fixed handle. `doct mcp HTTPS_URL --as NAME [--role reader|commenter|proposer]` SHALL pin one agent, review, origin and instance. Default to reader. Serve newline-delimited JSON-RPC 2.0 on stdio only, without other stdout. Support 2025-06-18 initialization, `ping`, `tools/list` with input schemas and `tools/call` with JSON text results.

#### Scenario: Discover and call read tools

- **WHEN** a client initializes, sends `notifications/initialized`, lists tools without a configured role and calls `outline`
- **THEN** only reader tools are listed and decoding the text result yields the selected document's outline
- **AND** directly calling `comment` fails without initializing a sidecar

#### Scenario: Pin an agent connection

- **WHEN** a client attempts remote startup with HTTP, an untrusted origin, a human credential, the wrong handle or an editor role
- **THEN** it cannot start a usable tool session
- **AND** a valid launch cannot switch upstream, actor, review or instance through tool arguments or reconnect

### Requirement: Enforce capabilities on every tool call

Readers SHALL have `read`, `outline`, `section`, `threads`, `thread`, `search`, `inbox`, `changes`, `summary`, `notifications` and `link`. Local commenters add `comment`, `reply`, `complete`, `approve` and `suggest`. Local editors add `request`, `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo`. Reject unexpected arguments. No tool SHALL manage preferences or purge.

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

## ADDED Requirements

### Requirement: Operate a provider-independent review

CLI SHALL offer `request TARGET THREAD_ID --to NAME --body QUESTION`, `complete TARGET REQUEST_ID --body EVIDENCE --revision REV`, `approve TARGET REQUEST_ID --body EVIDENCE --revision REV`, `summary TARGET` and `notifications TARGET --as NAME`. Return terminal-safe text or structured JSON. Offer equivalent MCP tools. Use authenticated attribution when protected. Preserve older command result shapes and revision semantics.

#### Scenario: Hand off across clients

- **WHEN** a CLI reviewer assigns and requests a review, a scoped MCP agent reads the relevant section, posts evidence and proposes a change and a human explicitly decides it
- **THEN** CLI and MCP inspection agree on the thread, request and response IDs, outcome, proposal decision and resulting source
- **AND** the flow needs no provider, command execution from text or access to a repository for the remote agent

#### Scenario: Observe current changes on a session

- **GIVEN** a client saved a comparison cursor before a review request and an answer
- **WHEN** it resumes CLI watch or calls changes against the same authorized session
- **THEN** the updated thread includes the typed messages once even without a source edit, and resuming at the new cursor yields no duplicate change
- **AND** remote section and outline results refer to the same source bytes without exposing server directories or credentials
