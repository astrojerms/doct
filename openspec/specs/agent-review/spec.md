# agent-review Specification

## Purpose

Let people and agents find work by assignment or mention, read the relevant Markdown sections and follow changes to one local review. Let reviewers inspect a proposed edit and apply it only to the exact source that was reviewed. Limit each MCP client to the document, identity and permissions chosen at launch.

## Requirements

### Requirement: Work locally with explicit revision guards

`outline`, `section`, `changes`, `watch`, `assign`, `unassign`, `inbox`, `suggest`, `accept`, `reject` and `mcp` SHALL require one local path, not a URL. One-shot commands SHALL support `--json`. Writes SHALL support `--revision REV` to guard Markdown, serialize with local writers and retain unrelated review data. Invalid arguments, unknown IDs, corrupt reviews and stale guards SHALL prevent mutations. Reads SHALL NOT initialize reviews.

#### Scenario: Do not turn a URL into editing authority

- **WHEN** a caller supplies a live session URL to `suggest`, `accept` or `mcp`
- **THEN** the command fails without changing the session or starting a server

#### Scenario: Detect a stale assignment

- **GIVEN** a reviewer read a thread and the Markdown then changed
- **WHEN** the reviewer uses `assign` with the old `--revision`
- **THEN** the command exits nonzero with a diagnostic on stderr, empty stdout and the assignment unchanged

### Requirement: Propose and inspect an exact edit

`doct suggest PATH THREAD_ID --with TEXT [--author NAME]` SHALL require an open, attached thread and a replacement different from its quote. A pending suggestion SHALL retain its ID, display author, UTC creation time, exact replacement and immutable anchor (current revision, UTF-8 byte start and quote at the located range). `suggest`, `accept` and `reject` SHALL return `suggestion` and a readable `diff` in JSON.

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
- **AND** an explicit `--with ''` on an open attached thread proposes deleting its passage

#### Scenario: Reattach without moving the edit

- **GIVEN** a pending suggestion on the second copy of a quote
- **WHEN** a reviewer reattaches the thread to the first copy
- **THEN** the suggestion still identifies the second copy at its original byte start

### Requirement: Decide a suggestion without rebasing it

`doct accept PATH SUGGESTION_ID` SHALL require a pending proposal matching its saved revision, byte range and quote even without `--revision`. It SHALL replace only those bytes and record `accepted`. `doct reject PATH SUGGESTION_ID` SHALL mark a pending proposal `rejected` without editing Markdown, even if stale. Both decisions SHALL be final and preserve proposal history, thread identity, status, original quote and messages.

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

### Requirement: Publish a local acceptance safely

Acceptance SHALL load the latest review under the cooperating directory lock, verify the regular non-symlink Markdown and recheck it before publication. It SHALL preserve ordinary file permissions and use atomic replacement for each file. An interrupted publication SHALL NOT allow unrelated review writes to overwrite the pending decision. Recovery SHALL require evidence of the interrupted acceptance and verification of the affected files, not just matching replacement text.

#### Scenario: Competing decisions

- **WHEN** cooperating reviewers race to accept and reject one pending proposal
- **THEN** only one decision succeeds and the source changes only if acceptance wins

#### Scenario: Refuse an unsafe destination

- **WHEN** an acceptance targets a symlink, special file or a document changed before the final source check
- **THEN** doct refuses to publish the replacement

#### Scenario: Resume after publishing only the source

- **GIVEN** Markdown was replaced but the sidecar decision was interrupted
- **WHEN** a reviewer retries the same acceptance with verified recovery evidence and no intervening edits
- **THEN** doct finishes recording the decision without applying the edit twice
- **AND** conflicting or corrupt recovery state is not silently overwritten

### Requirement: Route open discussions to handles

`doct assign PATH THREAD_ID --to NAME` SHALL set one assignee and `doct unassign PATH THREAD_ID` SHALL clear it, returning `thread` in JSON. `doct inbox PATH --as NAME` SHALL return `threads` in creation order, once per open thread assigned to or mentioning that handle in a message. Handles SHALL match `[A-Za-z0-9_][A-Za-z0-9_.-]*` in full, case-sensitively. Mentions SHALL require a distinct `@handle`, not an email address or prefix.

#### Scenario: Match assignment or mention once

- **GIVEN** an open thread assigned to `sam` with two replies mentioning `@sam`, and another open thread mentioning `@sam,` with no assignee
- **WHEN** a caller requests the inbox for `sam`
- **THEN** both threads appear once, in creation order
- **AND** clearing the first assignment leaves the mentions effective

#### Scenario: Avoid unrelated names

- **WHEN** a message contains `user@sam`, `@Sam`, `@sam.ops` and `@sam2` and the thread is not assigned to `sam`
- **THEN** that message does not place the thread in the `sam` inbox

#### Scenario: Resume an assigned task

- **WHEN** a reviewer assigns a thread, resolves it and later reopens it
- **THEN** the thread disappears from the assignee's inbox while resolved and returns on reopening

### Requirement: Read sections by source boundaries

