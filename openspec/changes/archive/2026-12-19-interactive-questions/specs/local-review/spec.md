## MODIFIED Requirements

### Requirement: Keep a separate local review

Only acceptance, local save, confirmed restore or explicit sync SHALL edit source. `doct init PATH` or first highlight/comment SHALL create missing readable `PATH.doct.json` with stable opaque `document_id` and `threads` in creation order. Start at v1 and upgrade atomically only when a write first needs a later version, up to v8. Read v1–8 without migration. Never downgrade.

#### Scenario: Require each version only for its evidence

- **WHEN** a write first stores a given kind of evidence
- **THEN** history or verified ownership requires v2 or later, requests, responses or agent attribution v3 or later, deliveries v4 or later, artifact targets v5 or later, submitted replies v6 or later, address evidence or a recorded applied revision v7 or later, and submitted design answers v8

#### Scenario: Inspect before initializing

- **GIVEN** a document with no sidecar
- **WHEN** a caller runs `doct threads PATH --json`
- **THEN** `document_id` is the empty string and `threads` is an empty array
- **AND** no files are created

#### Scenario: Keep the review across invocations

- **WHEN** a reviewer comments on `plan.md` without initializing, edits the Markdown in another tool and runs `doct init plan.md`
- **THEN** `plan.md.doct.json` retains the same document ID and discussion
- **AND** doct makes no change to the edited source

#### Scenario: Extend an existing review

- **GIVEN** a version 1 review without assignments or suggestions
- **WHEN** a reviewer assigns one thread, proposes an edit and another reviewer replies locally
- **THEN** that thread retains its ID, assignment and proposal alongside the additional message
- **AND** absent `assignee` and `suggestions` fields stay omitted on other threads, unrelated writes preserve existing values and the file remains version 1

#### Scenario: Protect history from older clients

- **GIVEN** a valid version 1 sidecar
- **WHEN** a reviewer inspects it, then withdraws a reply or posts a verified protected message
- **THEN** inspection alone changes no bytes and the successful write preserves the review ID and upgrades to version 2
- **AND** a v0.5.1 review client fails closed rather than displaying retained text or writing over the new review
- **AND** merely changing the version number on a v1 review does not produce a valid v2 review

#### Scenario: Introduce review metadata only when needed

- **GIVEN** valid v1 and v2 discussions with assignments and pending suggestions
- **WHEN** a reader inspects the summary or notifications, a writer makes an ordinary local reply and then a reviewer posts an explicit request
- **THEN** inspection writes nothing, the ordinary reply preserves each version and only the request upgrades each review to v3 with its identity, content, proposals and existing history intact
- **AND** clients supporting at most v2 refuse the new sidecar rather than ignoring metadata or overwriting it

#### Scenario: Preserve agent attribution without upgrading ordinary human activity

- **WHEN** an authorized remote agent makes its first text comment, reply or suggestion on a v1 or v2 review
- **THEN** the stored message or suggestion identifies the agent with `agent: true` in v3, and a later ordinary write preserves the marker and version
- **AND** a human using the same display label locally does not acquire that marker or authority

#### Scenario: Upgrade only when publishing an artifact discussion

- **GIVEN** valid v1 through v4 reviews of illustrated Markdown
- **WHEN** reviewers list targets, inspect threads, queue or cancel comments or attempt an invalid selection
- **THEN** each sidecar stays byte-identical; ordinary text activity still needs only its previous minimum version
- **AND** the first committed artifact comment, immediate or submitted without replies or design answers, writes v5 while preserving IDs, thread order, history, ownership, assignments, proposals and prior deliveries

#### Scenario: Keep older clients from erasing artifact evidence

- **WHEN** a reviewer starts a new review with an artifact comment and later withdraws, hides and purges that discussion
- **THEN** the first write creates v5 and subsequent writes retain v5 even without a visible artifact thread
- **AND** doct v0.12.0 refuses review access without rewriting the file; the Markdown remains readable independently

#### Scenario: Edit without changing the review format

- **WHEN** the owner checkpoints, edits, saves and restores Markdown beside a valid review
- **THEN** the review remains byte-identical, including its ID, version, thread history, proposal decisions and any deliveries
- **AND** no markers or review metadata enter the Markdown

#### Scenario: Reconcile an ordinary review

- **WHEN** two reviewers synchronize Markdown corrections and replies on a v1 review
- **THEN** each source remains plain Markdown and each adjacent review still uses v1 with the original document ID
- **AND** neither file needs sync metadata for ordinary local review

#### Scenario: Upgrade only on the first round evidence

- **GIVEN** valid v1 through v6 reviews with pending suggestions and legacy accepted decisions
- **WHEN** reviewers inspect, compare, mark a private pass, reply, reject a proposal or attempt an invalid address
- **THEN** each sidecar keeps its version and bytes except for the ordinary changes requested
- **WHEN** the first address commits or an acceptance records its applied revision
- **THEN** that write upgrades to v7, preserving IDs, order, history, ownership, deliveries, decisions and artifact targets; readers supporting at most v6 refuse the review without rewriting it and later changes and purge retain at least v7
- **AND** neither a private pass nor a comparison adds data to the sidecar

