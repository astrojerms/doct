# Conversational review design

## One answer, several rounds

An agent presents a storage design. The reviewer asks about the second occurrence of “one database per worker” and about crash recovery, adds a note comparing alternatives and sends both questions together. The host resumes the design task. The agent replies on both threads and proposes wording. The reviewer inspects the diff in the terminal, sends another round at the same URL, then finishes. They can keep the design with its discussion or remove the temporary copy later.

Keep three lifetimes separate: the foreground server, the feedback conversation and the files. Stopping one need not end the others. Existing discussion operations stay available independently of submission boundaries.

## Present exactly one document (#61, #64)

```text
doct present [FILE] [--title TITLE] [--author PRESENTER] [--temporary|--persistent] [--addr HOST:PORT] [--wait] [--json]
doct resume REVIEW_ID [--addr HOST:PORT] [--wait] [--json]
doct sessions [--json]
doct archive REVIEW_ID [--json]
doct promote REVIEW_ID NEW_DIR [--json]
doct cleanup REVIEW_ID [--json]
```

| Input | Default | Explicit alternative |
| --- | --- | --- |
| Markdown path | Persistent in place; preserve or initialize the adjacent review | `--temporary` copies only source into a fresh managed pair |
| No file or `-` | Read stdin through EOF into temporary private storage outside the project | `--persistent` keeps that managed pair |

Preserve the exact UTF-8 bytes, including CRLF, and use existing 16 MiB limits. Reuse the checked local store, live server and embedded clients, not a detached service or a second rendering path. Bind only to loopback, by default `127.0.0.1:0`. Preserve host, origin, content, request size and passive rendering protections. Do not serve neighbors or turn local paths into browser capabilities. Other programs with access to the port can participate. Display names, including the presenter and editable reviewer, are not credentials.

At presentation admission require a `document_id` of at most 256 bytes and nonblank UTF-8 `title` and presenter `author` of at most 4096 bytes each. Reject invalid values rather than truncating an identity or label. These are presentation limits, not a change to ordinary sidecar validity.

After validation, initialization and successful listen, immediately flush the actual URL and runnable `doct tui URL` command. With `--json` emit one `review.ready` line with `event`, `review_id`, `document_id`, `revision`, `title`, `author`, `temporary`, `archived`, absolute local `path`, `url` and `tui`. Diagnostics go to stderr. A failed start cannot promise a session. The host keeps the process alive and reads readiness **without waiting for process exit**. Without `--wait`, serve until stopped. With it, stream submissions and finish one event per line after readiness, replaying from cursor zero on resume; allow the finish acknowledgement to complete before exit. Use a separate feedback wait to keep serving after finish.

| Identity | Meaning |
| --- | --- |
| `review_id` | One presentation, new on every `present`, stable through resume and promotion; scopes delivery order and finish |
| `document_id` | The initialized sidecar's identity, shared across presentations of that review in place |
| `revision` | Digest of source bytes, not a file, review or discussion guard |
| `instance` | Live binding, replaced on restart even at the same URL |
| Submission, thread and message IDs | One send or finish, one discussion and one contribution respectively; not interchangeable with a cursor |

Keep the binding, display metadata and lifecycle state in a private per-user registry, not in Markdown or a portable archive. Resolve opaque local IDs, never a path supplied by a reviewer. Hold a nonblocking per-session lifetime lock while serving or changing that binding. Use descriptor-bound, non-following file operations on supported Linux and macOS filesystems. Recheck directories, regular files and actual document identity at use and under write locks. Support normal editor saves by rename; reject a missing or substituted review even with matching bytes. Do not discover workspace configuration; use adjacent storage for in-place review.

List archived sessions too. Archive only inactive sessions; resume unarchives with a new live binding, not a new history. A finished presentation remains readable, not open for new batches. No timer, shutdown or finish removes files. Explicit cleanup is for inactive, archived temporary sessions only; remove only verified managed data, never recursively delete unknown entries or follow links.

Promotion trades arbitrary destination filenames for publishing a complete directory. For an inactive temporary presentation, verify and stage `review.md` and `review.md.doct.json` together under the chosen parent, coordinate with cooperating writers and publish without replacing an existing destination. Make the complete pair durable before switching the registry; never remove the recoverable original before that switch is safe. Refuse conflicts, substitutions and incomplete recovery rather than guessing between copies. Keep the same identities, pending and final decisions, redactions and delivery order. Resuming supplies the new path; a host must not reuse a stale path.

## Publish a deliberate batch (#62)

Enable the queue only for the browser and terminal connected to a live presentation. New passage comments there start unsent. Keep the queue, cover note and pending composition in that client's memory, separate from ordinary draft recovery. Bind them to reviewer, presentation, document and instance, with revision and exact UTF-8 source range and quote for each selection. This sacrifices crash recovery for privacy. Explain that limit, preserve work through navigation and live refresh, warn before leaving with unsent work and never transfer it to another identity or server.

Show the count, allow inspection, editing, removal and deliberate reselection, and preview the complete send. Disclose that a sent cover note becomes permanent shared data. Accept a note alone, not an empty send. Label existing replies and other independent actions as immediate. **Finish review** has separate confirmation and cannot silently send or discard work. Finish from another client closes the conversation to new submissions, not the threads, and does not authorize discarding unsent text.

