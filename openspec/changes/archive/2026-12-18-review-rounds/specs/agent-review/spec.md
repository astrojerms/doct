## MODIFIED Requirements

### Requirement: Work locally with explicit revision guards

`outline`, `section`, `changes`, `watch`, `assign`, `unassign`, `inbox`, `suggest`, `accept`, `reject`, `request`, `complete`, `approve`, `address`, `summary` and `notifications` SHALL take a path or session URL. Offer `--json` for one-shot commands. Reads never initialize. Serialize writes, preserve unrelated data, support `--revision REV` and reject bad arguments, unknown IDs, corrupt reviews and stale guards. Remote acceptance requires explicit `--revision` and thread `--guard`.

#### Scenario: Do not turn a URL into editing authority

- **WHEN** a caller tries to accept on open HTTP, supplies a protected URL without source-write authority or omits either required remote acceptance guard
- **THEN** the command fails without changing either file or disclosing credentials
- **AND** a permitted proposal can still be submitted without acquiring source-write authority

#### Scenario: Detect a stale assignment

- **GIVEN** a reviewer read a thread and the Markdown then changed
- **WHEN** the reviewer uses `assign` with the old `--revision`
- **THEN** the command exits nonzero with a diagnostic on stderr, empty stdout and the assignment unchanged

#### Scenario: Refuse an unguarded address

- **WHEN** a caller runs `address`, which requires explicit `--revision` and `--guard` on every target, on a path or session URL without either, or with a guard inspected before another reply
- **THEN** the command exits nonzero with a diagnostic on stderr and empty stdout before posting, and neither file changes

### Requirement: Decide a suggestion without rebasing it

`doct accept PATH SUGGESTION_ID` SHALL require a pending proposal matching its saved revision, byte range, quote and current attached thread range even without `--revision`. Replace only those bytes and record `accepted` with the resulting `applied_revision`. `doct reject PATH SUGGESTION_ID` SHALL mark a pending proposal `rejected` without source edits, even if stale. Across clients both decisions are final and preserve proposal history, thread identity, status, original quote and messages.

#### Scenario: Apply exactly once

- **GIVEN** two identical passages in a file with multibyte text, CRLF endings and no final newline
- **WHEN** an editor accepts a deletion proposed for the second occurrence
- **THEN** only the selected bytes disappear, all other bytes remain identical and inspection reports `accepted` with the revision of the resulting file as `applied_revision`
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

#### Scenario: Recover an acceptance interrupted before the upgrade

- **GIVEN** an older doct replaced the Markdown and stopped before recording its acceptance on a v3 review
- **WHEN** a reviewer retries that acceptance with this version and the verified journal
- **THEN** doct records exactly the legacy `accepted` decision the journal describes, reported as accepted with result unknown, and the review stays v3
- **AND** a journal or review that matches neither the legacy nor the current recorded decision exactly blocks recovery without writing
- **AND** recovery finishes only the exact decision its journal recorded, and supporting the legacy decision relaxes none of the file identity, replacement or review verification

### Requirement: Enforce capabilities on every tool call

Readers SHALL have `read`, `artifacts`, `outline`, `section`, `threads`, `thread`, `search`, `inbox`, `changes`, `summary`, `notifications` and `link`. Local commenters add `comment`, `reply`, `address`, `complete`, `approve` and `suggest`. Local editors add `request`, `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, message `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo`. Reject extra arguments. No preferences, purge, private history or raw source edits.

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
- **AND** `address` requires thread `id`, target `message`, evidence `body`, reviewed `revision` and whole-thread `guard`, and accepts either `suggestion` or both `start` and `end`

#### Scenario: Limit remote tools

- **WHEN** a remote agent lists tools or calls one directly
- **THEN** remote commenters add only `comment`, `reply`, `address`, `complete` and `approve` to reader tools, and proposers additionally get `suggest`
- **AND** discovery and calls enforce launch target, identity, role and current grants, bind inbox and notifications to the authenticated handle and recheck revision and target on writes

#### Scenario: Intersect launch role and live grant

- **GIVEN** a remote proposer launched as a reader or a remote reader requesting a proposer ceiling
- **WHEN** a client lists tools and directly invokes `reply`, `address`, `suggest`, `request` or `accept`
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

#### Scenario: Keep local revision history outside the agent session

- **GIVEN** a checkpoint containing text since removed from the file and absent from the current review
- **WHEN** a local MCP editor lists tools, asks to read or restore the checkpoint and tries to replace Markdown through `edit`
- **THEN** neither discovery nor direct calls grant those operations or reveal the removed text, and the file remains unchanged
- **AND** `changes` still reports the current snapshot or changes since a cursor, not a checkpoint history
- **AND** no tool reads, compares against or marks a private review pass

#### Scenario: Offer address wherever reply is offered

- **WHEN** a workspace MCP client lists tools across documents with different grants
- **THEN** `address` is offered for exactly the documents where `reply` is offered, and direct calls for other documents fail

#### Scenario: Report addressed feedback without deciding it

- **GIVEN** a local commenter and a remote proposer agent on reviews with a pending suggestion and an open question
- **WHEN** each inspects the thread and calls `address` with the inspected revision and guard, linking the suggestion
- **THEN** the local commenter's address carries its launch name as a display name without the agent marker, the remote agent's carries its authenticated identity with the agent marker, and each leaves the question open and the suggestion pending
- **AND** neither can resolve the thread, answer a request addressed to someone else or accept the suggestion through `address` or any other tool

