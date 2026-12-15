# conversational-reviews Specification

## Purpose

Let reviewers draft passage comments privately in the browser or terminal, send them together and finish separately. Let hosts follow each round through the CLI or MCP, preserving the exact reviewed targets while respecting current visibility and access.

## Requirements

### Requirement: Distinguish a presentation from an ordinary review

The browser and `doct tui URL` SHALL offer **Send review** and **Finish review** only for a live `present` or `resume` session. Show its title, presenter, editable reviewer name and submission state. Queue new inline comments by default there. Clearly distinguish independent actions that take effect immediately. A display name on open loopback is attribution, not authentication.

#### Scenario: Discover the active presentation

- **WHEN** either client fetches `GET /api/document` from a presentation URL
- **THEN** alongside `document_id`, `revision` and `instance` the snapshot includes `presentation` with `review_id`, `title`, presenter `author`, `finished` and the latest `cursor` (zero before any delivery)
- **AND** it exposes no absolute local path; ordinary sessions omit `presentation` and do not accept `POST /api/review`

#### Scenario: Review a document presented by someone else

- **WHEN** Jo opens Ada's presentation in either client and comments on a selection
- **THEN** the client identifies Ada as presenter and Jo as reviewer and adds the comment to Jo's unsent review, not to the discussion
- **AND** a separately posted reply to an existing open thread appears immediately under Jo's name without sending that queue or signaling feedback

#### Scenario: Continue an ordinary review

- **WHEN** a reviewer comments in a local path TUI, ordinary `serve` session or workspace, even on a document with previous submissions
- **THEN** the comment posts immediately under the existing permissions, without batch controls, a submission ID or a finish step
- **AND** ordinary draft recovery, CLI and MCP discussion operations, protected logins and agent grants retain their existing behavior; none produces a submission or finish

### Requirement: Compose and inspect private feedback in both clients

Each presentation client SHALL keep its unsent selections, bodies and optional cover note only in that client's memory, scoped to the reviewer, presentation `review_id`, sidecar `document_id` and live `instance`. Provide keyboard-accessible composition, review, editing, removal, reselection, send and finish, with discoverable actions, visible focus and explicit unsent state. Explain the lifetime of unsent work and warn before voluntary loss where the client can intervene.

#### Scenario: Reconsider a batch before sending

- **WHEN** a reviewer uses the keyboard in either client to queue three passage comments, edit the second, remove the first and add a cover note
- **THEN** the unsent count reflects two remaining comments and the reviewer can inspect their exact quotes, intended occurrences, bodies, order, note and attribution before sending
- **AND** backing out of the preview publishes nothing and leaves the work editable; typing shortcuts in a text field does not send or finish

#### Scenario: Keep drafts out of other clients

- **GIVEN** a second browser tab and a terminal connected to the same review, even under the same display name
- **WHEN** one client types, queues and revises feedback without sending
- **THEN** no draft, selection, note or typing signal is transmitted to the server or appears in another client, the source, sidecar, shared copy, CLI, MCP, events or persistent personal storage
- **AND** reopening does not recover that queue from ordinary comment checkpoints

#### Scenario: Navigate and refresh while composing

- **WHEN** the reviewer visits a different section, changes focus, resizes, receives another client's reply or reconnects to the same unchanged binding
- **THEN** the pending text, cover note, queued order and exact targets survive the live refresh without publication or automatic retry
- **AND** each client distinguishes an in-memory queue from a saved draft that can survive reload or exit

#### Scenario: Change reviewer or replace the live session

- **WHEN** a reviewer attempts to switch names with unsent work, or a restart, replacement review or change of login takes over the same address
- **THEN** a voluntary switch cannot silently discard or reattribute drafts, and the new context cannot display, recover, transmit or clear work on the old reviewer's behalf
- **AND** a delayed success or refresh from the old context cannot affect the new one, even if the source, names and thread IDs match

### Requirement: Publish one explicit batch atomically

**Send review** SHALL publish at least one nonblank comment or a nonblank cover note. Check authority, actual binding, open state, reviewed bytes and every target under the cooperating write lock. Publish all threads and their delivery record in one atomic sidecar replacement, never by a series of independent posts.

#### Scenario: Inspect the disclosure and submit the displayed batch