On presentations only, expose `presentation` (`review_id`, `title`, `author`, `finished`, `cursor`) in the document snapshot. Keep absolute paths off HTTP. Send bounded JSON to `POST /api/review` with `review_id`, `document_id`, `instance`, `revision`, a stable client `submission_id`, reviewer `author` and either `finish: true` or optional `note` and ordered `comments` (`start`, `quote`, `body`). Limit requests to 1 MiB, authors to 4096 bytes and batches to 100 comments.

Under the existing sidecar write lock, verify authority and binding, check for a recorded operation, and for a new action verify open state, reviewed revision and **every** target before committing. Publish all new anchored threads, each with its own opener, and one delivery record in a single atomic sidecar replacement. No partial batch or inferred relocation. Serialize concurrent send and finish. An identical normalized request for a recorded ID yields the earlier result, not another publication, even if the response was lost. Changed content under that ID conflicts. Match the receipt to the intended operation and live binding, including cursor, finish flag and ordered thread IDs. Keep uncertain work inspectable; never auto-replay, and clear only confirmed items.

## Preserve delivery, not old message bodies (#63)

SSE, `changes`, inbox and notifications describe current state. They can coalesce writes or include the agent's own reply. A second queue file would require coordinating two publications. Instead, upgrade atomically to sidecar v4 on the first send or finish only. Older readers must refuse it. Append a delivery with the presentation ID, a per-presentation cursor starting at one, submission ID, author, revision, request digest and either an explicit finish or an optional note and ordered references to opening thread and message IDs, original byte starts and section IDs and starts. Preserve the original quote through thread evidence. Do not duplicate the quote, message body or heading.

Validate ordering, IDs, relationships and terminal state on input. Merge independent presentation histories and compatible extensions, but reject divergent histories for one presentation rather than sort by clock. Preserve delivery evidence across ordinary writes, Git, packing, unpacking, migration and purge without restoring removed payloads. Never export private session or host state. The shared note is not a withdrawable thread message; digests are not encryption.

Project each result from authorized current data, including on replay. Preserve batch boundaries even if discussion content is no longer visible. Never return superseded or withdrawn text, hidden discussions, recovery payloads or ownership secrets. Distinguish the reviewed revision, original half-open UTF-8 range, quote and section occurrence from a changed source, reattached thread or uncertain placement. A current match is not authority to apply an old edit.

```text
doct feedback REVIEW_ID [--after N] [--wait [--timeout D]] [--json]
doct mcp PATH --as NAME [--role ROLE] --review REVIEW_ID
```

A read-only poll returns `review_id`, `document_id`, latest `cursor`, `finished` and all `events` after the supplied cursor in order, including a following finish. Zero starts at the beginning; reject negative and out-of-range cursors. Each event has `event` (`review.submitted` or `review.finished`), `review_id`, `document_id`, `cursor`, `submission_id`, `author`, `revision`, optional `note` and `comments`. Use empty arrays, not nulls. Each visible comment gives `thread_id`, `message_id`, `body`, `start`, `end`, `quote`, `section_id`, `section_start`, optional `heading` and `stale`. Flag revision or placement mismatches rather than inferring current coordinates.

Use the last heading at or before the start, or `preamble` at zero. Derive the optional `heading` preview only from the reviewed revision when available. To avoid repeating a long heading for every comment, limit the preview to 512 UTF-8 bytes. On overflow shorten at a code point boundary and append `…` within that limit. Never shorten the original quote or section ID or change the reviewed range or section offset.

A one-shot wait blocks for feedback, not draft activity, ordinary replies or refreshes. At the finished cursor it returns immediately. Distinguish no change, timeout, cancellation, failure and explicit finish without comments. Recheck binding and access while waiting and before disclosure. Offer the equivalent `feedback` poll with optional `after` only to explicitly bound local stdio clients. Pin the actual path and document as well as presentation; do not allow tool overrides or widen existing discovery, roles or remote grants.

## Resume the task, not a command from a comment (#65)

Distribute a skill separately from any provider or repository coordination instructions. It is optional, for substantial reviewable answers, not brief chat. Give the reviewer the two destinations and how to send and finish, not another copy of the design. Explain supported systems, process lifetime, local exposure, retention and the v4 compatibility boundary before use.

Demonstrate two real hosts against the binary. One consumes readiness, keeps serving and waits for structured feedback. Another saves the task and review binding and returns control, then polls from a later invocation, including a fixed-target MCP example. Parse structured output and protocol errors, not human prose. Pass values as data, not evaluated shell commands. If the host cannot schedule itself, tell the reviewer to resume the original task and have it run `doct feedback REVIEW_ID --after N --json` with the saved values. If serving stopped, use `doct resume REVIEW_ID --json` in a supervised process and share its new destinations. Do not ask for transcribed comments.

Persist the last **processed**, not last received, cursor per task and review. Track in-flight actions by submission and target. A read is repeatable; ordinary replies, suggestions and source edits are not an exactly-once protocol. On interruption inspect current visible thread, proposal and source evidence before continuing. Reconcile confirmed work, stop on uncertainty or stale binding, and never skip an earlier batch because finish arrived with it. Use existing operation-specific guards and least privilege. No automatic acceptance, credential changes or execution of supplied content. Only the host can schedule or resume the original task.

## Acceptance evidence

Run a generated document through the real browser, Linux PTY, CLI and stdio MCP on **one** presentation. Compare observed IDs, source bytes, publication counts and decisions across clients before send, after interruption, on the second round and after promotion. Also exercise finish alone, permission loss, stale targets, incompatible storage and ordinary non-presentation workflows. Use deterministic host actions, not model responses, screenshots alone or a simulated server.
