# conversational-reviews Specification

## Purpose

Let reviewers privately compose comments, replies and a cover note in the browser or terminal, send them together and finish separately. Recover interrupted rounds without duplicate submissions. Let hosts follow each round through the CLI or MCP, preserving the reviewed targets and visible message order while respecting current access.

## Requirements

### Requirement: Distinguish a presentation from an ordinary review

The browser and `doct tui URL` SHALL offer **Send review** and **Finish review** only for a live presentation. Show its title, presenter, editable reviewer name and submission state. Queue new inline comments and replies by default while submissions are open. Clearly distinguish independent actions that take effect immediately. A display name on open loopback is attribution, not authentication.

#### Scenario: Discover the active presentation

- **WHEN** either client fetches `GET /api/document` from a presentation URL
- **THEN** alongside `document_id`, `revision` and `instance` the snapshot includes `presentation` with `review_id`, `title`, presenter `author`, `finished` and the latest `cursor` (zero before any delivery)
- **AND** it exposes no absolute local path; ordinary sessions omit `presentation` and do not accept `POST /api/review`

#### Scenario: Review a document presented by someone else

- **WHEN** Jo opens Ada's presentation in either client, comments on a selection and chooses Reply on an existing discussion
- **THEN** the client identifies Ada as presenter and Jo as reviewer and adds both contributions to Jo's unsent review, not to the discussion
- **AND** an independent permitted reply through `POST /api/threads`, CLI or MCP still appears immediately without sending that queue or signaling feedback

#### Scenario: Continue an ordinary review

- **WHEN** a reviewer comments or replies in a local path TUI, ordinary `serve` session or workspace, even on a document with previous submissions
- **THEN** the contribution posts immediately under the existing permissions, without batch controls, a submission ID or a finish step
- **AND** ordinary draft recovery, CLI and MCP discussion operations, protected logins and agent grants retain their existing behavior; none produces a submission or finish

### Requirement: Compose and inspect private feedback in both clients

Each presentation client SHALL keep unsent work in memory by default, scoped to the reviewer, presentation `review_id`, sidecar `document_id` and live `instance`. Only explicit encrypted local recovery for that draft may persist it. Provide keyboard-accessible composition, review, editing, removal, reselection, send and finish, with discoverable actions, visible focus and explicit unsent state. Explain the lifetime of unsent work and warn before voluntary loss where the client can intervene.

#### Scenario: Reconsider a batch before sending

- **WHEN** a reviewer uses the keyboard in either client to queue three passage comments and a reply among them, edit the second comment and the reply, remove the first comment and add a cover note
- **THEN** the unsent count reflects the two remaining comments and one reply and the reviewer can inspect their exact occurrences or target thread and context, bodies, combined order, note and attribution before sending
- **AND** backing out of the preview publishes nothing and leaves the work editable; typing shortcuts in a text field does not send or finish

#### Scenario: Keep drafts out of other clients

- **GIVEN** a second browser tab and a terminal connected to the same review, even under the same display name
- **WHEN** one client types, queues and revises feedback without sending
- **THEN** no draft, selection, note or typing signal is transmitted to the server or appears in another client, the source, sidecar, shared copy, CLI, MCP or events
- **AND** by default nothing is saved, and ordinary comment checkpoints never contain or recover that queue, even when the reviewer enables encrypted presentation recovery

#### Scenario: Navigate and refresh while composing

- **WHEN** the reviewer visits a different section, changes focus, resizes, receives another client's reply or reconnects to the same unchanged binding
- **THEN** the pending text, cover note, queued order and exact targets survive the live refresh without publication or automatic retry
- **AND** each client distinguishes an in-memory queue from a saved draft that can survive reload or exit

#### Scenario: Change reviewer or replace the live session

- **WHEN** a reviewer attempts to switch names with unsent work, or a restart, replacement review or change of login takes over the same address
- **THEN** a voluntary switch cannot silently discard or reattribute drafts, and the new context cannot display, recover, transmit or clear work on the old reviewer's behalf
- **AND** a delayed success or refresh from the old context cannot affect the new one, even if the source, names and thread IDs match; a resumed presentation requires deliberate recovery under the original reviewer and review identities

### Requirement: Publish one explicit batch atomically

**Send review** SHALL publish at least one new comment, reply or cover note. Require nonblank message bodies and a nonblank note when supplied. Only an answer comment may omit its `body` on submission; store a nonblank summary in that case. Check authority, actual binding, open state, reviewed bytes and every target under the cooperating write lock. Publish all new threads, appended messages and one delivery record in one atomic sidecar replacement, never by a series of independent posts.

#### Scenario: Inspect the disclosure and submit the displayed batch

