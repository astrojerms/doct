# agent-review Specification

## Purpose

Let people and agents find assignments and current mentions, read relevant Markdown sections and follow visible discussion changes. Let reviewers manage messages and threads separately from proposing and deciding exact source edits. Limit each MCP client to its selected document or explicit workspace allowlist, identity and role, without granting purge authority.

## Requirements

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

Readers SHALL have `read`, `artifacts`, `questions`, `outline`, `section`, `threads`, `thread`, `search`, `inbox`, `changes`, `summary`, `notifications` and `link`. Reject extra arguments. No role grants access to preferences, purge, private history or raw source edits.

#### Scenario: Discover local contribution and management tools

- **WHEN** local clients list tools as commenter and editor on the same file
- **THEN** the commenter adds `comment`, `reply`, `address`, `complete`, `approve` and `suggest` to the reader tools
- **AND** the editor adds `request`, `assign`, `unassign`, `resolve`, `reopen`, `accept`, `reject`, message `edit`, `delete`, `unhighlight`, `delete_thread`, `trash` and `undo` to the commenter tools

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

### Requirement: Derive agent results from current discussion only

CLI and MCP inspection, inbox, `changes`, `watch` and local CLI `follow PATH REF --json` SHALL use only current visible threads and bodies. Suppress mentions from withdrawn and superseded bodies, retain independent assignments and exclude hidden threads. Report edits, withdrawals, mark changes and restoration even on unchanged source. Report thread deletion by removed ID. No record, cursor, stream or error SHALL carry retained discussion payloads, secrets or ownership proofs.

#### Scenario: Move a mention without losing an assignment

- **GIVEN** an open thread assigned to `lee` with a reply mentioning `@sam`
- **WHEN** the reply is edited to mention `@jo` instead, then withdrawn
- **THEN** Sam's mention disappears at the edit, Jo's at the withdrawal and Lee's assignment still routes the thread
- **AND** deleting the entire thread removes it from all inboxes until restored

#### Scenario: Follow current changes and removals

- **GIVEN** an observer saves a cursor before a distinctive private reply is withdrawn
- **WHEN** the observer resumes after withdrawal, then observes mark removal, deletion and targeted restoration of the thread
- **THEN** changes and watch report the changed thread without the body, the mark change, a `removed_threads` ID and the restored thread with the message still withdrawn
- **AND** no retained string reappears in results or encoded cursors, including after purge

#### Scenario: Inspect a PR destination locally

- **WHEN** a script follows a reference after one reply is corrected and another withdrawn
- **THEN** JSON identifies the same `document_id`, `revision` and `thread` as current local thread inspection, with the corrected body and empty withdrawn slot, not their earlier text
- **AND** hiding the thread leaves no result or retained detail in a diagnostic

### Requirement: Keep management separate from suggestion decisions

Managing discussion SHALL NOT retarget, apply, discard or reverse proposals. Deleted threads SHALL NOT accept contributions, assignments, suggestions or decisions. A pending suggestion SHALL prevent thread deletion. Interrupted acceptance SHALL block conflicting review writes including undo and purge until safely recovered.

#### Scenario: Leave a suggestion independent

- **WHEN** a reviewer edits a comment, removes the mark and attempts to delete the thread while its suggestion is pending
- **THEN** the proposed replacement, bytes, revision and pending status are unchanged and deletion fails with an actionable explanation
- **AND** a separate explicit decision remains final across later thread deletion and undo

#### Scenario: Preserve interrupted publication

- **GIVEN** an acceptance changed source bytes but could not record the decision
- **WHEN** a reviewer tries to withdraw, restore or purge discussion before recovery
- **THEN** the write cannot replace the review or damage recovery evidence and resuming the verified acceptance does not apply the edit twice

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

### Requirement: Address a workspace review explicitly from the CLI

`doct workspace ROOT|ORIGIN` SHALL offer `list`, `search`, `inbox` and `doc ID COMMAND` with human and structured results. Reuse existing review commands without a second path argument. Include `document_id` and a root-relative `path` in structured document results and aggregate entries. Check the exact ID on reads, writes, responses, cursors and watches. Never retarget, refresh a supplied guard or fall back to single-file mode.

#### Scenario: Work against one of two copies

- **WHEN** a reviewer finds a question with workspace search, runs `doc ID thread THREAD --json`, replies and inspects `doc ID changes --json` locally or against a session origin
- **THEN** the reviewer sees the same document, discussion and contribution IDs as in the selected interactive review and only that sidecar changes
- **AND** the same basename, revision and thread ID in a different review cannot satisfy an omitted, partial or wrong document selection

#### Scenario: Distinguish a complete result from a bounded page