### Requirement: Validate annotated discussion messages

Requests and responses SHALL be immutable discussion messages with additional structured metadata in version 3. Validate the complete relationship, including retained messages where present, before publishing or using a review. Preserve message IDs, original authors, creation order, current-only projection, target guards and the existing whole-thread history, undo and purge boundaries.

#### Scenario: Reject impossible relationships

- **WHEN** a review contains typed or agent metadata under an older version, malformed targets, combined request and response fields, unknown outcomes, a missing or later request, a response in another thread or from the wrong handle, individual edit or withdrawal history for a request, response or address, or two responses to one request
- **THEN** review inspection and writes fail without repairing, truncating or replacing the file
- **AND** independent source reading remains possible

#### Scenario: Preserve evidence through moderation

- **WHEN** a moderator or the original author tries to correct or withdraw a request or response by ID with a valid guard
- **THEN** individual actions are unavailable and direct calls fail, while ordinary neighboring messages remain manageable
- **AND** hiding and restoring the whole eligible thread preserves both messages and their identities; purging it removes the retained question, quote and evidence without leaking them through derived views

### Requirement: Validate address evidence and applied results

Address metadata and `applied_revision` SHALL require v7 or later. An address SHALL be immutable typed evidence naming an earlier comment, ordinary reply or request in its own thread, with a valid digest, revision and at most one link. `applied_revision` SHALL occur only on accepted suggestions. Validate visible, saved and retired records within existing limits before using or publishing a review.

#### Scenario: Accept only well-formed evidence

- **WHEN** doct validates an address message
- **THEN** it requires a nonblank body without request or response fields, a valid `feedback_digest` and SHA-256 `revision`, and either no link, a `suggestion_id` of a suggestion in the same thread, or both `start` and `end` with `0 <= start <= end`, never both link kinds
- **AND** an `applied_revision` must be a SHA-256 revision on an `accepted` suggestion

#### Scenario: Reject forged or ambiguous evidence

- **WHEN** a review contains address or applied evidence below v7, an address targeting itself, a later message, a response, another address or a message in another thread, a missing digest, a suggestion from another thread, a single or reversed range endpoint, combined link kinds, or an applied revision on a pending or rejected suggestion
- **THEN** review reads and writes fail without repairing, truncating or replacing the file, and the Markdown remains independently readable

#### Scenario: Moderate around immutable evidence

- **WHEN** a moderator corrects or withdraws the addressed message and then tries to correct or withdraw the address by ID
- **THEN** the addressed message changes normally and its evidence becomes stale or unavailable, while individual actions on the address are unavailable and direct calls fail
- **AND** hiding and restoring the whole thread preserves the address and decisions; purging it removes evidence bodies and retained content while keeping message identities, decision status and applied revisions needed for finality and merge

#### Scenario: Address an artifact discussion without editing it

- **WHEN** a contributor addresses a comment on a diagram discussion in a v5 review
- **THEN** the review upgrades to v7, the address is valid without a range or suggestion and the discussion still cannot carry a text request or proposal
- **AND** the original target remains unchanged and no image grant is implied

## ADDED Requirements

### Requirement: Keep the submitted answer on its opening message

A design answer SHALL require v8. Store `answer` on the opening message of its submitted text thread. Bind it to the original question and delivery item across reattachment, moderation and purge. Preserve existing discussion, ownership, history, guards, decisions and delivery identities across upgrade.

#### Scenario: Upgrade only on the first committed answer

- **GIVEN** reviews in v1 through v7, including prior artifact submissions, queued replies, address evidence and applied revisions where supported
- **WHEN** a reviewer discovers questions, saves a private draft, cancels or tries an invalid batch
- **THEN** none upgrades the review; operations without answers still require only their previous minimum versions
- **WHEN** the first answer commits alone or in a mixed batch
- **THEN** the same replacement writes v8; a v0.20.0 reader refuses review access and writes without changing the file, and the Markdown stays independently readable
- **AND** later actions and purge retain v8; answer-free records and requests keep their prior encodings and digest inputs, and earlier deliveries still replay with their original results

#### Scenario: Bind each answer to its own delivery item

- **WHEN** an answer commits
- **THEN** the delivery retains the reviewed revision and original start, the thread retains the exact fence in `original_quote` and the opening message and thread share the reviewer and creation time
- **AND** its delivery item adds `answer_digest`, never `target_digest`: `sha256:` plus 64 lowercase hexadecimal digits of SHA-256 binding the reviewed revision, start, exact quote and typed answer to this opener
- **AND** delivery history does not duplicate the answer, explanation, summary, definition or quote
- **AND** validation binds the thread and message IDs to that digest and the original delivery slot, including review, submission, request digest, cursor, item position, revision and byte start; replacing an opener or swapping bindings fails even after the answer payload has been purged
- **AND** edits to the body do not change the binding, and no receipt, visible thread, event or diagnostic exposes `answer_digest`