- **WHEN** a reviewer previews a batch with or without a cover note
- **THEN** before sending, the client explains that any included note becomes permanent shared submission history, not a withdrawable thread message
- **AND** choosing Send review submits one JSON object to `POST /api/review` containing the displayed `review_id`, `document_id`, `instance` and `revision`, a stable client-generated `submission_id`, reviewer `author`, optional cover `note`, ordered new `comments` and ordered `replies` as applicable
- **AND** each comment specifies an exact byte `start` and `quote`, plus `target` for an artifact or `answer` for a design question, never both; `body` is required except on an answer; each reply specifies only `index`, `thread_id`, `guard` and `body`; `finish` is absent or false
- **AND** the public API and terminal use `application/json`; the browser sends the same object sealed for the original listener in an `application/octet-stream` envelope, with no plaintext fallback
- **AND** both forms require the same host, origin, JSON validation, publication checks and receipt semantics

#### Scenario: Replace the listener after browser preflight

- **GIVEN** the browser pinned the presentation's `submission_key` and identity from its first trusted snapshot and the original listener's successful preflight response is held
- **WHEN** another listener takes the same address before the response is released and the browser attempts the first send or a deliberate retry
- **THEN** even if the replacement receives the POST, its body reveals no readable submission ID, reviewer, note, quote, target, answer, guard or message body
- **AND** the browser does not follow redirects, switch keys, send plaintext or automatically retry; a deliberate retry for that listener reuses the exact sealed bytes
- **AND** a listener unable to open the envelope returns 409 without publication, plaintext, a receipt or proof that a previous attempt failed; the browser preserves the uncertain batch for inspection

#### Scenario: Send two comments together

- **WHEN** the reviewer previews two comments on repeated or overlapping text and chooses Send review once
- **THEN** readers see either neither contribution or both distinct open anchored threads, each with its own attributed opening message, plus one submission referencing them in preview order
- **AND** the JSON receipt contains `review_id`, `document_id`, `instance`, `revision`, `submission_id`, `cursor`, `finish: false` and `thread_ids` in that order of comments, with no `reply_ids`
- **AND** the client clears only the work confirmed by the matching receipt and can compose another batch with a fresh ID
- **AND** no source bytes, assignments, requests, approvals, decisions or unrelated threads change

#### Scenario: Interleave follow-ups with new questions

- **GIVEN** a preview in the order reply to T, passage comment, second reply to T, artifact comment, reply to U, with a cover note
- **WHEN** the reviewer sends it once from either client
- **THEN** `comments` holds the two new questions in order; `replies` uses zero-based indices 0, 2 and 4 in the combined preview, with comments filling the remaining positions in order
- **AND** all replies use the inspected whole-thread guards from before the batch, including the same guard for both replies to T; both append to T in preview order as distinct ordinary messages, even with identical bodies
- **AND** one cursor covers both new threads, the three attributed replies and the shared note; the receipt adds `reply_ids` containing the three new message IDs in reply order and `thread_ids` identifies only the two new threads
- **AND** no reply changes the selection, status, assignment, decision or permissions of its thread, signals another delivery or modifies source

#### Scenario: Ask only a follow-up

- **WHEN** the reviewer submits one reply at explicit index 0 without a note or `comments`
- **THEN** one `review.submitted` delivery identifies the new message in the existing thread, with `thread_ids: []`, one `reply_ids` entry and `finish: false` in the receipt
- **AND** the thread need not have been opened by this reviewer or in this presentation

#### Scenario: Send only a cover note

- **WHEN** the reviewer submits a nonblank note with no comments or replies after seeing the sharing disclosure
- **THEN** even with both lists omitted, one submission contains the note, the receipt has `thread_ids: []` and no `reply_ids`, and no thread or finish is fabricated
- **AND** a blank review or any included comment or reply with an explicitly blank body fails without publication, even alongside a valid note

#### Scenario: Refuse a single bad target

- **GIVEN** one valid comment and a second with an absent or invalid start, empty quote, split UTF-8 encoding or quote not matching at that exact start
- **WHEN** the batch is submitted, even if the quote occurs elsewhere
- **THEN** no thread, message, note, cursor advance or receipt is committed and both clients can explain a rejected selection without losing the batch

#### Scenario: Refuse one stale reply without publishing the rest

- **GIVEN** an otherwise valid mixed batch, including a reply inspected on one visible, open thread
- **WHEN** that thread is missing, hidden, resolved, reattached or changed by a peer, the supplied guard no longer matches the peer-visible whole thread, or placement is ambiguous, detached or unverified with the listener's current grants
- **THEN** the send fails as a whole, even on identical Markdown and even if the same quote, author or image name is still present
- **AND** no new version, thread, message, note, delivery or receipt is committed; clients retain rejected work for inspection, not substitution of a new guard or a fallback to immediate reply
- **AND** a reply cannot target a thread created in the same batch; independent immediate discussion retains its own placement and access rules

#### Scenario: Bound the submitted input

