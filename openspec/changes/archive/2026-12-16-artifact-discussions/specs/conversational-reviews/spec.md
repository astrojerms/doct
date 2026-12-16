## MODIFIED Requirements

### Requirement: Preserve delivery history without copying discussion bodies

A committed submission or finish SHALL require at least v4, or v5 for any artifact item. Upgrade atomically, preserving document identity, discussion, attribution and history. Keep append-only `deliveries` with a consecutive `cursor` starting at 1 per presentation. Validate history before use and never downgrade it.

#### Scenario: Record the evidence for one delivery

- **WHEN** a submission or finish commits
- **THEN** the new record contains `review_id`, `submission_id`, `cursor`, `author`, reviewed `revision` and request `digest`, plus either `finish: true` or an optional `note` and ordered `items` referencing `thread_id`, `message_id`, original byte `start`, `section_id` and `section_start`
- **AND** delivery uses the thread's preserved original quote and current visible message, not duplicate bodies, quotes, headings or saved response payloads

#### Scenario: Introduce and retain the new version only when needed

- **WHEN** a user presents, inspects, drafts or cancels on an existing v1, v2 or v3 review, then submits text alone or finishes and later makes an ordinary change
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

#### Scenario: Bind the selection without duplicating it

- **WHEN** an artifact item is submitted alongside a text comment
- **THEN** only its delivery item adds `target_digest`, a SHA-256 digest binding the original structured target and reviewed revision, start and quote; no second copy of the target, quote or body is stored in the delivery
- **AND** the binding remains verifiable across edits, withdrawal and thread recovery; purge keeps non-content evidence without retaining the selection

#### Scenario: Reject a substituted delivery target

- **WHEN** a delivery omits a required digest, adds one to a text item, uses it below v5 or disagrees with the referenced visible or retained selection, even for another region of the same quoted image
- **THEN** inspection, replay and mutation fail without acknowledging a receipt, disclosing the mismatched target or rewriting history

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

## ADDED Requirements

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