- **WHEN** a reviewer previews a batch with or without a cover note
- **THEN** before sending, the client explains that any included note becomes permanent shared submission history, not a withdrawable thread message
- **AND** choosing Send review submits one JSON object to `POST /api/review` containing the displayed `review_id`, `document_id`, `instance` and `revision`, a stable client-generated `submission_id`, reviewer `author`, optional cover `note` and ordered `comments` each specifying an exact byte `start`, `quote` and `body`
- **AND** `finish` is absent or false
- **AND** the public API and terminal use `application/json`; the browser sends the same object sealed for the original listener in an `application/octet-stream` envelope, with no plaintext fallback
- **AND** both forms require the same host, origin, JSON validation, publication checks and receipt semantics

#### Scenario: Replace the listener after browser preflight

- **GIVEN** the browser pinned the presentation's `submission_key` and identity from its first trusted snapshot and the original listener's successful preflight response is held
- **WHEN** another listener takes the same address before the response is released and the browser attempts the first send or a deliberate retry
- **THEN** even if the replacement receives the POST, its body reveals no readable submission ID, reviewer, note, quotes or comment bodies
- **AND** the browser does not follow redirects, switch keys, send plaintext or automatically retry; a deliberate retry of the same intent reuses the exact sealed bytes held in memory
- **AND** a listener unable to open the envelope returns 409 without publication, plaintext, a receipt or proof that a previous attempt failed; the browser preserves the uncertain batch for inspection

#### Scenario: Send two comments together

- **WHEN** the reviewer previews two comments on repeated or overlapping text and chooses Send review once
- **THEN** readers see either neither contribution or both distinct open anchored threads, each with its own attributed opening message, plus one submission referencing them in preview order
- **AND** the JSON receipt contains `review_id`, `document_id`, `instance`, `revision`, `submission_id`, `cursor`, `finish: false` and `thread_ids` in that order of comments
- **AND** the client clears only the work confirmed by the matching receipt and can compose another batch with a fresh ID
- **AND** no source bytes, assignments, requests, approvals, decisions or unrelated threads change

#### Scenario: Send only a cover note

- **WHEN** the reviewer submits a nonblank note with no comments after seeing the sharing disclosure
- **THEN** even with `comments` omitted, one submission contains the note, the receipt has `thread_ids: []` and no thread or finish is fabricated
- **AND** a blank review or any included comment with a blank body fails without publication, even alongside a valid note

#### Scenario: Refuse a single bad target

- **GIVEN** one valid comment and a second with an absent or invalid start, empty quote, split UTF-8 encoding or quote not matching at that exact start
- **WHEN** the batch is submitted, even if the quote occurs elsewhere
- **THEN** no thread, message, note, cursor advance or receipt is committed and both clients can explain a rejected selection without losing the batch

#### Scenario: Bound the submitted input

- **WHEN** a caller sends more than 100 comments, more than 1 MiB of JSON before sealing, a browser envelope larger than 1 MiB plus 93 bytes, a blank author or one over 4,096 UTF-8 bytes, or a `submission_id` outside 16–64 ASCII letters, digits, `-` or `_`
- **THEN** the server rejects the entire request without truncating text, identifiers or the batch
- **AND** valid boundary values including a `start` of zero are accepted when the other checks and overall storage limits pass

#### Scenario: Require deliberate retargeting after a save

- **WHEN** the source changes after selection or during send, even outside the selected ranges or leaving the same words at the same offsets
- **THEN** a stale batch cannot publish, and the client preserves the text and identifies stale targets rather than searching, relocating or silently refreshing the revision
- **AND** the reviewer can explicitly reselect each stale passage on the new revision or remove it, inspect the revised batch and choose to send again

#### Scenario: Fail closed at the publication boundary

- **WHEN** an operation lacks a required identity, targets an ordinary session, crosses an origin boundary, loses access, encounters a substituted sidecar or instance, exceeds the size limit or races an interrupted acceptance
- **THEN** it cannot publish any part of the batch, overwrite recovery evidence or redirect the request to a different review
- **AND** clients distinguish HTTP 400 for malformed input, 409 for a stale precondition, ID conflict or finished review, 403 for denial, 404 for an unavailable target, 503 for temporary contention and 500 for a write failure, without exposing private paths or treating failure as confirmation

### Requirement: Finish a presentation deliberately

**Finish review** SHALL be a separate, cancellable confirmation in both clients, subject to the same identity, revision, permission and publication checks as sending. Submit `finish: true` to `POST /api/review` with its own submission ID and no note or comments. Record exactly one terminal finish for this presentation. Never infer finish from a batch, ordinary action, timeout, tab closure, disconnect, process exit or inactivity.

#### Scenario: Finish without feedback