- **WHEN** a caller sends more than 100 comments and replies combined, more than 1 MiB of JSON before sealing, a browser envelope larger than 1 MiB plus 93 bytes, a blank author or one over 4,096 UTF-8 bytes, or a `submission_id` outside 16–64 ASCII letters, digits, `-` or `_`
- **THEN** the server rejects the entire request without truncating text, identifiers or the batch
- **AND** valid boundary values including a `start` or `index` of zero are accepted when the other checks and overall storage limits pass

#### Scenario: Reject an ambiguous preview

- **WHEN** a reply lacks a nonblank thread ID or guard, includes an unknown field, omits `index` even at position zero, or specifies a null, noninteger, negative, repeated, decreasing or out-of-range index
- **THEN** strict decoding and validation reject the whole submission, not a reordered or partial batch; every index must be strictly less than the combined item count

#### Scenario: Require deliberate retargeting after a save

- **WHEN** the source changes after selection or during send, even outside the selected ranges or leaving the same words at the same offsets
- **THEN** a stale batch cannot publish, and the client preserves the text and identifies stale targets rather than searching, relocating or silently refreshing the revision
- **AND** the reviewer can explicitly reselect each stale passage, inspect each stale reply target again on the new revision or remove the item, check the note, inspect the revised batch and choose to send again

#### Scenario: Fail closed at the publication boundary

- **WHEN** an operation lacks a required identity, targets an ordinary session, crosses an origin boundary, loses access, encounters a substituted sidecar or instance, exceeds the size limit or races an interrupted acceptance
- **THEN** it cannot publish any part of the batch, overwrite recovery evidence or redirect the request to a different review
- **AND** clients distinguish HTTP 400 for malformed input, 409 for a stale precondition, ID conflict or finished review, 403 for denial, 404 for an unavailable target, 413 for an oversized request, 415 for unsupported media, 503 for temporary contention and 500 for a write failure, without exposing private paths or treating failure as confirmation

### Requirement: Finish a presentation deliberately

**Finish review** SHALL be a separate, cancellable confirmation in both clients, subject to the same identity, revision, permission and publication checks as sending. Submit `finish: true` to `POST /api/review` with its own submission ID and no note, comments or replies. Record exactly one terminal finish for this presentation. Never infer finish from a batch, ordinary action, timeout, tab closure, disconnect, process exit or inactivity.

#### Scenario: Finish without feedback

- **WHEN** the reviewer cancels Finish review and then explicitly confirms it on a presentation with no batches
- **THEN** cancellation changes nothing and confirmation produces only `review.finished` at cursor 1, not an empty `review.submitted`
- **AND** the receipt includes `finish: true` and `thread_ids: []` without `reply_ids`; a request combining finish with a note, new comment or reply fails without a write
- **AND** finishing neither approves a revision, resolves threads, decides proposals, archives the session nor deletes any history

#### Scenario: Protect outstanding drafts

- **WHEN** a reviewer invokes Finish review with unsent text, a queued item, a note or an uncertain send
- **THEN** the client does not implicitly publish, discard or count that work as sent and lets the reviewer return to inspect it before finishing
- **AND** if another client finishes first, a still-open client identifies the closed state and cannot send or silently lose its unsent work or convert it to immediate discussion

#### Scenario: Race a send against finish

- **WHEN** a new batch and a finish compete for the same presentation
- **THEN** either the whole batch precedes finish or it fails without publication; no new batch or second finish can follow finish, including after resume
- **AND** committed threads remain readable and ordinary permitted discussion can continue; a different presentation of the same file is not finished

### Requirement: Reconcile double actions and lost acknowledgements

Clients SHALL bind one submission ID to each intended send or finish before transmission. The service SHALL recognize the same ID and identical normalized request within the same review, including concurrent retries, and return the original delivery result without writing again. Recheck current access and binding before acknowledging a replay. Reject reuse for different intent. Clients SHALL NOT automatically repeat an uncertain mutation.

#### Scenario: Lose the response to a committed operation

- **WHEN** a reviewer double-activates Send review or Finish review, or the connection drops after publication but before confirmation
- **THEN** at most one operation commits, and on uncertainty the client retains the frozen work and ID, offers inspection and permits a deliberate retry of the same request without inventing a new ID
- **AND** an authorized exact replay returns the same submission ID, revision, cursor, finish flag and ordered thread and reply IDs even after a changed guard, later batch, finish, source edit, changed grants or purge, without another event, thread, message or resurrection of withdrawn content

#### Scenario: Retry an operation that never committed

- **WHEN** a request never reached publication and the reviewer retries it with the original ID
- **THEN** it succeeds once only if the original preconditions still hold; otherwise the client reports the conflict without assuming the earlier attempt succeeded
- **AND** only a checked `submission_rejected` response ruling out publication under lock releases uncertain work for editing; a status code, refresh, delivery notification, changed cursor, finish state or inability to confirm an earlier receipt does not

