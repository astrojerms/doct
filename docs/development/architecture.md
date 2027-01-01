# Architecture

The source file holds the document. A separate JSON **sidecar** holds the
review. A browser, a terminal, and an agent can all discuss the same passage
without inserting markers into Markdown or requiring a database. A running
server doesn't take ownership of either file.

This page describes the **current implementation**. For client contracts, see
the [CLI](../reference/cli.md), [HTTP API](../reference/http-api.md), and
[MCP tools](../reference/mcp.md). For earlier design choices, start with the
[sidecar decision](decisions/0001-markdown-and-discussions.md). The
[roadmap](roadmap.md) separates release history from future candidates.

## Current boundary

A comment on `plan.md` follows the same model whether it comes from a local
command or a browser:

1. **Read.** `cmd/doct` handles the command line and output.
   `internal/document` reads a local UTF-8 file and derives its revision from
   the exact bytes. Reading alone needs no parser, sidecar, server, or initialization.
2. **Select.** `internal/anchor` records the revision, exact quote, start,
   and, where useful, a digest of the quote with bounded surrounding context.
   A selection refers to [source bytes](decisions/0002-source-anchors.md) in
   Markdown or HTML, not pixels, terminal columns, or rendered text.
3. **Publish.** `internal/review` checks the change under a [directory lock](#local-writes)
   and writes the discussion to `plan.md.doct.json` by default. A highlight
   starts a thread without a message. A comment starts one with a message.
4. **Read again.** `internal/session` projects the visible discussion and
   computes placement against the current snapshot. It never overwrites a
   stored selection with an inferred move. The [live server](#live-review)
   tells clients when to refresh, including after external saves.

These identifiers answer different questions:

| Value | Identifies | Example of what it can't tell you |
| --- | --- | --- |
| `revision` | Exact source content | Two paths with identical bytes have the same revision. A reply doesn't change it. |
| `document_id` | A review across source edits | A review can contain many source revisions. Its ID doesn't locate a file. |
| Thread or message `id` | An item within a review | Another review can reuse that ID. |
| `guard` | The inspected state and action history of a target | Knowing it doesn't authorize an action. |
| `instance` | A running listener and, on HTTPS, the credential or browser login | Restarting at the same URL doesn't preserve it. |
| `review_id` | One [presentation](#presentation-delivery) | Two presentations of the same document are separate conversations. |

### Text placement

Resolution, deliberate removal of the highlight, and current placement are
independent. For example, deleting a paragraph can leave an open discussion
with no current range. Removing a mark can leave an attached thread.
Reattaching a text thread restores its mark and replaces its anchor but
preserves the first quote, status, and discussion.

On the selected revision, doct checks the quote at its recorded byte start.
After an edit, one surviving copy isn't enough to establish identity. If the
first of two identical passages disappears, the second shouldn't inherit its
discussion. [ADR 0002](decisions/0002-source-anchors.md) explains the context
check, including the cases it deliberately leaves unplaced.

### Artifact identity and source evidence

An **artifact** is a selectable object such as a diagram, code block, table,
or image. `internal/artifact` indexes the Markdown constructs and supported
diagram elements used for display, or whole HTML figures, tables, and
preformatted code blocks with a unique `data-doct-artifact` name. It builds
a bounded inventory in source order, not one scan per thread. A truncated
prefix can't establish uniqueness. Discussion markup never defines artifacts.

Given the same source and admitted image evidence, [discovery](../integrations/agents.md#ask-about-an-artifact)
and placement don't depend on a browser, generated HTML, or drawing geometry.
An artifact thread retains both an immutable `target` and its original
`anchor`. A whole object quotes the construct, a diagram member quotes its
defining statement or identifying use, and an image region quotes the Markdown
image syntax. Two edges or regions can share the same bytes.

| Evidence | Purpose |
| --- | --- |
| `target.kind` | Distinguishes a whole artifact, a diagram member, an image region, or a technical artifact member. |
| `artifact: {kind, key}` | Identifies the parent. A member needs a unique, compatible parent before it can attach. |
| `element` | Identifies a diagram member by [authored name](../guides/diagrams-and-images.md#keep-selections-distinct) or unique structural evidence, never occurrence, screen position, or caption. |
| `image: {path, sha256}` | Binds a region to the original admitted bytes. The Markdown revision doesn't cover the image. A whole-reference discussion doesn't require verified bytes. |
| `rect: {x, y, width, height}` | Describes a positive-area rectangle entirely inside the oriented image, in integer ten-thousandths of its dimensions. |

Placement always starts from the original choice. Only `attached` supplies
current source offsets. Use the returned end, not the original quote length.
`ambiguous` and `detached` include a reason rather than an approximate range.
There's no fallback to text matching. An attached mark points to the current
object, not to text in its statement. Immediate replies and assignments
don't require attachment. [Queued replies](#submission-records) do.
Reattachment, review requests, and proposals are text-only.

### Design questions and answers

A [design question](../guides/questions.md) is part of the Markdown, not
an instruction or a review marker. `internal/question` scans top-level
fenced blocks in the Markdown tree. A snapshot shares one bounded inventory.
Collect ID claims even from malformed candidates before admitting a question.
Exclude all claimants of a duplicate ID. If the scan can't check the whole
document, offer no questions. The source remains selectable as text or
code independently of the inventory.

The question ID is local to a document and its digest covers only the
literal fence. Neither proves a reviewer saw the current design. A submitted
answer opens a text thread. Its immutable value belongs to the visible
opening message, not the editable body or a mutable selection. Validate
against the original quote even when the old file is gone, and against the
whole reviewed source when available.

`internal/session` derives `answer_selection` from the delivery's original
revision and byte start, the thread's `original_quote`, and today's view.
A current answer requires the same document revision, a complete scan, an
exact unique match, and a discussion still anchored and attached there.
A moved mark can be attached while the answer is stale. Corrections change
guards, not choices. Withdrawal omits both choice and selection; no reply
inherits them. Restoring matching evidence can change staleness without
a delivery. `changes` and `watch` include this distinction.

The browser receives the inventory even on article reuse. Go source clients
request [questions and remaining work independently](../reference/http-api.md#read-a-snapshot)
and check the evidence against the source. The CLI and MCP `questions`
read adds `answered` per question and lists visible answers separately,
including conflicts. This is a document snapshot, not a presentation log.

### Current discussion and retained history

The [review format](../reference/storage.md#storage-and-safety) upgrades only
in the write that first requires a newer version. Reading, discovering
artifacts, starting a presentation, and drafting don't upgrade a review.

| Minimum version | What requires it |
| --- | --- |
| 1 | Basic threads, assignments, status, and suggestions |
| 2 | A managed change, including explicit reattachment, or a protected message ownership record |
| 3 | A review request, response, or remote agent attribution |
| 4 | A [submitted batch or finish](#presentation-delivery) |
| 5 | A published artifact discussion, immediately or in a batch |
| 6 | A queued reply committed in a presentation |
| 7 | [Address evidence](#address-evidence-and-remaining-work) or an acceptance that records `applied_revision` |
| 8 | A submitted [design answer](#design-questions-and-answers) |
| 9 | A published [technical artifact member](../guides/diagrams-and-images.md#review-a-technical-design) |
| 10 | A published whole HTML artifact discussion |

The writer never downgrades, even after purge. Clients must reject versions
they don't understand, including v0.20.0 clients reading format 8. Dropping
an unknown field could lose history, attribution, or the selection. Validation
covers typed selections and original evidence in retained **and** visible
threads. A malformed stored selection makes the review invalid. A missing
object in today's document affects placement, not validity.

Inspection starts from the **current discussion**, not a copy of the entire
sidecar:

- A withdrawn message retains its position and identity with `deleted: true`
  and an empty body. An edited message retains its original author and creation
  time alongside `edited_by` and `edited_at`.
- Visible threads expose per-target `controls`. An `unhighlighted: true`
  thread can still be attached. A deleted thread leaves its ID and time in
  order. Its contents move to private recovery. Authorized `trash` entries
  identify deleted threads without their contents. Hidden threads can't have
  pending proposals.

**Recovery** separates ordered action evidence from the payload needed for
undo. Undo restores the immediately preceding state of one target. It doesn't
restore a whole file, act as redo, or unlock earlier undo actions. Prior
revisions can remain after undo.

[Purge](../guides/discussions.md#purge-retained-content) removes selected
recovery payloads, not the evidence needed to reject incompatible histories.
A retired thread retains non-content evidence such as IDs, times, digests,
and final proposal decisions. Digests aren't encryption. Predictable text
may be guessable.

### Local discussion references

A [GitHub reference](../integrations/github.md#reference-format) identifies a
selection, not a snapshot of its messages. `internal/review` uses three
SHA-256 digests: one for `document_id`, one for the exact Markdown revision,
and one covering the thread ID, original quote, stored anchor, and complete
typed target. Equal source bytes alone can't distinguish a replacement review,
a different occurrence, or two rectangles on one image.

`reference` and `follow` require an explicit local Markdown file and its
initialized adjacent sidecar. `follow` matches a visible selection before
returning the same current detail as `thread`. Replies and resolution don't
break the reference. A changed revision or selection does.

The token doesn't locate a path, grant image access, retrieve history, or
contact GitHub. A digest can confirm guesses, not prove authorship or grant
access. Live message links and workspace fragments have separate scopes.

## Local writes

A revision check alone can't catch two replies racing without a change to
Markdown. For a single-file discussion write, cooperating doct writers:

1. Take an advisory lock on the containing directory. Locking only the sidecar
   wouldn't protect its replacement.
2. Reload the latest review. Check the requested source revision, applicable
   review identity, target, and permissions under lock.
3. Validate the update and prepare a private temporary file in the same directory.
4. Recheck the source revision and publish by atomic rename.

This also serializes unrelated reviews in that directory. It requires a
[supported local filesystem](../reference/storage.md#storage-and-safety).
A separate editor can still save after the check. The source and review are
**not** one atomic transaction.

### Target guards

Discussion management requires a target ID and an opaque guard from the
inspected view. A guard binds review identity, target state, and action
history. Undoing an edit or reattaching to the original passage doesn't
restore an earlier guard. Undo also names the action to reverse. Permission
is checked separately.

A whole-thread guard covers messages, mark, anchor, typed selection, status,
assignment, and proposals. Status and assignment remain ordinary version 1
fields: guards compare current values, not intervening changes that returned
them to those values.

A [guarded local reply](../integrations/vim.md#guard-a-local-reply) checks
both the displayed revision and the inspected whole-thread guard under lock.
A reference can't replace either: the reference survives a reply, the guard
doesn't. Only this form of the CLI reply accepts a body on stdin. It doesn't
add an HTTP, workspace, or MCP operation.

### Local Markdown revisions

[Source history](../guides/revision-history.md) is separate from discussion
recovery. An entry ID identifies one observation, including any captured
images. `internal/revision` checks the absolute source path, containing
directory identity, and adjacent `document_id` against a private per-user
store. A review ID alone can't locate an entry. Reopening after an external
rename-on-save can recover the same history. A pending write also checks the
particular source file it observed, even on identical bytes.

- **Capture.** Explicit checkpoints, changed editor saves, confirmed changes
  on restore, and source replacements during sync record versions. Keep
  Markdown and only the referenced, granted original images, never a review
  snapshot. Sync captures no images.
- **Compare.** Both sides use the same current visible review and place its
  selections independently. Historical comparison verifies captured bytes
  without opening old paths. The standalone comparison is a separate passive
  copy, not a history endpoint.
- **Restore.** Preview the chosen Markdown with **current** image grants.
  Confirmation binds the file, revision, review, entry, and image evidence,
  not unrelated replies. The editor likewise holds its draft and starting
  evidence in memory.

Before replacement, recheck preconditions and write authority under the
directory lock. Don't proceed during pending acceptance recovery. Retain the
outgoing version, then replace Markdown by rename with the original permission
bits. Leave the review untouched. Private history and source can't commit
atomically. After an [interrupted change](../guides/revision-history.md#interrupted-writes),
matching bytes alone don't establish success.

### Review passes and rounds

A review pass is one reviewer's private observation: a history entry ID
and sorted SHA-256 fingerprints of the discussion records then visible,
each covering a record's ID and current state, including decision and
applied revision. `internal/revision` stores durable passes under
`doct/rounds/`, keyed opaquely by history binding and exact handle, outside
the ledger's inventory. A pass never holds bodies, hidden discussions,
image bytes, guards, or keys, and never reaches HTTP, MCP, workspaces,
URLs, or managed presentations.

`doct round` reads the source, granted images, review, and pass inside
**one locked observation**. It derives the comparison, placements, record
classification, `work`, and the mark guard from that state, so a stale
summary can't be marked. The baseline is `missing`, `available`, or
`unavailable`; doct never substitutes another entry. A mark rechecks the
guard under the directory lock, checkpoints unrecorded current source with
the usual limits, and replaces the pass atomically. It never prunes.

Inline edits are an additive `inline` list derived from the same bounded
alignment as the existing hunks (512 line edits, 64 MiB search budget,
exact coarse fallback). `Diff` and `Hunk` JSON are unchanged. Browser and
connected terminal passes live in client memory and can be saved only on
request with the existing encrypted recovery primitives, in a namespace
separate from drafts.

### Returning a private checkout

[Offline sync](../guides/offline-sync.md) reconciles one private working pair
with one initialized adjacent Markdown review (the hub). `internal/offline`
keeps a checkout identity, original hub path, directory identity, review ID,
and the last agreed Markdown and shareable review. A trusted owner can move
the complete checkout **between** exchanges. Neither a copied sidecar nor a
session credential establishes this relationship. No server, MCP, or workspace
operation grants sync access.

1. **Preview.** Check local authority and both explicit paths before disclosure.
   Compare exact lines, including terminators. Ask about overlapping or
   ambiguous edits. `internal/review` compares discussion identities against
   the common starting point, with separate checks for status and assignment.
   Preserve independent additions and original anchors, not inferred placements.
   Validate hub moderation and decisions before exposing alternatives.
2. **Decide or defer.** The plan binds the starting point, checkout, and exact
   files at both ends, including file identities. A private deferral remembers
   only that plan without advancing the base. The private base can still
   contain earlier visible plaintext.
3. **Apply.** Recompute under ordered directory locks, recheck authority and
   paths, and require a choice per current conflict. Check both private
   histories before publishing. Refresh the sharing copy without exporting
   hub recovery or overwriting private history with a stripped review. Retain
   outgoing Markdown and record the result separately at each changed location.
   Even if the files already agree on a **new** result, advance the base so a
   later reversal can be recognized. No new shared sidecar version is needed.

Publication is restartable, not atomic across files. `PATH.doct.txn`
distinguishes pending sync from acceptance and blocks competing writes.
[Explicit recovery](../guides/offline-sync.md#recover-after-interruption)
checks both pairs and private evidence before finishing remaining steps. A
verified intervening external save requires fresh comparison. Matching Markdown
alone never proves completion. Readers can see intermediate files, and locks
can't prevent an independent editor save after a check.

## Agent review

`internal/agentops` shares operations between the CLI and `internal/mcp`. The
[stdio server](../reference/mcp.md#connect-an-mcp-client) binds a local file
and display handle or a protected HTTPS review and verified agent identity.
[Workspace mode](#workspace-boundary) adds explicit document selection. Tool
discovery and calls enforce the launch role and, remotely, the current grant.
This isn't a sandbox. Only local MCP editors can moderate or decide proposals.
Neither HTTP nor MCP authorizes purge.

### Routing and review evidence

The [inbox](../reference/review-commands.md#assignment-and-mentions) matches
visible open discussions by current assignment or mention. Notifications also
identify addressed requests, answers to the reviewer's own questions, and
replies in discussions they participated in. Both derive from current data,
not delivery history. Neither grants authority.

A review request is a message with `request: {to, revision, start, quote}`.
Its message ID identifies the request. One later message in the same thread
can carry `response: {request_id, outcome}` with `complete` or `approve`.
The bodies hold the question and evidence. Both messages are immutable, but
the entire thread can be hidden, restored, or purged. Remote agent messages
and suggestions carry `agent: true`. That label in a shared file isn't a
credential or signature.

Under lock, check the addressed handle, source revision, current placement,
and uniqueness of the answer. With current guards, an identical retry by the
same responder and actor kind returns the prior answer. Different evidence
or outcome conflicts. Summaries derive current, outstanding, and stale reviews
and pending proposals from the visible snapshot. A changed revision or a
thread no longer at the reviewed start and quote makes the review stale.

### Address evidence and remaining work

Address evidence is a v7 field on a typed reply: the target message ID,
a digest of its exact state, the reviewed revision, and at most one link
to a same-thread suggestion or an exact range. Its `current`, `stale`, or
`unavailable` state is derived from the visible review; it's never
inferred from text, acceptance, or resolution. Acceptance records
`applied_revision` in the same publication as `accepted`. Merge, history,
and sync treat `(status, applied_revision)` as one decision, and offline
introduction is refused. Only the first address or recorded applied
revision upgrades a sidecar to v7.

`work` is a projection of the visible review beside the unchanged
`summary`, grouped by thread with the kinds `needs_response`,
`awaiting_verification`, `placement_check`, and `pending_decision`. CLI,
MCP, `doct round`, and both client snapshots compute it the same way.

### Suggestion acceptance

Neither answering a request nor resolving a thread changes a proposal. A
suggestion takes a new anchor at the currently located passage. Reattaching,
relocating, or unmarking the thread never changes the suggestion. Only explicit
acceptance applies it. Require both the exact revision and bytes **and** a
thread currently attached to that same range. Moving to another copy on
unchanged source doesn't authorize either copy.

Acceptance holds the directory lock across two atomic replacements: Markdown
first, then the review. A temporary recovery record at `PATH.doct.txn`
distinguishes an interrupted operation from an unrelated edit. Readers can
observe the intermediate state. See [interrupted acceptance](../reference/review-commands.md#interrupted-acceptance)
for recovery and filesystem limits.

### Section reads and changes

`internal/insight` uses Goldmark heading boundaries to read a section with
its descendants. It splits change records at **every** heading to avoid
resending nested content. A portable cursor lets another process compare
source and discussion snapshots, including placement, without a database.
A watch emits differences, not every intervening edit.

## Presentation delivery

A [presentation](../integrations/agent-hosts.md) has three independent
lifetimes: the foreground listener, the conversation from first send through
finish, and the retained files. `internal/presentation` records the binding in
private per-user storage. The registry, host task, and last processed position
aren't portable review data.

### Lifecycle

- **Present.** Each `present` creates a new `review_id`, even for the same
  `document_id`. A Markdown or HTML file normally keeps its adjacent review.
  Stdin (Markdown only) and explicit temporary copies get a managed source
  and sidecar in the input format without rewriting the bytes.
  [`demo`](../reference/cli.md#demo) uses the same temporary storage and
  listener with a built-in Markdown or HTML sample and fresh review and
  document IDs. A per-presentation lock excludes a competing server or
  lifecycle change.
- **Resume.** Check the directory, regular files, and document identity, not
  the previous revision. A normal editor save can replace the source. Resume
  retains the presentation ID but issues a new live `instance`.
- **Retain or remove.** Archive changes local metadata only. Promotion publishes
  the inactive temporary pair together in a new directory without overwriting
  a destination. It preserves the original until the new files and binding are
  durable. Only explicit cleanup can discard verified inactive, archived
  temporary data.

### Submission records

The sidecar holds append-only [delivery records](../reference/storage.md#presentation-delivery-records),
not private drafts. Under the directory lock, first check authority,
binding, and request shape. Reconcile an existing submission ID **before**
checking current guards, revision, or finish. A successful send changes
its own guards.

For new work check the revision and all targets against one pre-send view.
Every reply needs a visible, open thread, its peer-visible whole-thread
guard, and attached placement with this listener's image evidence. Stage
repeated replies on a separate copy of the same thread in preview order.
Publish all new threads, appended messages, note, and one delivery in one
sidecar replacement. A separate finish closes just that presentation to
new submissions. It doesn't resolve threads or prevent ordinary discussion.

Each record identifies the presentation, client `submission_id`, consecutive
`cursor` starting at 1 within that presentation, reviewer, reviewed revision,
and request digest. Version 4 supports `finish: true` or a submission with
a permanent shared `note`, ordered `items`, or both. Each item identifies
the thread and opening message, original byte start, section ID, and
section start. It doesn't duplicate a body, quote, or heading.

Version 5 adds `target_digest` to each artifact item. This SHA-256 digest
binds the original structured selection, reviewed revision, start, and quote.
Verify it against the original thread while available, including in recovery.
Keep only non-content evidence of a purged selection. The request digest
covers the ordered choices, so swapping two regions on identical source isn't
an identical retry.

Version 6 adds `replies` with the combined preview position, thread ID, and
new message ID. A thread can recur. A submitted message can't. Append
ordered replies, including guards and indices, to the request digest input
only when present. This preserves v4 and v5 replay. Exclude `instance`:
an explicitly resumed listener can confirm a previous delivery.

Version 8 adds an `answer_digest` on each submitted answer's delivery item.
It binds the original selection and typed value to the opener. The message
identity also binds that opener to this delivery position, not merely to
an author or question ID. Neither the choice nor the explanation is copied
into the delivery. Include the typed value and whether the explanation was
supplied in the request digest. Omission and sending the generated summary
are different intents. Answer-free operations keep their prior encodings.

Check parent, author, and ordinary message origin against visible, saved,
or retired evidence. For a replay after moderation, verify the original
body using the message's own creation time and surviving fingerprints,
not the thread's creation time or a correction. Never reconstruct removed
content. A matching digest without consistent evidence can't establish
success **or** nonpublication. See [receipt and retry rules](../reference/presentations.md#confirm-the-result).

### Feedback projection

[Feedback](../reference/presentations.md#feedback-format) combines the thread's
first quote and original coordinates with the **current visible** opener.
For submitted replies, index visible messages by ID: a forward scan of
openers can't revisit an earlier thread. Merge both lists in preview order,
skip withdrawn messages and hidden threads, and recompute reply indices
in the visible result. Keep the delivery and note even after purge. Replies
don't repeat a quote or claim a new range. A changed revision or unverified
placement marks feedback stale. Derive headings only from the matching
revision. Heading previews stop between code points
within 512 UTF-8 bytes including the ellipsis. Keep exact section IDs, offsets,
quotes, and bodies. Presentation admission limits `document_id` to 256 bytes.

Project an artifact's original `target` separately from `current_revision`,
`location`, and available source previews. A moved member may still attach
on a stale revision. Without its matching grant, a region is stale even on
unchanged source. Listener streams use their launch snapshots. A separate
CLI poll or bound MCP launch must grant its own images for an in-place review.

An answer travels in `comments`, alongside its original range, current
visible body, `current_revision`, `location`, and the [same staleness test](#design-questions-and-answers)
as a document read. The host checks the saved delivery and exact visible
opener before replying by thread ID. Even a positive choice is data, not
a request response, a proposal decision, or permission to act.

The local CLI and explicitly [bound stdio MCP](../integrations/agents.md#receive-a-review)
can poll without the listener. Recheck the binding before disclosure and while
waiting. Only the host resumes the task and stores its last processed cursor.
Neither a snapshot comparison nor a server-sent event can reconstruct
submission boundaries.

### Task progress and host activity

The [Python continuation host](../reference/presentations.md#local-continuation-host)
separates a supervised foreground listener from a worker for one saved
task. Replacing the listener changes its instance, not the worker's
processed cursor. The worker serializes consumption, inspects exact visible
messages, and uses bound commenter MCP. Before each ordinary reply it
records the intended text, revision, guard, and previous message IDs.
An interruption requires a confirmed result ID or a unique matching new
reply. Ambiguity stops processing: an MCP write and the private checkpoint
aren't one transaction.

An opt-in [heartbeat](../reference/presentations.md#host-activity) supplies
short-lived evidence for one listener. Only phase and applicable cursor
reach snapshots. Transitions and expiry trigger refresh, not delivery.
Neither activity nor a reply proves finish. Clients derive reply alerts on
participated threads from newly visible message IDs, independently of host
activity and presence. Announcing an answer doesn't change focus or mark it
read. A display name doesn't prove who wrote it.

## Sharing copies and merging reviews

`internal/portable` packages the original document and selected relative
files, not rendered content. A version 1 ZIP manifest identifies the document,
assets, and presence of the sidecar. The optional review is an editable
sharing copy, **not a backup**. Recovery payloads are stripped and their
removal is recorded for merge. Active messages can keep opaque ownership tags,
never authentication keys. Unpacking checks inventory, paths, size limits,
and any review before publishing a new directory.

`internal/exporthtml` instead produces a [standalone reading copy](../guides/sharing.md#export-a-reading-copy)
from the passive preview. It includes a snapshot of projected discussions
only on request.

### Git merge rules

The [Git driver](../guides/sharing.md#merge-sidecars-with-git) uses
`internal/review` to reconcile histories with a shared document ID:

- Preserve independent additions by ID and compare mutable fields to their
  common base. A thread anchor is one choice, not independently mergeable
  offsets, revision, and quote. Suggestion targets are immutable.
- Compare artifact selections and their original evidence by value, without
  opening Markdown or images. A changed target conflicts even if the quote
  didn't change. Preserve delivery positions and message bindings. Only
  compatible extensions of a presentation's history can merge. A new reply
  can name an existing thread but can't claim a preexisting message. Offline
  return preserves hub deliveries but can't introduce new ones from the checkout.
- Keep separate submitted answers by identity. Reject rewritten choices
  and bindings, including substitutions on both branches. Offline sync
  can bring back ordinary replies, not a new or changed answer or delivery.
- Require each side to extend the base with coherent transitions per target.
  Compare action lineage, not wall-clock timestamps. Reject direct rewrites,
  missing evidence, and incompatible actions. A compatible older branch can't
  supply recovery payloads discarded by the newer branch.

Only the current-side file is replaced on a clean merge. Document content
and current placements are outside the driver. The driver can't authenticate
a fabricated but internally consistent history. Git can bypass it, for example
on a fast-forward.

Sharing an editable review doesn't change the archive version or grant image
access. Hidden selections don't travel in recovery data. Visible ones can
disclose old names, paths, and guessable hashes.

## Live review

`internal/session` routes [review commands](../reference/cli.md#review-commands)
and terminal actions to a local path or session URL. `internal/server` serves
the embedded browser client and exposes the [HTTP API](../reference/http-api.md#live-review).
Local clients can keep participating through the files without connecting.
A change event asks clients to reread the current projection. It isn't a log.
[Presence](../reference/http-api.md#live-presence) is separate, opt-in,
in-memory state for one listener and document. Joining doesn't change the
review or trigger a refresh.

### Browser rendering and selections

`internal/markup` routes Markdown to the Goldmark-based `internal/markdown`
renderer. For existing HTML it emits passive structure without trusting source
attributes or active content. Neither source nor discussion can supply
executable HTML or load remote resources. Raw HTML in comments is literal text.

Visible runs that match source carry their starting byte offsets. The browser
converts [selection endpoints](decisions/0003-rendered-coordinates.md) within
those runs from DOM offsets to UTF-8 bytes, then slices the original source,
not the visible string. This distinguishes repeated passages and preserves
intervening syntax. Uncertain endpoints such as decoded entities aren't
rounded. Attached ranges can project back onto mapped text. Unplaced threads
remain in the margin.

[Illustrated Markdown](../guides/diagrams-and-images.md) adds drawings and
syntax colors to browser snapshots and standalone HTML, not source-only
responses or discussion bodies. The [terminal](#interactive-terminal) draws
from Markdown itself. Neither client treats generated labels as selection
endpoints. A discussion on a statement points to its original source even
when collapsed.

### Image access

Only an explicit single-file grant supplies image evidence. Validate and
snapshot the named files before use. A Markdown image can select an exact
name from that snapshot, never trigger a file read or network request. All
document readers can see matching images under the existing access checks.
[Source-only and article-reuse snapshots](../reference/http-api.md#read-a-snapshot)
retain the same inventory and referenced image evidence without image bytes
or a grant listing. There's no file route.

Replacing an image doesn't change the launch snapshot or Markdown revision.
Neither a saved target, presentation registration, nor archive inventory
grants access on the next launch.

### Access boundary

Open HTTP is unauthenticated and loopback only. Browser-origin and host
checks, bounded JSON requests, and a restrictive content security policy
limit exposure to other websites, not to programs that can reach the port.
[Protected HTTPS](../reference/http-api.md#access-boundary) checks identity
on every operation, including idle subscriptions. An authenticated name is
not by itself proof of message ownership.

A protected presentation reuses human HTTPS authentication but accepts
only reader or commenter accounts for its bound review. Browser writes
are batches and, with explicit permission, finish. Exact retries require
the same credential and HTTPS authority, not just the same name. The
agent still reads local deliveries and replies through its local binding.

For protected human messages the server records a private ownership tag
keyed to the credential, account, and HTTPS authority and bound to the document
and message. A commenter needs matching proof to change an ordinary message.
An editor can moderate ordinary messages, including agent contributions,
without that proof. No snapshot discloses the proof. Filesystem writers
aren't bound by these checks.

[Agent grants](../guides/sharing.md#give-an-agent-access) are separate from
human accounts and bind bearer credentials to initialized review IDs. Check
the actual review before disclosure and again for locked writes. Open HTTP
and all remote agents lack source-write permission. Only an explicitly
authorized human HTTPS editor can accept a guarded proposal remotely. This
doesn't provide a general source-edit API.

## Workspace boundary

[Workspace mode](../guides/workspaces.md) is explicit. Single-file interfaces
don't look for configuration or redirect sidecar access. `internal/project`
reads an owner-approved list of document IDs and root-relative names, with
exclusions taking priority. `internal/workspace` lets clients query the local
project or authorized session and bind operations to a specific ID. There's
no shared current document. See the [workspace HTTP API](../reference/http-api.md#workspace-http-api)
for routing, scope, and response checks.

### Discovery and navigation

Filter configured IDs before opening individual documents. `internal/catalog`
derives counts, search results, and combined open work from current visible
reviews one at a time. It doesn't store an index or promise a simultaneous
snapshot across files. Each match has an ID-based destination. The client
resolves it against a fresh authorized view before navigating. A workspace
configuration change requires reopening. A broken document affects that
binding, not the login or the rest of the tree.

### Storage and publication

`internal/boundfs` checks directory components under the selected root without
following links. It revalidates identities during reads, locking, and publication.
The review store checks both possible storage locations and the configured
document ID, including for human reads and locked writes.

When source and review live in different directories, take distinct cooperating
directory locks in stable order. Stage each file beside its destination and
keep the acceptance journal beside the review. An explicit [storage move](../guides/workspaces.md#move-review-storage)
copies exact verified bytes durably before removing the original. It doesn't
create an extra source copy, change the review schema, or automatically
reconcile competing files.

## Personal review state

Search reads one current projection. Source hits are revision-relative UTF-8
ranges. Thread hits use stable IDs and current placement, not a second attempt
at quote relocation. Browser and terminal navigation operate on their own
snapshots. CLI and MCP don't read interactive search history, visits, or drafts.

[Personal preferences and draft recovery](../reference/configuration.md#reading-preferences)
are separate from the source and sidecar:

- A visit acknowledges a particular thread state, not future replies.
- An open-session draft binds the server instance, target, reviewer, and
  review identity, even after initialization. The local terminal uses file
  location rather than a content digest alone. An empty review ID is distinct
  from a subsequently initialized review. Protected drafts and visits stay in memory.
- [Presentation drafts](../reference/configuration.md#presentation-draft-recovery)
  start in memory, separate from ordinary drafts. Optional authenticated
  encryption binds a checkpoint to its draft, generation, reviewer,
  presentation, and document. A browser transaction or locked terminal
  write compares generations before replacement or removal. The reviewer
  keeps the random code, not the client store. A new listener requires
  trusted readiness and deliberate confirmation, never adoption by URL.

An encrypted checkpoint distinguishes unfinished answers from the queued
values they would replace. It preserves invalid intermediate input for
correction. For editable work recheck every selection, question definition,
reply guard, and note. For uncertain work keep the original intent and
cursor lower bound frozen.
With recovery enabled, save them **before** transmission. The browser pins
a key and reuses sealed bytes on that listener. The terminal checks and
submits on one connection per attempt. Only an explicit retry reconciles
a lost receipt. An event or a snapshot can't clear the checkpoint.

## Interactive terminal

`internal/tui` uses the same Markdown renderer as the browser for a
[keyboard-driven review](../guides/terminal.md#terminal-review). A visible
grapheme or tab has a display width and, where known, a half-open interval
of source bytes. The cursor selects whole cells, not individual screen columns.
A selection extends from the first cell's start through the last cell's end,
preserving intervening syntax without inserting line breaks at screen wraps.
Raw mode exposes Markdown syntax. Neither view passes through untrusted
terminal controls.

- **Drawings.** Terminal layout uses passive Markdown structure, syntax spans,
  and parsed Mermaid diagrams. Limits apply per block and across the document.
  Show the reason and complete source rather than a partial drawing. A
  generated row can identify a fence for navigation without supplying text
  offsets. Revealing a hidden source hit or mark uses its actual byte range.
  The [artifact inventory](#artifact-identity-and-source-evidence), not a cell,
  identifies a node, relationship, or image region.
- **Images.** [Previews](../guides/diagrams-and-images.md#terminal-image-previews)
  use ordinary colored Unicode cells sampled from the explicitly granted local
  launch snapshot. Never reopen references, download images, or issue terminal
  graphics commands. Hiding previews only changes the view. Connected terminals
  can verify a region from listener evidence without receiving the picture.
  Coordinates always refer to the oriented original, not a thumbnail.
- **Refresh and editing.** Local file changes and session events both trigger
  snapshot refreshes. Drafts stay separate from their selected range or thread.
  A revision or instance change requires a fresh target before posting. For
  a local path, a reviewer can hand the terminal to an external editor at the
  source line. doct doesn't run a shell or treat a remote name as a local path.

## Vim review

The opt-in [Vim plugin](../integrations/vim.md) is a local CLI client,
independent of terminal handoff and `doct edit`. Explicit commands run a
trusted executable with separate arguments. Filenames, discussion text, and
diagnostics are data. Before returning or sending, check the original saved
buffer against disk and the inspected review. Map only an attached current
UTF-8 byte offset to an exact line and byte column, accounting for line endings.
Don't relocate by searching the buffer.

Drafts stay in memory. Only explicit submission sends the text over stdin
with the inspected revision and guard. A rejected or uncertain send leaves
the draft for inspection, not automatic replay. The plugin doesn't save
Markdown, record checkpoints, or load project configuration.

## Distribution

Starting with v0.25.0, [versioned Go module installation](../getting-started/installation.md)
is the only release distribution method. The public Go module proxy
provides the tagged source, and Go verifies module checksums against its
checksum database. The installed version comes from Go's embedded main
module metadata. Local reviews can run offline without the Go toolchain.

[Publication](../../CONTRIBUTING.md#publish-a-release) is separate from CI.
The designated publisher tags the exact `main` commit after the three
required jobs pass in one push attempt, then verifies a clean public
install and checks that it works offline. GitHub releases have no custom
assets. Prior [Linux](../getting-started/linux.md) and
[macOS](../getting-started/macos.md) downloads remain unchanged.
