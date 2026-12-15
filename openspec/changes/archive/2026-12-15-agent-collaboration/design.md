# Agent collaboration design

## Keep one conversation (#47)

A reviewer asks “Which worker owns these writes?” on the second occurrence of a sentence. The agent answers with evidence and suggests a replacement. A person may decline that wording without losing the evidence or changing the review outcome. Resolving the discussion, approving the reviewed revision and applying the suggestion are three separate decisions.

Use the message ID as the request ID. The question and evidence are normal nonblank message bodies, so links, ordering, search and change tracking still work. A request adds `request: {to, revision, start, quote}`; a response adds `response: {request_id, outcome}`. Store neither a second copy of the question nor a mutable status field. Select the current attached UTF-8 byte range, not a former thread anchor. A new answer must follow an earlier request in the same thread and match its recipient, reviewed revision and exact current placement. `complete` records work done; `approve` is an explicit endorsement of that revision, not permission to apply a patch.

Serialize answers with ordinary writers. Under the lock check for an existing answer by request ID. With valid preconditions an identical retry by the same author and actor kind returns the existing answer without publishing again; changed evidence or outcome conflicts. A stale guard can fail before deduplication. After an uncertain write inspect current state rather than automatically replaying commands. This does not make ordinary replies or suggestions idempotent.

Individual correction or withdrawal of either typed message could silently change what was approved or allow a second answer. Instead, keep both immutable, including their bodies, and post a new request to change the question. Whole-thread hiding, undo and purge still work, subject to the existing pending-proposal and recovery checks. Reject inconsistent references, forged edits and competing answers in stored, recovered, unpacked and merged data. Preserve independent contributions, redaction and existing size and depth limits. Sharing copies are not authentication evidence.

Keep v1 and v2 unchanged on reads and ordinary writes that do not already require an upgrade. Atomically write v3 on the first typed message or agent-attributed message or suggestion (`agent: true`); never downgrade. This prevents an older writer from stripping the relationship or misrepresenting an agent as a human. Protected identity comes from the server, not a supplied flag. Names on local files and open sessions are labels, not proof of identity. A local MCP launch is not a remote agent grant.

## Compute views, not a delivery queue

Use one authorized visible snapshot. Join responses to requests by ID, not by text, timestamps or adjacency. Show outstanding requests even in resolved discussions. Separate stale reviews from current completion and approval when the revision or exact placement differs. Show pending proposals independently, including stale ones awaiting rejection. Do not derive any of this from `resolved`, `@name`, prose, role or read receipts.

Keep the existing open assignment/mention inbox. Notifications separately identify current assignments, mentions, questions to me, answers to my questions and others' replies in discussions I participated in, including resolved ones. Derive them for one handle at a time, not every possible participant pair. Group summary and notification items by thread so a long thread ID isn't repeated per item. Use stable thread and message IDs so refreshes replace observations instead of appending deliveries. Recompute on edits, withdrawal, deletion, restoration and source changes. An agent's routing identity comes from its credential; a handle filter cannot expand document access. No durable queue, read receipts, provider callbacks or executing instructions from a review.

## Permission matrix (#46, #48)

Every row can read the current authorized document and visible discussions, including inbox, notifications, summary and proposals. `Answer` means complete or approve **only a request to that identity**. A dash denies the action even with an assignment, mention, matching name or current guard.

| Principal | Comment/reply | Answer | Suggest | Assign, unassign, request, reject | Accept | Discussion management |
| --- | --- | --- | --- | --- | --- | --- |
| Local file CLI or terminal | Yes | Yes | Yes | Yes | Yes | Local, including explicit purge |
| Open loopback | Yes | Yes | Yes | Yes | — | Reversible |
| Protected human reader | — | — | — | — | — | — |
| Protected human commenter | Yes | Yes | Yes | — | — | Verified own ordinary messages |
| Protected human editor | Yes | Yes | Yes | Yes | Only `source_write: true` | Reversible |
| Local MCP reader (default) | — | — | — | — | — | — |
| Local MCP commenter | Yes | Yes | Yes | — | — | — |
| Local MCP editor | Yes | Yes | Yes | Yes | Yes | Existing editor tools, never purge |
| HTTPS agent reader | — | — | — | — | — | — |
| HTTPS agent commenter | Yes | Yes | — | — | — | — |
| HTTPS agent proposer | Yes | Yes | Yes | — | — | — |

Retain existing highlight, initialization and status permissions for people. Agent roles are a separate allowlist, not a numeric subset of human roles. Never offer agents highlight, assignment, request, decision, moderation, recovery or source writing. Remote MCP uses only the intersection of the launch ceiling and current agent grant. No remote or MCP purge.