#### Scenario: Reject an operation ID collision

- **WHEN** a caller reuses a committed ID with a changed author, operation kind, reviewed revision, note, comment or reply body, order, target, guard or combined index
- **THEN** the request conflicts rather than acknowledging or replacing the original, even if both requests would otherwise be valid
- **AND** a missing, stale or unauthorized binding cannot obtain a receipt by supplying a known ID

#### Scenario: Verify the entire receipt

- **GIVEN** the client recorded the last known presentation cursor before the first transmission of this operation
- **WHEN** the browser or terminal receives a success response, including after recovery
- **THEN** confirmation requires a valid bounded JSON receipt matching the pending `review_id`, `document_id`, active `instance`, original `revision`, `submission_id` and explicit boolean `finish`, with a valid integer `cursor` strictly above that original floor, not necessarily above a later observed cursor
- **AND** `thread_ids` must be an array with one valid ID per new comment and `reply_ids` must be present only for submitted replies with one valid ID per reply; require distinct nonblank IDs within and across the arrays, different from the document ID
- **AND** a malformed, incomplete, mismatched or late result cannot clear or alter current work or authorize a fresh submission in place of the uncertain one

#### Scenario: Restore an uncertain operation for the same listener

- **GIVEN** the reviewer enabled encrypted recovery and chose Send review or confirmed Finish review
- **WHEN** the client cannot safely save the exact pending intent, original cursor floor and retry evidence before transmission, including a competing update
- **THEN** it reports the problem and does not transmit
- **WHEN** saving succeeded but the client stops before receiving confirmation and the reviewer deliberately unlocks that draft at the same trusted listener
- **THEN** the client restores uncertainty, checks the binding and current evidence and offers only an explicit identical retry for publication, even if the pending selections or guards are now stale
- **AND** the browser reuses the saved sealed bytes for that listener; the terminal preflights and submits on one connection per attempt, without redirects or a second dial

#### Scenario: Recover through a fresh listener

- **GIVEN** the original listener stopped after a send or finish with no confirmed outcome and the host resumes the same presentation and document
- **WHEN** the reviewer uses trusted new readiness, the same browser origin or terminal profile and the exact author, deliberately unlocks the draft and confirms the new binding
- **THEN** only the live `instance` in the request may change; retain the original submission ID, reviewed revision, ordered payload including guards, operation kind and cursor floor, and save the rebound pending operation before a deliberate retry
- **AND** the browser seals for the newly trusted key, not one offered by a replacement during refresh; the receipt must name the new instance and original delivery
- **AND** neither the address, a matching name or source, a changed key, nor a response from a previous binding can effect that transition

### Requirement: Preserve delivery history without copying discussion bodies

A committed submission or finish SHALL require at least v4, an artifact opener at least v5, a submitted reply at least v6 and a submitted design answer at least v8. Upgrade atomically, preserving document identity, discussion, attribution and history. Keep append-only `deliveries` with a consecutive `cursor` starting at 1 per presentation. Validate history before use and never downgrade it.

#### Scenario: Record the evidence for one delivery

- **WHEN** a submission or finish commits
- **THEN** the new record contains `review_id`, `submission_id`, `cursor`, `author`, reviewed `revision` and request `digest`, plus either `finish: true` or the applicable `note`, `items` and `replies`
- **AND** ordered `items` reference the new openers by `thread_id`, `message_id`, original byte `start`, `section_id` and `section_start`; ordered `replies` contain only the submitted `index`, existing `thread_id` and new `message_id`
- **AND** delivery uses the thread's preserved original quote and current visible messages, not duplicate bodies, quotes, headings, guards, invented reply anchors or saved response payloads

#### Scenario: Introduce and retain the new version only when needed

- **WHEN** a user presents, inspects, drafts or cancels on an existing v1, v2 or v3 review, then submits passage comments alone or finishes and later makes an ordinary change
- **THEN** only the committed delivery requires v4, the ordinary change preserves it and readers supporting at most v3 refuse it rather than silently rewriting history
- **AND** a gap or duplicate cursor, repeated submission ID within a review, record after finish, incompatible reference or delivery data under an older version fails closed without repair

#### Scenario: Upgrade on publication of a queued reply

- **WHEN** a reviewer posts an ordinary reply, saves a private draft, sends openers without design answers, sends only a note, finishes or tries a rejected mixed send on a pre-v6 review
- **THEN** none requires v6; requests without replies or design answers retain byte-compatible v4 and v5 digest input; all sends without replies omit reply fields from stored records and receipts
- **WHEN** the first queued reply commits without design answers on that pre-v6 review
- **THEN** the same write upgrades to v6, preserving earlier replay results, and readers supporting at most v5 refuse it without rewriting it; later changes and purge retain at least v6