- **WHEN** `doc ID search` or a workspace MCP per-document `search` would return more than 200 rows
- **THEN** it stops during enumeration and reports an error directing the caller to paginated workspace search rather than silently truncating the single-review result
- **AND** this workspace limit does not change `doct search PATH`

#### Scenario: Resume only the intended stream

- **WHEN** a caller uses A's cursor with `doc B changes` or `doc B watch`, or the client receives a different document or live instance while watching A
- **THEN** the command fails rather than issuing a delta against the wrong baseline, disclosing another review or silently starting again
- **AND** a valid resume on A still reports a discussion-only change once

#### Scenario: Preserve administrative boundaries

- **WHEN** someone requests initialization of a review, purge, packing, export, editor execution, project configuration changes or storage migration through a document command, session or MCP tool
- **THEN** it cannot perform that operation or interpret a returned label as a local path
- **AND** explicit local project initialization and migration remain distinct from local single-file operations

### Requirement: Limit workspace tools by launch and live scope

`doct workspace ROOT|HTTPS_ORIGIN mcp --as NAME --allow ID[,ID...] [--role ROLE]` SHALL require explicit nonempty scope and default to reader. Restrict stdio discovery and use to the intersection of allowed IDs, project, live grants and role ceiling. Offer `tree`, `workspace_search` and `workspace_inbox` for that scope. Per-document tools SHALL require `document_id` with an enum of eligible IDs per tool. Reject unexpected arguments.

#### Scenario: Discover across mixed grants

- **GIVEN** an HTTPS agent with reader on A, commenter on B, proposer on C and another grant D, launched as proposer with `--allow A,B,C`
- **WHEN** the client lists tools and inspects the tree
- **THEN** `read` offers A, B and C, `reply` only B and C, and `suggest` only C, with D absent from discovery and all aggregate queries
- **AND** lowering the launch ceiling to commenter removes `suggest` and reports no broader effective authority, while a direct attempt to suggest still fails

#### Scenario: Refuse expansion

- **WHEN** launch omits the allowlist, supplies a wildcard or empty selection, requests a remote human or editor credential, targets open HTTP or disagrees with the authenticated agent name
- **THEN** no usable workspace tool session starts
- **AND** direct calls cannot bypass a missing tool or document enum, select a path, impersonate a reviewer or recover personal history

#### Scenario: Recheck after discovery

- **WHEN** an MCP client lists tools, then a document is replaced, authorization is revoked or the upstream instance changes
- **THEN** subsequent discovery, reads and mutations cannot use stale eligibility, leak the replacement or silently switch identity
- **AND** remote MCP never follows redirects or forwards credentials to a different origin

#### Scenario: Preserve local authority without exporting it

- **WHEN** a local workspace MCP editor inspects and accepts an exact pending proposal on a permitted review
- **THEN** the guarded acceptance can succeed offline while a local reader, commenter or editor outside its allowed documents cannot do it
- **AND** no HTTPS agent can decide any proposal, moderate, write source or purge, regardless of its display name or arguments

### Requirement: Exchange workspace destinations across clients

CLI `doc ID link` and workspace MCP `link` SHALL produce a document, thread, visible message or exact passage reference. CLI `doc ID follow FRAGMENT` and workspace MCP `follow` SHALL resolve the same fragments as interactive clients, returning the authorized current target identity and applicable revision, coordinates or discussion IDs without launching a viewer. Require the explicit authorized document ID and current visible evidence. GitHub references SHALL NOT extend workspace or MCP access.

#### Scenario: Exchange a precise destination

- **WHEN** an agent builds a link for the second occurrence of a phrase using its inspected revision and byte range and a reviewer follows the same fragment from CLI or TUI
- **THEN** both identify the same document and occurrence and the link can also be used at the workspace browser root
- **AND** changing the addressed document, mixing selector kinds, using a stale revision or supplying a withdrawn message cannot resolve an alternate target

#### Scenario: Keep single-file references out of agent grants

- **WHEN** an agent offers a PR reference instead of a workspace fragment or requests local PR reference operations through MCP
- **THEN** neither discovery nor direct calls allow that navigation, publication or access to another file
- **AND** the existing authorized workspace fragments and single-review message links still work in their own scopes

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

### Requirement: Inspect design questions and visible answers together

`doct questions PATH|URL [--json]`, workspace `doc ID questions` and the MCP reader tool `questions` SHALL return the same inventory and results from one authorized document snapshot without initializing a review. Return `path`, `document_id`, current `revision`, `question_scan`, `questions` and `answers`, plus `instance` for live CLI reads. Use terminal-safe human output. Keep `read` unchanged.

#### Scenario: Inspect a recommendation before review

- **WHEN** a reader compares `doct questions PATH --json` with the decoded MCP text result on a Markdown file without a review
- **THEN** both give the source-ordered question records from interactive-questions, each with `answered: false`, including where the author supplied `recommend`
- **AND** `document_id` is empty, `answers` is `[]` and neither operation creates a sidecar