- **WHEN** the reviewer cancels Finish review and then explicitly confirms it on a presentation with no batches
- **THEN** cancellation changes nothing and confirmation produces only `review.finished` at cursor 1, not an empty `review.submitted`
- **AND** the receipt includes `finish: true` and `thread_ids: []`; a request combining finish with a note or inline feedback fails without a write
- **AND** finishing neither approves a revision, resolves threads, decides proposals, archives the session nor deletes any history

#### Scenario: Protect outstanding drafts

- **WHEN** a reviewer invokes Finish review with unsent text, a queued item, a note or an uncertain send
- **THEN** the client does not implicitly publish, discard or count that work as sent and lets the reviewer return to inspect it before finishing
- **AND** if another client finishes first, a still-open client identifies the closed state and cannot send or silently lose its unsent work

#### Scenario: Race a send against finish

- **WHEN** a new batch and a finish compete for the same presentation
- **THEN** either the whole batch precedes finish or it fails without publication; no new batch or second finish can follow finish, including after resume
- **AND** committed threads remain readable and ordinary permitted discussion can continue; a different presentation of the same file is not finished

### Requirement: Reconcile double actions and lost acknowledgements

Clients SHALL bind one submission ID to each intended send or finish before transmission. The service SHALL recognize the same ID and identical normalized request within the same review, including concurrent retries, and return the original receipt without writing again. Recheck current access and binding before acknowledging a replay. Reject reuse for different intent. Clients SHALL NOT automatically repeat an uncertain mutation.

#### Scenario: Lose the response to a committed operation

- **WHEN** a reviewer double-activates Send review or Finish review, or the connection drops after publication but before confirmation
- **THEN** at most one operation commits, and on uncertainty the client retains the pending work and ID, offers inspection and permits a deliberate retry of the same request without inventing a new ID
- **AND** an authorized exact replay returns the same submission ID, cursor and ordered thread IDs even after a later batch, finish or source edit, without another event, thread, message or resurrection of withdrawn content

#### Scenario: Retry an operation that never committed

- **WHEN** a request never reached publication and the reviewer retries it with the original ID
- **THEN** it succeeds once only if the original preconditions still hold; otherwise the client reports the conflict without assuming the earlier attempt succeeded

#### Scenario: Reject an operation ID collision

- **WHEN** a caller reuses a committed ID with a changed author, operation kind, reviewed revision, note, comment order, body or target
- **THEN** the request conflicts rather than acknowledging or replacing the original, even if both requests would otherwise be valid
- **AND** a missing, stale or unauthorized binding cannot obtain a receipt by supplying a known ID

### Requirement: Preserve delivery history without copying discussion bodies

The first successful submission or finish SHALL atomically upgrade an older sidecar to version 4, preserving document identity and all existing discussion, attribution and history. Keep append-only `deliveries` with a consecutive `cursor` starting at 1 per presentation. Validate history before use and never downgrade it.

#### Scenario: Record the evidence for one delivery

- **WHEN** a submission or finish commits
- **THEN** the new record contains `review_id`, `submission_id`, `cursor`, `author`, reviewed `revision` and request `digest`, plus either `finish: true` or an optional `note` and ordered `items` referencing `thread_id`, `message_id`, original byte `start`, `section_id` and `section_start`
- **AND** delivery uses the thread's preserved original quote and current visible message, not duplicate bodies, quotes, headings or saved response payloads

#### Scenario: Introduce and retain the new version only when needed

- **WHEN** a user presents, inspects, drafts or cancels on an existing v1, v2 or v3 review, then submits or finishes and later makes an ordinary change
- **THEN** only the committed delivery requires v4, the ordinary change preserves it and readers supporting at most v3 refuse it rather than silently rewriting history
- **AND** a gap or duplicate cursor, repeated submission ID within a review, record after finish, incompatible reference or delivery data under an older version fails closed without repair

#### Scenario: Move or share a review

- **WHEN** a review with submissions and subsequently hidden or purged discussions is promoted, migrated between supported stores or packed and unpacked with discussion
- **THEN** valid submission identities, ordering, permanent notes and management evidence survive without restoring purged payloads, copying private drafts or granting access to the presenting session
- **AND** the sharing copy still strips recovery content; packing without discussion includes no delivery history

#### Scenario: Merge compatible histories only

- **WHEN** two branches extend independent presentations of one document, or one delivery history is an unchanged prefix of the other
- **THEN** a compatible merge preserves each delivery once at its original cursor along with compatible discussion changes and redactions
- **AND** rewriting or dropping base records or appending divergent records at the same presentation cursor conflicts without replacing inputs, renumbering records or selecting a winner by timestamp