#### Scenario: Validate a submitted reply across moderation

- **WHEN** a submitted message is corrected, withdrawn, restored, hidden with its thread or purged
- **THEN** validate its membership, ordinary non-agent origin without protected ownership, author and message identity against visible, saved or retired evidence as applicable, not the thread creator or the first message
- **AND** exact replay checks the originally submitted body against surviving evidence using the message's own creation time, even after recovery payloads are removed; inconsistent evidence cannot produce a receipt or a claim of nonpublication

#### Scenario: Reject impossible reply evidence

- **WHEN** stored reply references occur below v6, have missing, invalid or unordered combined indices, exceed the combined limit, point to the wrong thread, identify a request, response or suggestion, or reuse a submitted message anywhere in the document
- **THEN** reading, replay and mutation fail without repair, disclosure or a receipt; an old thread may recur but a submitted message cannot double as an opener or another reply
- **AND** a v6 review missing its reply delivery history, a finish carrying reply evidence or an invalid opener reference also fails closed

#### Scenario: Move or share a review

- **WHEN** a review with mixed submissions and subsequently hidden or purged discussions is promoted, migrated between supported stores or packed and unpacked with discussion
- **THEN** valid submission identities, ordering, permanent notes and management evidence survive without restoring purged payloads, copying private drafts or granting access to the presenting session
- **AND** the sharing copy still strips recovery content; packing without discussion includes no delivery history

#### Scenario: Merge compatible histories only

- **WHEN** two branches extend independent presentations of one document, or one delivery history is an unchanged prefix of the other
- **THEN** a compatible merge preserves each delivery once at its original cursor along with compatible discussion changes and redactions, including submitted replies on existing threads
- **AND** rewriting or dropping base records, changing reply indices or references, claiming a preexisting message as a new delivery or appending divergent records at the same presentation cursor conflicts without replacing inputs, renumbering records or selecting a winner by timestamp

#### Scenario: Preserve hub feedback on offline return

- **GIVEN** a hub accepts a queued reply while an offline reviewer adds an independent ordinary reply
- **WHEN** the copies reconcile compatible changes
- **THEN** both messages survive once but only the submitted one belongs to the hub delivery, with its original position and IDs
- **AND** a fabricated delivery of a base message or a new presentation delivery introduced by the offline working copy stops reconciliation without publication

#### Scenario: Bind the selection without duplicating it

- **WHEN** an artifact item is submitted alongside a text comment
- **THEN** only its delivery item adds `target_digest`, a SHA-256 digest binding the original structured target and reviewed revision, start and quote; no second copy of the target, quote or body is stored in the delivery
- **AND** the binding remains verifiable across edits, withdrawal and thread recovery; purge keeps non-content evidence without retaining the selection

#### Scenario: Reject a substituted delivery target

- **WHEN** a delivery omits a required `target_digest`, adds one to a text item, uses it below v5 or disagrees with the referenced visible or retained selection, even for another region of the same quoted image
- **THEN** inspection, replay and mutation fail without acknowledging a receipt, disclosing the mismatched target or rewriting history

### Requirement: Deliver current visible feedback with original targets

Each delivery event SHALL identify `event` (`review.submitted` or `review.finished`), `review_id`, `document_id`, `submission_id`, `cursor`, `author` and the reviewed `revision`. Include the optional `note`, ordered `comments` array (empty for finish or no visible openers) and `replies` only when submitted replies are visible. Recheck authorization and project current visibility on every read, including replay.

#### Scenario: Inspect a submitted comment

- **WHEN** a host receives a submission with visible opening messages
- **THEN** each entry in `comments` gives `thread_id`, `message_id`, current Markdown `body`, original zero-based UTF-8 byte `start`, exclusive `end`, exact `quote`, `section_id`, `section_start`, an optional `heading` preview when known and a `stale` indication

#### Scenario: Inspect a submitted reply

- **WHEN** a host receives a visible submitted reply
- **THEN** its entry in `replies` gives `index`, `thread_id`, `message_id`, current Markdown `body` and `stale`, without a repeated quote, selection or guard; inspect the identified thread for current context and the exact message, not necessarily its first or last
- **AND** a different source revision or a placement that cannot be verified with this reader's grants makes the reply stale, even if the listener verified a region earlier; a reply is not a new claim about a source range

#### Scenario: Share one visible order across consumers