#### Scenario: Reject inconsistent history before use

- **WHEN** answer data occurs below v8, a v8 file lacks answer delivery evidence, or an answer lacks exactly one matching attributed opener and delivery item, or the opener has agent attribution or protected ownership
- **THEN** review reads, replay and writes fail without repair, disclosure or receipt; a reply, artifact, request, response, address or withdrawn slot cannot carry `answer`
- **AND** reject missing, misplaced or inconsistent `answer_digest`, duplicate answers to a question within a submission, conflicting prior values, substituted references and malformed visible, saved, prior or retired evidence, even if hidden from ordinary readers

#### Scenario: Validate the original rather than today's question

- **WHEN** the original source is unavailable during merge or the question has since changed or disappeared
- **THEN** validate every surviving answer against the exact original fence, including its ID, digest, kind and allowed value, and verify the delivery binding without opening any referenced file
- **AND** on a complete scan of the reviewed Markdown revision, also require the original range and unique question to agree with that source; a later revision or unavailable inventory makes the answer stale, not corrupt

### Requirement: Manage the explanation without rewriting the decision

An answer opener SHALL follow ordinary text discussion and guarded message management rules. Include the typed answer in message and thread guards, history, address evidence fingerprints and current visible record comparisons. Never derive a choice from the body or change the submitted choice by editing, reattaching, replying, resolving or reporting feedback addressed.

#### Scenario: Correct an explanation and move the discussion

- **WHEN** a moderator edits the explanation or generated summary with a fresh guard, then reattaches the thread to another passage
- **THEN** the body and edit attribution reflect the correction, the old guards fail and an address on that message becomes stale
- **AND** only the discussion anchor moves; the answer retains its original block, coordinates, revision and value and does not count against the new target
- **AND** even when placement is ambiguous or detached, an authorized ordinary reply can continue the open discussion by ID without changing the answer

#### Scenario: Withdraw and restore independently

- **WHEN** a reviewer withdraws the opener, hides the eligible thread and restores the thread
- **THEN** the restored discussion retains the original quote and surviving replies, but the withdrawn slot has `deleted: true`, an empty body and no `answer`; its address evidence reports unavailable
- **AND** only authorized undo of that withdrawal with a fresh guard and matching action ID restores the exact prior answer and body in place; undoing a body edit restores only the previous wording, never a new delivery

#### Scenario: Purge without reconstructing the answer

- **WHEN** a trusted local reviewer confirms purge of a withdrawn answer or a hidden thread
- **THEN** the selected recovery data, including every retained copy of the answer and its bodies, disappears; a purged hidden thread also loses its quote and anchor
- **AND** retain only required non-content evidence for those removals alongside independent visible discussion, permanent notes and delivery boundaries; no undo, replay, earlier checkpoint, comparison, pass, diagnostic or trash view can recover the removed answer or its superseded bodies
- **AND** purging prior edits of a still-visible answer preserves its current body and typed choice

### Requirement: Carry submitted answers without importing old choices

Merge, sync, promotion, migration and sharing SHALL preserve compatible answer and delivery evidence by identity, never by author name, timestamp or question ID alone. Keep the original binding even when the source changes. Respect current visibility and existing redactions. Never treat portable evidence as authorization.

#### Scenario: Merge independent answers and replies

- **WHEN** branches extend separate presentations of one document with different answers to the same question or add compatible replies and explanation corrections to a shared answer
- **THEN** either merge direction retains v8 and preserves each contribution once in deterministic order with its own IDs and delivery position, without source access or a chosen winner
- **AND** rewriting a base answer, binding or delivery even identically on both branches, claiming an existing message, competing actions or incompatible histories conflicts without replacing inputs; a compatible older copy cannot revive stripped or purged payloads

#### Scenario: Return an offline reply to a moderated review

- **WHEN** a checkout adds an ordinary reply while the hub withdraws an answer on that open thread and submits another answer
- **THEN** reconciliation keeps v8, the reply and the new hub answer once with the earlier slot withdrawn; neither preview, refreshed checkout nor new common state restores removed values, and the hub keeps its own unpurged recovery
- **AND** an introduced or changed offline answer or delivery, or a reply to a now-hidden thread, blocks publication without disclosing removed alternatives

#### Scenario: Move or share a moderated discussion

- **WHEN** a review with visible, withdrawn and hidden answers is promoted or moved between supported stores
- **THEN** the complete valid sidecar survives, including its original delivery and management evidence
- **WHEN** a reviewer packs with discussions or exports an offline reading copy
- **THEN** the editable copy keeps visible structured answers, original evidence and delivery history without undo payloads or session authority; the reading copy identifies current visible choices and their original questions as passive feedback, not controls, approval of a review request or authority to implement
- **AND** neither copy contains withdrawn or hidden answer payloads, superseded bodies, drafts or credentials, even in embedded data; sharing without discussions includes no review answers, and sharing leaves local recovery untouched