#### Scenario: Keep the launch scope

- **WHEN** a client discovers and calls `questions` locally, with `--review`, over authorized HTTPS or in a workspace
- **THEN** the tool accepts no arguments except the required eligible `document_id` in workspace mode, under the same binding and live grants as `threads`
- **AND** calls cannot change the path, presentation, identity or grants, read a delivery log or write an answer, including by supplying `answer` to `comment`, `reply` or `edit`
- **AND** only a local launch with `--review` can poll `feedback`, even when the document shows answers from several presentations

#### Scenario: Check a live inventory before using it

- **WHEN** a CLI or MCP session reads questions over a live connection
- **THEN** it requests `Doct-View: source` with `Doct-Questions: 1` alongside the existing `Doct-Work: 1` header and checks the authorized binding, source revision, scan, complete inventory and visible answer evidence against the returned source and threads before reporting results
- **AND** an older listener without the requested inventory yields an error, not a claim that nothing was asked or answered; ordinary legacy reads remain usable
- **AND** malformed, contradictory or oversized responses fail without a partial result, a replacement target or private data in diagnostics

#### Scenario: Bound the aggregate without truncating answers

- **WHEN** the answer rows plus entries in array values exceed 32,768 records, or their combined decoded `thread_id`, `message_id`, `author`, `body`, `quote` and strings in `answer` exceed 16 MiB of UTF-8
- **THEN** the CLI fails with a diagnostic on stderr and empty stdout and MCP returns a tool error, not a prefix; these aggregate limits do not change ordinary thread reads
- **AND** otherwise valid results at the limits fit; each answer appears once without repeating option inventories, replies or delivery records

### Requirement: Distinguish a current design answer from earlier feedback

`answers` SHALL list every visible answer opener once in review order, including resolved discussions. Each row gives `thread_id`, `message_id`, `author`, current `body`, typed `answer`, reviewed `revision`, original `start`, `end` and `quote`, current `location` and boolean `stale`. Mark a question `answered` if and only if at least one visible non-stale answer matches it. Never infer an answer from prose, a recommendation, a request response or a proposal decision.

#### Scenario: Tell rejection from silence

- **GIVEN** two submissions under the same display name disagree on `cutover`, another answers `verified` with `[]` and `storage` has only an ordinary comment and a recommendation
- **WHEN** a reader inspects `questions` by CLI or MCP
- **THEN** both `approve` answers remain distinct by thread and opener ID, with boolean `false` and `true`, without selecting a winner or claiming identity from the name
- **AND** approval and checklist both show `answered: true`, the comment and recommendation leave `storage` unanswered and human output distinguishes rejection, an explicitly empty checklist and no answer
- **AND** neither choice answers a named review request or authorizes implementation

#### Scenario: Keep the reviewed occurrence

- **WHEN** an unrelated paragraph changes, the question moves, changes under the same ID, becomes ambiguous or disappears, or its discussion is reattached elsewhere on unchanged source
- **THEN** the original answer remains visible but stale, even if the discussion is attached, and cannot count toward a replacement question
- **AND** `stale: false` requires a complete scan, the same reviewed revision, a unique question matching the ID, kind, digest and exact UTF-8 range and quote, and the discussion still anchored and attached at that selection on that revision
- **AND** a `question_scan` of `incomplete` or `unsupported` returns `questions: []` and keeps every visible answer stale; restoring the exact source and matching placement permits fresh verification without a new delivery

#### Scenario: Inspect and resume an answer discussion

- **WHEN** a reader follows a result by thread ID through `thread`, `threads`, `changes` or CLI `watch`
- **THEN** the visible opener carries `messages[0].answer` and the thread carries `answer_selection` with the reviewed `revision`, `start`, `end` and derived `stale`, alongside `original_quote` and the separate current anchor and location
- **AND** correction changes the visible body, not the choice; withdrawal removes `answer` and `answer_selection`, hiding removes the thread and neither cursors nor restored discussions reveal retained versions
- **AND** a change to staleness alone updates the thread in the next comparison; the `work` array beside `summary` identifies open feedback by message and thread as for any other opener, without copying its value or manufacturing a request or a pending decision

#### Scenario: Reply by local thread ID

- **WHEN** a permitted caller inspects one of two open answers to the same question on a local Markdown file and runs `doct reply PATH THREAD_ID --revision REV --guard TOKEN --body-stdin` with that thread's revision and whole-thread guard
- **THEN** the ordinary reply appears only in the inspected thread without changing the answer or creating a delivery
- **AND** a correction or withdrawal between inspection and the guarded reply blocks the write, even on unchanged Markdown