`doct outline PATH --json` SHALL return `path`, `revision` and source-ordered `sections` with deterministic `id`, `heading`, `level`, zero-based byte `start` and exclusive `end`. Headings SHALL include ATX and setext forms but exclude fenced code. `doct section PATH ID` SHALL return exact source from the heading line to the next equal or higher rank (exclusive) or EOF. Its JSON SHALL contain `path`, `revision`, `id` and `markdown`.

#### Scenario: Distinguish duplicate headings

- **GIVEN** two headings with identical text, a subordinate heading under the second and a fenced example containing a heading marker
- **WHEN** a reader requests the outline twice on the same source
- **THEN** the two real occurrences have distinct, repeatable IDs and the fenced example adds no entry
- **AND** reading the second ID includes its subtree but neither the first occurrence nor a following sibling

#### Scenario: Preserve source formatting

- **WHEN** a user requests a setext section with UTF-8 text, CRLF and a missing final newline
- **THEN** plain output equals the source byte slice, including the heading underline, without an added newline

### Requirement: Compare document and discussion snapshots

`doct changes PATH [--since CURSOR] --json` SHALL report `path`, `revision`, `document_id`, opaque `cursor`, non-overlapping `sections` with `markdown` and `threads` with their location states. It SHALL return a snapshot by default. With a cursor it SHALL report only new or changed records, removed IDs in `removed_sections` and `removed_threads`, and any reordering of surviving IDs. It SHALL compare without a stored log and reject malformed cursors.

#### Scenario: Cover the whole snapshot once

- **WHEN** a client requests a snapshot with leading text and nested headings
- **THEN** a `preamble` record covers the leading text and each subsequent record stops at the next heading of any level or EOF
- **AND** concatenating the records' `markdown` in order reproduces the original bytes

#### Scenario: Fetch only a changed child

- **GIVEN** a cursor for a document with a preamble, parent section and two child sections
- **WHEN** an editor changes text only in the final child and a caller passes the cursor to another process
- **THEN** only the changed child's source is returned and the cursor advances
- **AND** using the new cursor immediately returns no changed or removed entries

#### Scenario: Follow a review without a Markdown edit

- **GIVEN** a cursor for two discussions
- **WHEN** one thread gains a suggestion, an assignment and a reply and is resolved
- **THEN** the next delta contains the updated resolved thread, not the untouched discussion, with a changed cursor despite an unchanged Markdown revision

#### Scenario: Detect removals and unheaded text

- **WHEN** a document with headings is replaced by plain text and a thread is removed from the review
- **THEN** the delta identifies the removed section and thread IDs and returns the unheaded source as `preamble`

### Requirement: Stream resumable changes

`doct watch PATH [--since CURSOR] --json` SHALL emit one complete change object per line, using the same cursors as `changes`. It SHALL emit the initial snapshot without a cursor, catch up from a supplied cursor and suppress unchanged observations. It SHALL support cancellation and report failures rather than silently restart from an unrelated baseline.

#### Scenario: Resume after a disconnect

- **GIVEN** a client saved the last processed cursor and stopped watching
- **WHEN** the discussion and source both change before the client starts another watch with that cursor
- **THEN** the client receives the differences from its saved snapshot without needing a further write
- **AND** restarting with the latest cursor waits for a change instead of replaying the snapshot

### Requirement: Limit MCP to one file and one role

`doct mcp PATH --as NAME [--role reader|commenter|editor]` SHALL serve MCP over newline-delimited JSON-RPC 2.0 on stdio, with no network listener or non-protocol stdout. It SHALL require a valid fixed handle and a regular local document. It SHALL support the 2025-06-18 initialization exchange, `ping`, `tools/list` with input schemas and `tools/call` with JSON text results.

#### Scenario: Discover and call read tools

- **WHEN** a client initializes, sends `notifications/initialized`, lists tools without a configured role and calls `outline`
- **THEN** only reader tools are listed and decoding the text result yields the selected document's outline
- **AND** directly calling `comment` fails without initializing a sidecar

### Requirement: Enforce capabilities on every tool call

The default reader SHALL have `read`, `outline`, `section`, `threads`, `thread`, `inbox` and `changes`. A commenter SHALL additionally have `comment`, `reply` and `suggest`. An editor SHALL additionally have `assign`, `unassign`, `resolve`, `reopen`, `accept` and `reject`. Each call SHALL enforce the role, reject unexpected arguments and use the launcher's path and identity. No role SHALL bypass revision checks.

#### Scenario: Bind the commenter's identity and target

- **GIVEN** a commenter launched as `sam` on one document
- **WHEN** it calls `comment` with a matching quote and body
- **THEN** the message is attributed to `sam` and the `inbox` tool uses the same handle
- **AND** a call supplying `author`, `path` or a different inbox identity, or attempting `accept`, fails without mutation

#### Scenario: Require explicit edit authority and inspect conflicts

- **WHEN** a commenter submits a proposal and an editor invokes `accept` after a human save
- **THEN** the tool reports the stale edit as an error, leaving the source intact and the proposal pending