- **GIVEN** a send in the order reply A, comment B, reply C, comment D, followed by withdrawal of A and hiding of B's thread
- **WHEN** a host replays through `doct feedback --json`, `resume --wait --json` or local bound MCP `feedback` with equivalent access and grants
- **THEN** all show the same submission, note if present, cursor and revision with only D in `comments` and C at `index: 0` in `replies`; each index is recomputed after filtering in the combined visible order, not copied from storage
- **AND** human-readable CLI output distinguishes the reply from the opener and prints C before D; live `present --wait` uses the same projection at emission time
- **AND** only a submission or finish wakes a feedback wait; neither reading nor an immediate agent answer creates a delivery or changes a consumer's position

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
- **THEN** replay retains the opener's reviewed revision, range, quote, section ID and section offset, never borrows a heading from another revision and reports `stale: true` for a revision or placement mismatch even if the same words are still attached
- **AND** the host can inspect the returned thread ID to distinguish current attached, ambiguous and detached states without substituting that location for the reviewed occurrence

#### Scenario: Replay after moderation

- **WHEN** the host polls from an earlier cursor after a correction, withdrawal, thread deletion, restoration or purge
- **THEN** only currently visible submitted messages appear, with the latest body for a correction, withdrawn messages and hidden threads omitted entirely and no other message substituted for a missing opener or reply
- **AND** a still-visible submitted reply survives withdrawal of its thread's opener; restoration returns only visible contributions to their relative order without a new delivery
- **AND** the submission boundary, ID, cursor and shared note remain even if `comments` is empty and `replies` absent; no recovery payload, retired content, request digest, ownership proof or credential appears in results, cursors, diagnostics or events

### Requirement: Wait or poll from a durable position

`doct feedback REVIEW_ID [--asset RELATIVE ...] [--after N] [--wait [--timeout D]] [--json]` SHALL be a read-only local query independent of the foreground server. Return all committed events after the nonnegative position (default zero) in cursor order. Keep one cursor per review, not per process, consumer, revision or document. Neither waiting nor reading acknowledges work for another consumer.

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

#### Scenario: Verify regions independently of the listener

- **WHEN** a host polls without a grant while the listener displays a granted image and later polls with `--asset img/plan.png` after it stops
- **THEN** only the second poll can verify a matching region; both return the same original selection and delivery identity
- **AND** `present --wait` and `resume --wait` use their own admitted image snapshots, not later changes to those files

### Requirement: Limit MCP feedback to an explicitly bound local presentation

`doct mcp PATH --as NAME [--role reader|commenter|editor] --review REVIEW_ID [--asset RELATIVE ...]` SHALL add only a read-only `feedback` poll to the launch role’s local tools. Bind the actual source and sidecar document identity to the presentation. Check the binding on launch and use. Expose only optional nonnegative integer `after`; return CLI polling JSON in the standard MCP text result. Apply the same limits to discovery and direct calls.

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

#### Scenario: Keep image authority at local launch

- **WHEN** a bound reader calls `feedback` on a submitted region with the same explicit launch grants as a CLI poll
- **THEN** the two results agree on the target and verification; supplying an image or path argument to the tool cannot add or switch grants
- **AND** without launch grants the region stays unverified and the tool never probes a filename from the submitted target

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

### Requirement: Send artifact and passage comments together

Each queued artifact comment SHALL add its structured `target` to the exact `start`, `quote` and `body` in `POST /api/review`. Keep the entire selection private until send, including in the sealed browser request. Check each target against the reviewed source and admitted image evidence under the same publication checks as text. Bind all selection fields and item order to the submission ID. No implicit conversion to text.

#### Scenario: Inspect and publish different targets on the same source

- **WHEN** a reviewer queues two regions of one image, an edge and a passage in either client
- **THEN** preview distinguishes each target in order even for equal quotes, and edits, removal and deliberate reselection affect only the chosen item
- **AND** sending creates one ordered submission with distinct thread IDs and immutable artifact selections; the text thread has no `target`
- **AND** no target metadata escapes the browser envelope to a replacement listener

#### Scenario: Refuse a mixed batch without guessing

- **WHEN** one item has an invalid rectangle, missing evidence, a stale image digest, an ambiguous key or a target inconsistent with the supplied exact range
- **THEN** no item, note, version upgrade, cursor or receipt commits, even if the range could accept a text comment
- **AND** both clients retain the rejected draft for inspection, explicit reselection or removal, never rebinding it automatically after a save

#### Scenario: Retry exactly the reviewed selection

- **WHEN** a reviewer loses confirmation and deliberately retries an identical committed artifact batch after the source changes
- **THEN** with the same valid binding it returns the original receipt once per request without creating new threads or recomputing submission identity from current placement
- **AND** changing only a member, image digest or rectangle, dropping the target or exchanging two targets under that ID conflicts even if all quotes, starts and bodies still agree

### Requirement: Distinguish submitted targets from current placement

Visible artifact feedback comments SHALL include the original `target` alongside the reviewed coordinates and section, and separate `current_revision` and `location` as in current thread inspection. Report `stale: true` for any revision or placement mismatch or unverified target. Apply current visibility on every stream, poll and replay. Never expose private recovery data, delivery digests or image payloads.

#### Scenario: Replay an edge after a layout change

