## MODIFIED Requirements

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

## ADDED Requirements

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