## One HTTPS origin, one initialized review (#48)

A private access file can contain `users`, `agents` or both, with at least one principal. Keep the existing human roles and optional per-editor `source_write` boolean. Agents have `name`, `token` and nonempty `grants` of `{document_id, role}`. Names and credentials are unique across principals. Agent names and grant IDs use handle syntax. Authenticate agents with HTTPS bearer headers only, not browser login. Pin agent authority to the served regular file and its initialized review ID at startup. Recheck the actual loaded ID; a replacement review can't switch scopes even if separately granted. No wildcard or implicit grant on initialization. Humans can still initialize a review. Check discovery, individual operations, subscriptions, reconnection and the locked commit. A revoked stream must close even while idle.

Invalidate the whole protected server's access on any detected access file change, including invalid configuration, loss of privacy or removal. Require restart rather than attempting a live policy merge that could keep cookies or streams authorized under an obsolete grant. This intentionally interrupts other users too. Never forward a credential across origins, follow redirects, put it in a URL or expose it in output. The session serves one review, not a filesystem or a command runner.

Use existing `/api/document` for current data and actor capabilities, `/api/events` for refresh and `/api/threads` for guarded writes. CLI session commands and remote MCP use this boundary, not a second public tool server. Remote MCP remains stdio to its caller and pins the verified agent, HTTPS origin, review and instance. `watch` is a CLI stream; MCP clients poll `changes` with a cursor. The browser uses human sessions only. Local paths and local MCP still work offline.

## Decide the inspected change (#46)

A proposal has its own immutable ID, revision, byte start, quote and replacement. An empty replacement proposes deletion; omission does not. Show the entire removed and added text safely, with the target and discussion. Never run a diff. Without authority, identify the proposal and direct the reviewer to a local editor; never interpret a remote basename as a local path. A pending proposal may be rejected even when stale.

For interactive and HTTP collaboration writes require the inspected revision, review ID, whole-thread guard and, for sessions, instance. The guard covers the specific proposal contents as part of the thread. Recheck under lock. URL CLI may obtain missing preconditions for ordinary operations, never silently replace supplied ones. Remote `accept` requires explicit revision and guard; answers require the reviewed revision. Interactive decisions require separate confirmation even if routine prompts are off.

Legacy local CLI and local MCP decisions keep their existing arguments. **All fresh acceptances** require the thread to be attached at the proposal's original start and quote on the exact revision. Relocation before proposing is valid; reattaching to another occurrence after proposing cannot redirect an edit or authorize the former one. Preserve the existing directory lock, source checks, two atomic replacements and verified journal recovery. Finishing a proven interrupted acceptance after the Markdown has changed is not a fresh acceptance.

## Acceptance matrix

Exercise permitted and denied actions in the role matrix above. Pair focused unit cases with the following real-client evidence. Check the other client's observed IDs, decisions and exact bytes, not just success messages.

| Issue | Journey | Required observations |
| --- | --- | --- |
| #46 | Browser and PTY, open and protected; local PTY | Reach assignments, mentions, inbox, request, evidence and multiple diffs by keyboard, including narrow layouts. Cancel without writing. Show local handoff by default. Reject stale work and accept only with authority. Verify from CLI. |
| #46 | Browser, PTY, CLI and MCP races | Repeated quotes, UTF-8, CRLF, deletion and no final newline; moved or detached target, unrelated save, reused IDs, stale guard, competing decision, interrupted publication. No unintended byte changes or replay. |
| #47 | CLI and MCP, browser and terminal on one review | Assignment → request → ordinary reply → typed evidence → proposal → human decision. Distinguish resolution, completion and approval. Reconnect after a lost response; identical retry yields one answer, divergent retry fails. |
| #47 | Current projections and storage | Summary, inbox, notifications, `changes` and `watch` agree after edits, hiding, undo, purge and stale placement. Read v1/v2 unchanged, upgrade only when needed, reject malformed v3, merge or conflict deterministically and share no recovery payloads. |
| #48 | Direct HTTPS, CLI, remote MCP and event stream | Exercise each grant, list versus direct call, role ceiling, wrong actor, wrong or replaced document, missing credentials, rejected agent login, no source or moderation bypass. Revoke idle streams and subsequent calls until restart. |
| #48 | Human HTTPS browser and terminal | Old users keep discussion roles. Only the named opted-in editor can accept with valid guards. Invalid configuration, login replacement, foreign origin, redirect and untrusted certificate cannot leak secrets or authorize writes. |