- **WHEN** an author moves an edge to a different statement and section while preserving its semantic identity, then duplicates it and finally removes it
- **THEN** successive reads of the same event preserve the original revision, target, range, quote and section with no borrowed heading
- **AND** the comment stays stale while current placement changes from attached at the new range to ambiguous and detached with reasons and no guessed offsets

#### Scenario: Distinguish unchanged Markdown from unchanged pixels

- **WHEN** the image bytes differ from those reviewed or matching evidence is unavailable during replay
- **THEN** even on the same revision the original region remains identifiable but stale and unplaced with the appropriate reason
- **AND** replay with the original admitted bytes and matching source verifies it again without changing any submission or cursor

#### Scenario: Preserve boundaries without leaking hidden selections

- **WHEN** a host replays after correction, withdrawal, restoration, hiding or purge of submitted comments
- **THEN** a visible corrected opener retains its submitted target with its current body; withdrawal or hiding omits the entire item including target and current context, even with visible replies
- **AND** restoration returns only currently visible items in submission order; purge never revives a target, and the note and cursor survive even if all comments disappear

#### Scenario: Answer and review the next revision

- **WHEN** a host receives a browser submission by CLI, inspects the current typed thread and replies through authorized bound MCP
- **THEN** both clients see that reply in the same discussion without a new delivery or source write
- **AND** after a separately authorized revision the terminal reviewer can select the current element, send a second batch and finish; polling from the first cursor yields only the new submission and finish in order under the same review ID

### Requirement: Limit feedback verification to explicit image grants

`feedback` and local `mcp --review` SHALL accept repeated `--asset RELATIVE` only for a verified in-place file. Apply the same checked document root, immutable passive image snapshots and limits as `present`. Never inherit grants from another process, request, registration or archive. Without a matching grant report unverified placement rather than reading an image from a stored name.

#### Scenario: Reject a misdirected verification grant

- **WHEN** a host supplies grants for a managed presentation, a replaced binding or an unsafe or missing image
- **THEN** the poll or launch fails without returning partial feedback, opening an unrelated file or changing the review, registration or cursor
- **AND** running from another directory cannot redirect an otherwise valid grant

### Requirement: Recover one interrupted round across independent processes

The project SHALL exercise the supported continuation host, real listener, browser, interactive terminal, CLI and bound stdio MCP against one presentation. Check the durable delivery and visible discussion independently of client confirmations and host checkpoints. Losing one process SHALL NOT finish the review, force a new task or silently repeat a mutation.

#### Scenario: Lose the send receipt and the answer result separately

- **GIVEN** the host has answered a first browser question and the terminal reviewer has enabled encrypted recovery and composed a queued follow-up, new question and note
- **WHEN** the second round commits but its receipt is lost, the client stops, and the listener is independently stopped and resumed by review ID
- **THEN** explicit recovery and identical retry identify the one second submission, with the original note, message and thread IDs, not a second publication or an immediate fallback reply
- **WHEN** the continuation process separately stops after writing an answer but before recording the result and restarts from its private task state
- **THEN** check the exact answered message and result IDs, one answer per intended question, and continued processing of outstanding questions without another reviewer prompt or duplicate write
- **AND** both clients and independent CLI and MCP reads agree on the discussion, two submission boundaries and unchanged Markdown; only explicit finish adds the final cursor, and the host handles all prior work before that finish

#### Scenario: Recover finish without inferring a second outcome

- **WHEN** a client with encrypted recovery loses its finish receipt and reopens to a finished review
- **THEN** the durable finish closes new submissions but does not by itself identify who finished; a deliberate exact retry reconciles that pending operation, with one terminal event and no invented feedback
- **AND** another reviewer's intervening finish cannot be claimed as the pending operation's success

### Requirement: Send answers as opening comments

`POST /api/review` SHALL accept `answer` only on an opening comment in a presentation submission. Require the interactive-questions object `{question_id, digest, kind, value}` beside `start`, `quote` and optional `body`. Keep each answer inside the same private batch, transport protections, size limits, ordering, atomic write and receipt as other comments. Never infer an answer from text, a recommendation or an ordinary discussion operation.

#### Scenario: Answer without writing an explanation

- **WHEN** a reviewer sends only a valid answer with no `body`
- **THEN** it opens one attributed text discussion on the exact question block and commits one `review.submitted` delivery; the receipt has `finish: false`, one `thread_ids` entry and no `reply_ids`
- **AND** the service stores a deterministic Markdown body of the form `` Answer to `storage` (single): `"sqlite"` ``, substituting the question ID, kind and compact JSON value without a trailing newline
- **AND** encode the value as UTF-8 without optional whitespace, escaping only double quotes and backslashes in strings with a backslash and encoding backticks and `@` as `\u0060` and `\u0040` to prevent markup or mentions
- **AND** a supplied nonblank `body` is the exact explanation instead, without a generated prefix; an explicit empty, blank or null body fails

