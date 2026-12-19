## MODIFIED Requirements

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

## ADDED Requirements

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