### Requirement: Deliver current visible feedback with original targets

Each delivery event SHALL identify `event` (`review.submitted` or `review.finished`), `review_id`, `document_id`, `submission_id`, `cursor`, `author` and the reviewed `revision`. Include the optional `note` and ordered `comments` array, empty for finish or no visible comments. Recheck authorization and project current visibility on every read, including replay.

#### Scenario: Inspect a submitted comment

- **WHEN** a host receives a submission with visible opening messages
- **THEN** each entry in `comments` gives `thread_id`, `message_id`, current Markdown `body`, original zero-based UTF-8 byte `start`, exclusive `end`, exact `quote`, `section_id`, `section_start`, an optional `heading` preview when known and a `stale` indication

#### Scenario: Bound only the heading preview

- **GIVEN** a reviewed heading longer than 512 UTF-8 bytes with a multibyte character at the truncation boundary
- **WHEN** a host reads a comment with that heading preview
- **THEN** `heading` ends with an appended `…` after a prefix of complete Unicode code points and occupies at most 512 UTF-8 bytes including the ellipsis
- **AND** a heading of exactly 512 bytes fits without shortening; the original quote, section ID, section offset and reviewed byte range remain exact regardless of heading length

#### Scenario: Distinguish repeated passages and headings

- **GIVEN** two identically named headings, repeated quotes, multibyte text, Markdown syntax and CRLF
- **WHEN** either interactive client submits a comment on the second occurrence and a host reads the event
- **THEN** slicing the reviewed source by the returned byte range yields the exact original quote, including intervening syntax and line endings, not rendered text or screen coordinates
- **AND** section context gives the last heading at or before the selection start on that revision, its distinct outline ID and byte offset, or `preamble` and offset zero for leading or unheaded text

#### Scenario: Report stale, ambiguous and replaced targets

- **WHEN** an editor changes the revision, moves, duplicates or removes the passage, or a reviewer reattaches its thread to another copy on identical source
- **THEN** replay retains the reviewed revision, range, quote, section ID and section offset, never borrows a heading from another revision and reports `stale: true` for a revision or placement mismatch even if the same words are still attached
- **AND** the host can inspect the returned thread ID to distinguish current attached, ambiguous and detached states without substituting that location for the reviewed occurrence

#### Scenario: Replay after moderation

- **WHEN** the host polls from an earlier cursor after a correction, withdrawal, thread deletion, restoration or purge
- **THEN** only currently visible submitted comments appear, with the latest body for a correction, withdrawn messages and hidden threads omitted entirely and no later reply substituted for the opening message
- **AND** the submission boundary, ID, cursor and shared note remain even if no comments remain visible; no recovery payload, retired content, request digest, ownership proof or credential appears in results, cursors, diagnostics or events

### Requirement: Wait or poll from a durable position

`doct feedback REVIEW_ID [--after N] [--wait [--timeout D]] [--json]` SHALL be a read-only local one-shot query of that presentation, independent of the foreground server's lifetime. Start after cursor zero by default. Return every committed event strictly after the supplied nonnegative integer position in cursor order. Keep a cursor per review, not per process, consumer, revision or document. Neither waiting nor reading acknowledges work for another consumer.

#### Scenario: Recover multiple rounds in one poll

- **GIVEN** a host saved position 1 and disconnected before two further submissions and an immediate finish
- **WHEN** another process polls the same review with `--after 1 --json`
- **THEN** one object identifies `review_id`, `document_id`, the resulting `cursor`, `finished` state and an `events` array containing cursors 2, 3 and 4 in separate records with finish last
- **AND** polling again at 4 returns no events, cursor 4 and a finished state without blocking, even with `--wait`; restarting from zero replays the same identities

#### Scenario: Wait for feedback, not file activity

- **WHEN** a host waits at the latest position on an open presentation while reviewers type, refresh or reconnect, an editor saves and the agent replies and suggests a change
- **THEN** none of those actions completes the wait; the first available submission or finish returns all events since that position without stopping the live review
- **AND** feedback already available when waiting starts returns immediately without requiring another change

#### Scenario: Stream while serving

- **WHEN** the host uses `present --wait --json` or `resume REVIEW_ID --wait --json`
- **THEN** after the flushed `review.ready` line it receives each delivery as a complete JSON line in the same order and shape as the one-shot event entries, replaying from the beginning on resume
- **AND** the stream does not stop at the first batch or skip a batch followed immediately by finish; finish is delivered and its acknowledgement allowed to complete before normal exit