#### Scenario: Send a decision with other feedback

- **WHEN** the preview contains a storage answer with an explanation, a reply, a passage comment, an approval answer of `false`, an artifact comment and a cover note
- **THEN** `comments` and the receipt's `thread_ids` identify the storage answer, passage comment, approval answer and artifact comment in that order, the reply has combined `index: 1` and its message ID is the only `reply_ids` entry
- **AND** one cursor covers the entire batch; no answer payload or separate answer IDs appear in the receipt, and no answer data escapes the sealed browser request to a replacement listener
- **AND** a later submission may answer the same question again, even under the same display name; it opens a distinct discussion without replacing the earlier answer or deciding which prevails

#### Scenario: Reject alternate publication paths

- **WHEN** a caller supplies `answer` on a reply, alongside `target`, in a finish, at the top level, through `POST /api/threads` or as an argument to a discussion tool
- **THEN** the request fails without publication; an ordinary comment quoting the same fence without an `answer` remains an ordinary comment
- **AND** even a positive approval answer neither answers a named review request nor assigns, resolves, accepts, applies, edits source, grants authority or triggers a command

### Requirement: Check every new answer against the reviewed Markdown

For a new send the listener SHALL validate the whole batch under the write lock against one pre-send view. Require the exact current revision and a complete question inventory from the actual Markdown, not a client-supplied definition. Match each answer to one eligible question by exact byte start, entire quote, ID, digest and kind. Validate its value against that definition. Allow at most one answer per question per submission. Never relocate, coerce, reorder or silently drop invalid answers.

#### Scenario: Refuse an invalid item among valid comments and replies

- **WHEN** the reviewer answers one question twice, selects a nested example or duplicate ID, supplies a partial range or incorrect digest, or answers a question missing from the inventory or on an incomplete or unsupported scan
- **THEN** the listener returns HTTP 400 for the new submission even when the bytes match a valid text selection; no version change, comment, reply, note, delivery, cursor advance or receipt commits
- **AND** a batch without answers can still discuss those bytes normally

#### Scenario: Preserve explicit negative and empty values

- **WHEN** a batch includes an approval of `false`, an allowed integer `0` and a reviewed checklist `[]`
- **THEN** each distinct value survives submission and readback with its original JSON type
- **AND** a missing, null, mistyped, out-of-range or noncanonical value, a repeated or unknown option, an incomplete ranking, duplicate or unknown field or malformed Unicode rejects the entire new submission, not just that item

#### Scenario: Reject a stale selection or reply

- **WHEN** the revision changes before publication, even outside the fence, or a queued reply's inspected guard or verified placement no longer holds
- **THEN** the listener returns HTTP 409 without writing even if the ID, answer options and quoted bytes still match
- **AND** supplying the new revision with an obsolete quote or question digest still fails the exact selection check

#### Scenario: Count answers within existing bounds

- **WHEN** an answer is the hundredth combined item and the JSON, sealed envelope and resulting sidecar fit their limits
- **THEN** the send can succeed; the answer counts once, including when the service supplies the body
- **AND** an extra item, an oversized request or a resulting sidecar over 16 MiB or 32,768 total array entries fails without truncation or partial publication; count nested answer arrays in current and recovery data too

### Requirement: Reconcile the original answer before considering a new send

The request digest SHALL include each answer's exact typed intent, position, selection and explanation, distinguishing omitted `body` from a supplied summary. Exclude the listener instance as before. Under lock, check authority, binding, request shape and stored history, then reconcile a committed submission ID before testing current questions, revision, guards or finish. Preserve the original operation on uncertainty.

#### Scenario: Lose the receipt and recover after moderation

- **GIVEN** an answer and a queued reply committed, the receipt was lost, the explanation was edited, the answer withdrawn and its recovery purged, the source changed and another reviewer finished
- **WHEN** the reviewer deliberately retries the frozen request, including after explicitly rebinding encrypted recovery to a trusted resumed listener
- **THEN** verify the original submitted message including the answer and original body or deterministic summary against surviving original fingerprints using the opener identity and creation time, not today's body, placement or questions
- **AND** return the same submission, reviewed revision, cursor, finish flag and ordered thread and reply IDs for the active instance without writing, delivering again or restoring any content

#### Scenario: Distinguish another intent from an uncertain result

- **WHEN** a caller reuses a committed ID with a different otherwise valid answer, omits the answer, changes the order, or supplies the exact summary in place of an omitted explanation
- **THEN** the intent conflicts even if the visible body would be identical
- **AND** a matching digest with inconsistent message, delivery or retired evidence yields neither a receipt nor `submission_rejected`; no diagnostic repeats answer content
- **AND** an uncommitted retry must still pass all original preconditions; only checked nonpublication under lock can release uncertain work for editing
