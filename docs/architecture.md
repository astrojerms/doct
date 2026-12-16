# Architecture

## Current boundary

`cmd/doct` handles the command line and output. `internal/document` reads one local UTF-8 file and derives its revision from the original bytes. The revision identifies content, not a file's identity or its history. Reading needs no parser, sidecar, server or initialization.

`internal/anchor` selects [exact source bytes](decisions/0002-source-anchors.md) in Markdown or HTML. It records the revision, quote, start and, where useful, a digest of the quote with bounded surrounding context. `internal/session` computes placement against the current snapshot for each result. It never replaces the stored selection with an inferred move.

`internal/review` stores a [discussion sidecar](decisions/0001-markdown-and-discussions.md) at `PATH.doct.json`. A document ID identifies the review across edits. A highlight starts a thread with no messages. Resolution and deliberate highlight removal are independent of placement. Reattaching a text thread restores the mark and replaces the anchor but preserves the first quote, status and discussion. The [CLI and JSON interface](../README.md#review-commands) expose these operations without a server.

### Artifact identity and source evidence

`internal/artifact` indexes the same Markdown constructs and supported diagram elements used for display. Given the same source and admitted image evidence, [discovery](agent-review.md#ask-about-an-artifact) and placement don't depend on a browser, HTML or current drawing geometry. Use a bounded inventory in source order, not one scan per thread. Don't establish uniqueness from a truncated prefix. HTML input and discussion markup don't define artifacts.

An artifact thread retains both its exact original `anchor` and an immutable `target`. A whole object quotes the construct, a member its defining statement or identifying use, and a region the Markdown image syntax. Two regions or two edges can share the same bytes. Keep these fields distinct:

- `target.kind` is `artifact`, `node`, `edge`, `participant` or `region`. `artifact: {kind, key}` identifies the parent. Diagram members add `element`. Use [authored names](rich-documents.md#keep-selections-distinct) or unique structural evidence, never an occurrence, screen position or caption. Require a compatible unique parent before resolving a member.
- Regions add `image: {path, sha256}` for the original admitted bytes and `rect: {x, y, width, height}` in integer ten-thousandths of the oriented image. Positive area must fit inside the image. The Markdown revision doesn't cover the image. Whole-reference discussions don't require verified bytes.
- Resolve against the original choice each time. Only `attached` supplies current source offsets; don't derive the end from the original quote. `ambiguous` and `detached` include a reason, not an approximate range. Never fall back to text matching. An attached artifact mark points to the current object, not to text in its statement. Replies and assignments are independent of placement; reattachment, requests and proposals are text-only.

### Current discussion and retained history

Reads never migrate a review. The first managed change (including explicit reattachment) or protected message ownership record needs at least version 2. A review request, response or remote agent attribution needs at least version 3. A [submitted batch or finish](#presentation-delivery) requires at least version 4; publishing an artifact discussion requires version 5, immediately or in a batch. Discovery, starting a presentation and drafting don't upgrade a review. Upgrade in the same write and never downgrade, even after purge. Old clients, including v0.12.0 for v5, must reject unsupported versions: dropping an unknown field could lose history, attribution or the selection.

Validate typed selections and original evidence in retained as well as visible threads. The selection is part of the whole-thread guard and history, not a cache of the current placement. A missing object in today's document is a placement outcome, not a reason to discard the thread. A malformed stored selection is an invalid review.

Inspection starts from the current discussion, not a copy of the entire sidecar. A withdrawn message keeps its position and identity with `deleted: true` and an empty body. An edited message retains its original author and creation time alongside `edited_by` and `edited_at`. A thread with `unhighlighted: true` can still be attached. A deleted thread leaves an ID and time in order; the discussion itself moves to private recovery. Hidden threads cannot have pending proposals. Visible threads expose per-target `controls`; authorized `trash` entries identify deleted threads without their contents.

Private history separates ordered action evidence from the data needed for undo. Undo restores the immediately preceding state on one target, not a whole-file snapshot. It cannot serve as redo or unlock earlier undo actions. Prior revisions can remain even after undo. [Purge](../README.md#purge-retained-content) removes the selected recovery payloads, not the evidence needed to reject incompatible histories. A retired thread retains non-content evidence such as IDs, times, digests and final proposal decisions. Digests are not encryption; predictable text may be guessable.

### Local discussion references

A [GitHub reference](github.md#reference-format) identifies a selection, not a snapshot of its messages. `internal/review` binds the `document_id`, exact Markdown revision and selected thread using three SHA-256 digests. The last covers the thread ID, original quote, stored anchor and complete typed target. Equal source bytes alone can't distinguish a replacement review, a different occurrence or two rectangles on one image.

`reference` and `follow` use an explicit local Markdown file and its initialized adjacent sidecar. Match a visible selection before returning the same current detail as `thread`. New replies or resolution don't break the reference; a different revision or selection does. No path lookup from the token, image grant, history retrieval or GitHub request. A digest can confirm guesses, not prove authorship or grant access. Live message links and workspace fragments retain their own scopes.

## Local writes

A caller can guard a write with a Markdown revision. This cannot detect two replies racing without changing a single Markdown byte. Cooperating doct writers take an advisory lock on the containing directory and reload the latest review under lock. Locking only the sidecar would not protect its replacement. The writer validates the update, prepares a private temporary file in the same directory, rechecks the Markdown revision and publishes by atomic rename.

For discussion management, the caller supplies a target ID and opaque guard from the inspected view. Check them under the same lock. Guards bind review identity, target state and action history. Undoing an edit or reattaching a thread back to the same passage does not restore an earlier guard. A whole-thread guard covers its messages, mark, anchor, status, assignment and proposals. Status and assignment remain ordinary version 1 fields: guards compare their current values, not intervening changes that returned them to those values. Undo names the specific action as well. A guard is a precondition, not a permission: authorization is checked separately.

This serializes even unrelated reviews in that directory. It requires a [supported local filesystem](../README.md#storage-and-safety) and cannot prevent a save by another editor after the check. The two files are not a transaction.

A [guarded local reply](editor.md#guard-a-local-reply) checks both the displayed revision and the inspected whole-thread guard under that lock. A discussion reference can't replace either: the reference survives a reply, the guard doesn't. This form alone accepts a body on stdin. Neither the CLI options nor the reference add an HTTP, workspace or MCP operation.

### Local Markdown revisions

[Source history](revision-history.md) is separate from discussion recovery. A revision identifies exact Markdown bytes. An entry ID identifies one observation, including any captured images. A review ID alone cannot locate it: `internal/revision` checks the absolute source path, containing directory identity and adjacent `document_id` against a private per-user store. Reopening after an external rename-on-save can recover the same history; a pending write also checks the particular source file it observed, even on identical bytes.

An explicit checkpoint, changed editor save, confirmed change on restore or source replacement during sync records versions. Keep Markdown and only the referenced, granted original images, never a review snapshot. Sync captures no images. Compare each side using the same current visible review, placing its selections independently. Historical comparisons verify captured bytes without opening the old paths. Restore instead previews the chosen Markdown with **current** grants. The standalone comparison is a separate passive copy, not a history endpoint.

An editor holds the draft and its starting evidence in memory. Restore confirmation binds the preview to the file, revision, review, chosen entry and image evidence, not unrelated replies. Recheck these preconditions and actual write authority under the directory lock, refusing pending acceptance recovery. Retain the outgoing version before replacing Markdown by rename with the original permission bits. Leave the review untouched. Private history and source cannot commit atomically: an [interrupted change](revision-history.md#interrupted-writes) must not count as a successful result just because the bytes match.

### Returning a private checkout

[Offline sync](offline-sync.md) reconciles one private working pair with one initialized adjacent Markdown review. `internal/offline` keeps a separate checkout identity, original hub path, directory identity, review ID and last agreed Markdown and shareable review. A trusted owner can move the complete checkout **between** exchanges. Neither a copied sidecar nor a session credential establishes this relationship. Check local authority and both explicit paths before disclosure or publication. No server, MCP or workspace operation grants sync access.

Preview compares exact lines, including terminators, and asks about overlapping or ambiguous edits. `internal/review` reconciles discussion identities against the shared starting point, separately comparing status and assignment. Preserve independent additions and original anchors, not a guess at new placement. Validate current hub moderation and decisions before exposing alternatives. Refresh the sharing copy without exporting hub recovery or writing a stripped review back over private history. The private base can still contain earlier visible plaintext. No new shared sidecar version is required.

The plan binds the starting point, checkout and exact files at both ends, including file identities. A private deferral remembers only that plan, without advancing the base. Recompute under ordered directory locks and require a choice per current conflict before publishing. Preflight both private histories. Retain outgoing Markdown and record the result separately at each changed location. Even if the files already agree on a **new** result, apply must advance the base for later reversals.

Publication is restartable, not atomic across files. `PATH.doct.txn` distinguishes pending sync from acceptance and blocks competing writes. [Explicit recovery](offline-sync.md#recover-after-interruption) checks both pairs and private evidence before finishing remaining steps. A verified intervening external save instead requires fresh comparison; matching Markdown alone never proves completion. Readers can see intermediate files and advisory locking cannot prevent an independent editor save after a check.

## Agent review

Assignments and suggestions live on threads in all versions. The [inbox](agent-review.md#assignment-and-mentions) matches visible open discussions by current assignment or mention. Notifications also identify addressed requests, answers to the reviewer's own questions and replies in discussions they participated in. Derive both from current data, not a delivery history. Neither grants authority.

An explicit request is a message with `request: {to, revision, start, quote}`. Its ID identifies the request. One later message in the same thread can carry `response: {request_id, outcome}` with `complete` or `approve`. Their bodies hold the question and evidence. Both messages are immutable; hiding, restoring or purging their entire thread remains possible. Remote agent contributions carry `agent: true` on the message or suggestion. This label in a shared file isn't a credential or signature.

Check the addressed handle, source revision, current placement and uniqueness of the answer under the write lock. With current guards an identical retry by the same responder and actor kind returns the prior answer; different evidence or outcome conflicts. Neither answering nor resolving changes a proposal. Summaries derive current, outstanding and stale reviews and pending proposals from the visible snapshot. A mismatched revision or a discussion no longer at the reviewed start and quote makes the review stale.

A suggestion snapshots the currently located passage with a new anchor. Reattaching, relocating or unmarking the thread never changes the suggestion. Only explicit acceptance applies a suggestion. Require the exact revision and bytes **and** the thread currently attached to that same range. Reattaching to another copy on unchanged source doesn't authorize either copy.

Acceptance holds the same directory lock across two atomic replacements, Markdown first and then review. A temporary recovery record at `PATH.doct.txn` guards against confusing an interrupted operation with an unrelated edit. Readers can observe the intermediate state. See [interrupted acceptance](agent-review.md#interrupted-acceptance) for recovery and filesystem limits.

`internal/insight` uses Goldmark heading boundaries to read a section with its descendants, but splits change records at **every** heading to avoid resending nested content. A portable cursor lets another process compare source and discussion snapshots, including placement, without a database. A watch emits differences, not every intervening edit.

`internal/agentops` shares operations between the CLI and `internal/mcp`. The [stdio server](agent-review.md#connect-an-mcp-client) binds one local file and display handle or a protected HTTPS review and verified agent identity. Tool discovery and calls enforce the launch role and, remotely, the current grant. This isn't a sandbox. Only local MCP editors can moderate or decide proposals. Neither HTTP nor MCP authorizes purge.

## Presentation delivery

A [presentation](conversational-reviews.md) has three independent lifetimes: the foreground listener, the conversation from first send through finish, and the retained files. `internal/presentation` records the binding in private per-user storage. Each `present` creates a new `review_id`, even for the same `document_id`. A file normally keeps its adjacent review; stdin and explicit temporary copies get a managed source and sidecar. A per-presentation lock excludes a competing server or lifecycle change. Resume checks the directory, regular files and document identity, not the previous revision: a normal editor save can replace the Markdown. It retains the presentation ID but issues a new live `instance`.

Archive changes local metadata only. Promotion publishes the inactive temporary pair together in a new directory without overwriting a destination, preserving the original until the new files and binding are durable. Only explicit cleanup can discard verified inactive, archived temporary data. The registry, host task and processed position aren't portable review data.

The version 4 sidecar adds append-only `deliveries`, not a second queue file. Under the same lock as an ordinary discussion write, check the binding and every exact target, then publish all new threads and the delivery in **one** replacement. Finish is a separate delivery that closes just that presentation to further batches. It doesn't resolve threads, approve edits or prevent ordinary discussion.

- Each record identifies the presentation, a client `submission_id`, consecutive `cursor` starting at 1 within that presentation, reviewer, reviewed revision and request digest. It carries either `finish: true` or an optional permanent shared `note` and ordered `items`. Each item identifies the thread and opening message, original byte start, section ID and section start. Never duplicate a body, quote or heading here.
- In v5 each artifact item adds `target_digest`, a SHA-256 binding of the original structured selection, reviewed revision, start and quote. Verify against the original thread while available, including in recovery. Keep only non-content evidence of a purged selection. The request digest covers the ordered choices, so swapping two regions on identical source isn't an identical retry.
- [Feedback](conversational-reviews.md#feedback-format) combines the thread's first quote and the original coordinates with the **current visible** opener. Withdrawn openers and hidden threads disappear, not the submission, even after purge. A changed revision or placement marks feedback stale. Only derive a heading from the matching revision. Limit its preview to 512 UTF-8 bytes, cutting between code points and including the ellipsis in that limit. Keep exact section IDs, offsets, quotes and bodies. Bound `document_id` to 256 bytes when admitting a presentation.
- Local CLI and explicitly [bound stdio MCP](agent-review.md#receive-a-review) can poll without the listener. Recheck the actual binding before disclosure and while waiting. Only the host resumes the task and stores its last processed cursor. Neither a snapshot comparison nor a server-sent invalidation can reconstruct submission boundaries.
- Project the visible artifact's original `target` separately from `current_revision`, `location` and available source previews. A moved member may still attach on a stale revision. Without its matching grant a region is stale even on unchanged source. Listener streams use their launch snapshots; a separate CLI poll or bound MCP launch must grant its own images for an in-place review.

## Sharing copies and merging reviews

`internal/portable` packages the original document and selected relative files, not rendered content. A version 1 ZIP manifest identifies the document, assets and presence of the sidecar. The optional review is an editable sharing copy with recovery payloads stripped and that removal recorded for merge, not a backup. Active messages can keep opaque ownership tags, never authentication keys. Unpacking checks the inventory, path and size limits and validates any review before publishing a new directory. `internal/exporthtml` instead produces a [standalone reading copy](sharing.md#export-a-reading-copy) from the passive preview, with a snapshot of projected discussions only on request.

The [Git driver](sharing.md#merge-sidecars-with-git) uses `internal/review` to reconcile histories from one shared document ID. It preserves independent additions by ID and compares mutable fields to their common base. A thread anchor is one choice, not a set of independently mergeable offsets, revision and quote. Suggestion targets are immutable. Only the current-side file is replaced on a clean merge. Document content and current placements are outside the driver.

An artifact selection and its original evidence are immutable across branches. Compare by value, without opening the Markdown or image; a changed target conflicts even if the quote didn't change. Preserve delivery bindings. Sharing an editable review doesn't change the archive version or grant image access. Hidden selections don't travel in recovery data; visible ones can disclose old names, paths and guessable hashes.

For managed changes each side must extend the common base with coherent per-target transitions. The driver compares action lineage, not wall-clock timestamps, and rejects direct rewrites, missing evidence and incompatible actions. A compatible older branch cannot supply recovery payloads discarded by the newer one. The driver does not authenticate a fully fabricated but internally consistent history. Git can also bypass it, for example on a fast-forward.

## Live review

`internal/session` routes the [review commands](../README.md#review-commands) and interactive terminal actions to a local path or a session URL. `internal/server` exposes these operations for one document and serves the embedded browser client. The sidecar remains authoritative even while the server runs. Local clients can participate without connecting.

| Endpoint | Contract |
| --- | --- |
| `GET /api/document` | Snapshot with basename `path`, `instance`, `revision`, `document_id`, exact source in `markdown`, optional `artifacts`, rendered `html` when present and visible `threads` with locations and `controls`. May include content-free `trash` controls. Authenticated snapshots add `actor` with `name`, `role` and, where applicable, `agent` or `source_write`. |
| `POST /api/threads` | JSON `op` (`init`, `highlight`, `comment`, `reply`, `resolve`, `reopen`, `reattach` or a guarded action below), required `revision`, `instance` and operation-specific fields. Returns `document_id`, `revision` and any affected visible `thread`. Request errors include `error`; stale writes return 409. |
| `GET /api/events` | Server-sent events on connection and when source or review content changes, including external saves. |
| `POST /api/presence` | [Opt-in participation](#live-presence) in this listener and document only. No review mutation or event. |
| `POST /api/login` | Protected browser: same-origin JSON with `token`. Returns `name` and `role` and sets an opaque session cookie. |
| `POST /api/logout` | Protected browser: same-origin JSON with the current `instance` to guard against a changed login (optional). Revokes the cookie's session and closes its streams. |

Each server start gets fresh opaque `instance` identifiers. Each protected credential and each browser login has its own instance. The browser and interactive terminal send the displayed instance with writes so that a replacement session rejects them with 409 even if the document is identical. This guard is not authentication.

For `comment` and `reply`, the browser and terminal send `expected_document_id` from the snapshot, including `""` if uninitialized. The writer compares it under lock before initializing or modifying the review. A replacement sidecar can reuse a thread ID and source revision; a mismatched review ID still returns 409. Omitting this field preserves previous behavior on ordinary comments and replies. Collaboration operations below require it. A non-string, `null` or use on an unrelated operation returns 400. The local terminal uses the same locked check.

An immediate artifact `comment` takes `target` **instead of** `quote` and `start`. Require `body`, `revision`, `expected_document_id` and live `instance` even on open HTTP. Recheck permission, binding, source and selection under lock before deriving the anchor. No other immediate action accepts `target`. In a [private submission](#presentation-api), each typed item instead carries `target` **alongside** `start`, `quote` and `body`. Check that the derived selection matches those bytes before publishing any item.

`GET /api/document` includes [summary and notification groups](agent-review.md#summary-and-notifications). For `inbox` (thread IDs) and `notifications`, protected snapshots use the authenticated name; open sessions can supply a `Doct-Reviewer` request header with the desired handle. An unusable handle yields empty personal lists. Don't put credentials or personal filters in the URL.

Single-document browser snapshots return an opaque `Doct-Article` header bound to `instance`, `document_id`, `path` and `revision`. A browser holding that article can send the value back in a single `Doct-Article` request header. Only an exact match skips rendering and omits `html`; the response is still a fresh, authorized `200` snapshot with source, discussion and controls. The header is not a credential. `Doct-View: source` and workspace snapshots don't use it.

For each collaboration write, supply the displayed `revision`, `instance`, `expected_document_id`, target `id` and the **whole thread** `guard` (`thread.controls[0].guard`), even for a request or suggestion ID. Inspect the latest view before choosing an action. The authenticated actor supplies protected authorship. On open HTTP, include `author` for `request`, `complete`, `approve` and `suggest`.

| `op` | `id` | Other fields |
| --- | --- | --- |
| `assign`, `unassign` | Thread | `assignee` for `assign` only |
| `request` | Thread | `assignee` (recipient), `body` (question) |
| `complete`, `approve` | Request message | `body` (evidence); `revision` must be the requested revision |
| `suggest` | Thread | `replacement` (empty string proposes deletion) |
| `accept`, `reject` | Suggestion | None; never submit replacement text or a patch to apply |

`GET /api/document` can include `comment_html` keyed by visible, non-withdrawn message ID. The server renders the current Markdown body, not HTML fields from review data. This passive formatting is for display only; edit the original `body`. Discussion markup is not a source selection surface.

Only open requests for the original operations (`init` through `reattach`, excluding artifact comments) can omit `instance`. For `edit`, `delete`, `unhighlight`, `delete-thread` and `undo`, send the displayed `instance`, source `revision`, target `id` and its `guard` even on loopback. Include `body` only for `edit` and the control's `undo` action ID only for `undo`. Do not send an author for these operations. Refresh after success, including after deletion when no visible thread is returned. The API has no purge operation.

Events tell clients to fetch a fresh snapshot. They are neither durable nor a log of individual edits. Reconnecting recovers current state even if several changes were missed. Repeating a write after a lost response could duplicate a message, so clients must inspect the review first.

`internal/markup` routes Markdown to the Goldmark-based `internal/markdown` renderer. For existing HTML it emits passive structure without trusting source attributes or active content. Visible runs that match the source carry their starting byte offsets. The browser converts [selection endpoints](decisions/0003-rendered-coordinates.md) within those runs from DOM offsets to UTF-8 bytes, then slices the original source, not the visible string. This distinguishes repeated passages and preserves intervening syntax. Uncertain endpoints such as decoded entities are not rounded. Attached ranges can be projected back onto mapped text; unplaced threads remain in the margin.

[Illustrated Markdown](rich-documents.md) adds drawings and syntax colors to browser snapshots and standalone HTML, not source-only responses or discussion bodies. The [terminal](#interactive-terminal) draws from the Markdown itself. Neither client treats generated labels as selection endpoints. A discussion on a statement points to its original source even when collapsed.

Only an explicit single-file grant supplies image evidence. Validate and snapshot the named files before use. A Markdown image can select an exact name from that snapshot, never trigger a file read or network request. All document readers can see matching images under the existing access checks. Source-only and article-reuse snapshots retain the same inventory and referenced image evidence without image bytes or a grant listing. There is no file route. Replacing an image doesn't change the snapshot or Markdown revision. Neither a saved target, a presentation registration nor an archive inventory grants access on the next launch.

### Live presence

[Browser and live terminal reviewers](offline-sync.md#see-whos-here) explicitly join before seeing a list. Use uncached JSON (`application/json`, at most 4,096 request bytes) with `op`, displayed `instance` and `document_id` (even `""` before initialization). Bind to the actual review and current human authority, not source revision. Ordinary saves can refresh the review without replacing participation; first initialization, listener replacement or loss of access invalidates the old binding.

- `join`: supply `name` on open HTTP (1–256 UTF-8 bytes, no surrounding whitespace, control characters, bidi controls or line/paragraph separators). On HTTPS supply `expected_actor` from the snapshot as a precondition; derive identity from the authenticated session. Human readers can join; agent grants cannot.
- `refresh` and `leave`: supply only the additional `lease` returned to this client, not a name or actor. Keep it private and volatile, separate even between tabs with the same login. Recheck authorization and scope while idle. An expired, departed or revoked lease cannot renew.
- Success returns `instance` and `document_id`. Join and refresh also return `lease` and `participants` with `name` and `self` only. Open entries represent unverified clients, protected entries distinct accounts. Never cache or truncate lists. Stale participation returns 409; at capacity a new join returns 429 without affecting ordinary review.

Renew on a timer, not user input. Expire after 60 seconds without successful contact. An unavailable list isn't an empty list. Reconnect only still-current participation; never transfer consent between openings, identities or documents. Keep attendance out of snapshots, event streams, deliveries, personal storage and shared files. Changes don't reload a document, move focus or advance unread state.

### Presentation API

Only `present` and `resume` add `presentation: {review_id, title, author, finished, cursor}` to `GET /api/document`. Here `author` is the presenter and `cursor` is zero before the first delivery. Keep the absolute path in local readiness output, never the HTTP snapshot. The existing `/api/threads` operations remain immediate and independent.

[`POST /api/review`](conversational-reviews.md#live-client-wire) takes one batch or one explicit finish. The client binds an immutable request to a `submission_id` before sending. Match the receipt to that request and live instance before clearing work. Under a valid binding a deliberate identical retry returns the committed receipt, even if the source subsequently changed. It doesn't publish again. Changed intent under that ID conflicts. This guarantee does **not** cover ordinary replies or suggestions.

A browser fetch can reach a replacement listener even after a successful check at the same address. The browser pins `presentation.submission_key` from the first rendered snapshot and uses Web Crypto to encrypt the JSON submission for that listener. It posts the sealed bytes as `application/octet-stream`, retaining them only in memory for deliberate retries. No plaintext fallback. The terminal and public JSON API don't use this envelope. This protects against port reuse, not an untrusted initial page or local access to the open review.

Open loopback only: no authenticated attribution, source writes, session administration or feedback polling through this API.

### Access boundary

Open HTTP is loopback-only and unauthenticated. Host and browser-origin checks, bounded JSON requests and a restrictive content security policy limit exposure to other websites. Neither source nor discussion can supply executable HTML or load remote resources. Raw HTML in comments is literal text. These controls do not protect against other users or programs with access to the open port.

For ordinary protected human messages the server records a private ownership tag keyed to the credential, account and HTTPS authority and bound to the document and message. No credential or proof is returned in a snapshot. A human commenter needs matching proof to change an ordinary message and cannot undo someone else's moderation. An editor can moderate ordinary messages, including agent contributions, without that proof. These checks do not constrain writers with filesystem access or authenticate a historical display name.

[Protected sessions](sharing.md#invite-reviewers-over-https) require direct HTTPS and a private access file, even on loopback. The advertised host must match the certificate, and the server checks the request authority and browser origin without relying on forwarded headers. Protected requests do not accept query strings. Browser login and cookie-based writes require same-origin JSON. A Secure, HttpOnly, SameSite=Strict host-only cookie identifies an in-memory session, not a token. An expired, replaced or revoked browser session cannot retain an event stream. A restart invalidates browser sessions.

CLI, terminal and remote MCP clients use `Authorization: Bearer` only for the configured HTTPS origin, including on event streams. Don't combine the bearer header and session cookie. The server checks access on every protected operation: missing, conflicting or invalid credentials return 401, disallowed operations 403. A temporarily unavailable source blocks access to data but doesn't prevent a human signing in or out. Protected contributions use the authenticated name; an open session requires an explicit display author instead. Open HTTP has no source writes. Only a named HTTPS human editor with explicit `source_write: true` may accept a guarded proposal remotely. That does not add a general source-edit API.

[Agent grants](sharing.md#give-an-agent-access) are separate from human accounts. They require bearer authentication and match the initialized `document_id` on the served file **at startup and at use**. Check the loaded review before disclosure and again for locked writes. No agent browser login, moderation or source-write permission. Subscriptions also recheck access while idle. A detected change to the private access file invalidates protected access, sessions and streams until restart; new credentials don't take effect in the running server.

## Workspace boundary

[Workspace mode](workspaces.md) is explicit. The single-file interfaces above don't look for configuration or redirect sidecar access. `internal/project` reads an owner-approved list of document IDs and root-relative names, with exclusions taking priority. `internal/workspace` gives clients one way to query the local project or the authorized session and bind operations to a specific ID. There is no shared current document.

Filter the configured IDs before opening individual documents. `internal/catalog` derives counts, search results and combined open work from current visible reviews, one at a time. It doesn't store an index or promise a simultaneous snapshot across files. A match has an ID-based destination; the client resolves it again against a fresh authorized view before navigation. Changing the workspace file requires reopening. A broken document affects that binding, not the login or the rest of the tree.

File access goes through checked directories under the selected root. `internal/boundfs` checks components without following links and revalidates identities during reads, locking and publication. The review store checks both possible locations and the configured document ID even for human reads and locked writes. Source and review can live in different directories: take distinct cooperating directory locks in stable order, stage each file beside its destination and keep the acceptance journal beside the review. An explicit [storage move](workspaces.md#move-review-storage) copies exact verified bytes durably before removing the original. No extra source copy, new review schema or automatic reconciliation.

### Workspace HTTP API

Use the origin root for the browser, login and logout as above. Human `documents` and agent `grants` in the private access file restrict the project independently of any client selection. Scope the actor and role to each document. A request can narrow this set but never widen it.

| Endpoint | Contract |
| --- | --- |
| `GET /api/workspace` | Current tree, equivalent to the `list` query. |
| `POST /api/workspace` | JSON `op` of `list`, `search` or `inbox`. Optional nonempty `allow` array of document IDs, applied before reading. Search accepts `query`, `author`, `assignee`, `status`; inbox uses `as` on open HTTP and the authenticated handle on HTTPS. Both support `offset`. Returns the [workspace result](workspaces.md#find-open-work) and live `instance`. |
| `GET /d/ID/api/document` | Existing snapshot with the exact `document_id`, relative `path`, `instance` and, for a protected review, its `actor`. `Doct-View: source` omits browser-specific rendering. |
| `POST /d/ID/api/threads` | Existing JSON operation with **additional** `document_id` matching the route. Require `revision` and `instance` even on open HTTP. Keep `expected_document_id` and the other per-operation preconditions above; no `init` or `purge`. Success identifies `document_id`, `path`, `revision` and `instance`. |
| `POST /d/ID/api/presence` | [Live presence](#live-presence) with `document_id` matching the selected route. No project-wide list. Leave on switch and discard late responses. |
| `GET /d/ID/api/events` | Server-sent data events containing JSON `document_id` and `instance`. Check both before refreshing the snapshot. Reauthorize even idle streams. |

Use canonical literal IDs in routes, not paths or escaped alternatives. No URL query strings. An invalid request returns 400, invalid credentials 401, a forbidden action 403, an unavailable or unauthorized document 404 and a stale write 409. Recheck the live instance, actor, scope and actual document before disclosure and before committing a mutation. Never apply a delayed result from another binding to the current view. Finishing a committed decision after the source rename is separate from authorizing the response.

## Personal review state

Search reads one current projection. Source hits are revision-relative UTF-8 ranges; thread hits refer to stable IDs and current placement, not a second attempt at quote relocation. Browser and terminal navigation operate on their own snapshots. The CLI and MCP don't read interactive search history, visits or drafts.

[Personal preferences and draft recovery](../README.md#reading-preferences) are separate from review data. A visit acknowledges a particular thread state, not future replies. Every stored open-session draft is scoped to the server instance as well as the target, reviewer and review identity, even after initialization. The local terminal uses the file location rather than a content digest alone. Before initialization an empty review ID is distinct from a subsequently initialized review. Protected draft and visit state is volatile. Personal state never changes the source or sidecar.

[Unsent presentation feedback](../README.md#send-a-review) is never a saved draft. The queue, cover note and composition stay only in client memory, scoped to reviewer, presentation, document and live instance. Live refresh preserves the work but a changed source requires explicit reselection. A replacement identity cannot inherit it.

## Interactive terminal

`internal/tui` presents the document and its discussion in a [keyboard-driven review](../README.md#terminal-review). It uses the same Markdown renderer as the browser. A visible grapheme or tab has a display width and, where known, a half-open interval of source bytes. The cursor selects whole cells, not individual screen columns. A selection spans the first cell's start through the last cell's end, preserving intervening source syntax but not inserting line breaks at screen wraps. Raw mode exposes Markdown syntax. Neither view passes through untrusted terminal controls.

Use the passive Markdown structure, syntax spans and parsed Mermaid diagrams for terminal layout. Bound drawings both per block and across the document. Show the reason and complete source rather than a partial drawing. A generated row can identify a fence for navigation without supplying any text offsets for selection. Revealing a hidden source hit or text mark uses its actual byte range. The [artifact inventory](#artifact-identity-and-source-evidence), not a cell, identifies a node, relationship or image region.

[Image previews](rich-documents.md#terminal-image-previews) use ordinary colored Unicode cells sampled from the explicitly granted local launch snapshot. Never reopen a reference, download an image or issue terminal graphics commands. Hiding previews changes only the view. Connected terminals can verify a region from listener evidence without receiving the picture. Region coordinates always refer to the oriented original, not a thumbnail.

Local file changes and session events both trigger snapshot refreshes. Drafts stay in the client and remain separate from their selected range or thread. A change of revision or server instance requires a fresh choice of target before posting. For a local path, the user can hand the terminal to an external editor at the source line; doct does not run a shell or treat a remote document name as a local path.

## Vim review

The opt-in [Vim plugin](editor.md) is a local CLI client, independent of terminal handoff and `doct edit`. Explicit commands run a trusted executable with separate arguments. Treat filenames, discussion text and diagnostics as data. Before returning or sending, check the original saved buffer against disk and the inspected review. Map only an attached current UTF-8 byte offset to an exact line and byte column, accounting for line endings. Don't relocate by searching the buffer.

Drafts stay in memory. Only explicit submission sends the text over stdin with the inspected revision and guard. A rejected or uncertain send leaves the draft for inspection, not automatic replay. The plugin doesn't save Markdown, record checkpoints or load project configuration.

## macOS distribution

[Direct and Homebrew installs](installation.md) use the same native release archives. The formula pins each archive's checksum; the release notes pin the checksum list covering the formula and both archives. Verification depends on trusting the release source. [Publication](../CONTRIBUTING.md#publish-a-release) is separate from CI: stage the exact tested bytes from the merged commit, then verify public downloads and upgrades on each architecture. The installed version comes from Go's module metadata, not the archive name.