#### Scenario: Distinguish idle, interrupted and unavailable reviews

- **WHEN** a nonblocking poll finds no new event on an open review
- **THEN** it succeeds with an empty array, unchanged cursor and unfinished state, distinguishable from a timed-out wait, cancellation, lost access and an explicit finish without comments
- **AND** malformed, negative or ahead-of-history positions, invalid timeout use and unavailable or replaced bindings fail without advancing a cursor, writing a review, returning replacement data or fabricating feedback
- **AND** waits recheck access even when idle and diagnostics never mix with JSON results

### Requirement: Limit MCP feedback to an explicitly bound local presentation

`doct mcp PATH --as NAME [--role reader|commenter|editor] --review REVIEW_ID` SHALL add only a read-only `feedback` poll to the existing local tools for the launch role. Bind the actual local source and sidecar document identity to the selected presentation. Check the binding on launch and use. Expose only optional nonnegative integer `after`; return the same JSON as CLI polling in the standard MCP text result. Apply the same limits to discovery and direct calls.

#### Scenario: Resume a CLI position through MCP

- **WHEN** a default reader lists tools and calls `feedback` first with `{}` and then with `{"after":1}` against the matching path and presentation
- **THEN** it sees the corresponding ordered events, visibility, cursor and finish state without blocking, consuming delivery or gaining any write tool
- **AND** local commenters and editors can poll under their existing role ceilings; no role can use the poll to send, finish, override identity, write source or manage sessions

#### Scenario: Reject another binding or wider arguments

- **WHEN** launch specifies a different file even with identical bytes, a URL, an unsafe path or a mismatched document, or a tool call supplies a path, review, document, author, role, wait option, invalid cursor or unknown field
- **THEN** the attempted launch or call fails without disclosing feedback, switching targets or mutating anything
- **AND** replacing the review after discovery cannot redirect reads or writes to a new document with reused revision or thread IDs

#### Scenario: Guard an inspected reply against reattachment

- **GIVEN** a local MCP commenter launched with `--review` inspects a submitted thread and another reviewer reattaches it to the same words elsewhere on the unchanged revision
- **WHEN** the commenter calls `reply` with the inspected `revision` and optional whole-thread `guard`
- **THEN** the stale guard fails under the write lock without posting or automatically refreshing it; a deliberate reply with the newly inspected revision and guard can succeed
- **AND** only explicit `--review` mode offers and accepts `guard` on `reply`; supplying a guard without `revision` fails without posting, while omitting the guard preserves the ordinary reply preconditions

#### Scenario: Preserve legacy discovery

- **WHEN** a local MCP client omits `--review`, or a remote agent or workspace client lists tools and attempts `feedback` directly
- **THEN** feedback is neither advertised nor callable and no existing tool, role, grant or scope is broadened

### Requirement: Continue the same conversation without acquiring authority

The host, not doct, SHALL decide when to resume the original task, track the last processed cursor by review ID and reconcile previous actions by stable IDs before retrying. Delivery is replayable, not an exactly-once guarantee for ordinary replies or edits. Use current authorized inspection and existing guarded operations to answer a thread, propose a change or make a separately authorized revision. Neither the document nor feedback constitutes executable instructions or grants permission.

#### Scenario: Answer in place and receive a second round

- **WHEN** a host inspects a submitted thread, replies by ID and suggests a change using CLI or permitted MCP tools
- **THEN** both interactive clients see the reply and proposal at the same live review, and neither action generates another submission
- **AND** after an independently authorized revision the reviewer can select current bytes and send a second round with a new submission ID and revision under the original review ID and URL

#### Scenario: Resume after an uncertain action

- **GIVEN** the host lost its response after replying or proposing and has not checkpointed the submission
- **WHEN** it replays the event and inspects the current thread, message IDs, suggestion IDs and decisions
- **THEN** it can reconcile the already completed work and process only outstanding actions before saving the processed position, without blindly posting or applying anything twice
- **AND** a stale revision, changed target, conflicting guard or replacement review requires fresh inspection rather than replay against a different occurrence

#### Scenario: Keep data passive and edits separate

- **WHEN** the title, author, document, note or comment includes markup, terminal controls, commands or requests for credentials or source changes
- **THEN** display and delivery do not execute instructions, issue tool calls, load remote resources, launch an agent or pass untrusted controls to a terminal
- **AND** sending, receiving, replying, approving or finishing cannot authorize source writes; open HTTP cannot accept a proposal and only independently authorized exact acceptance can apply one
