# Architecture

## Current boundary

`cmd/doct` handles the command line and output. `internal/document` reads one local UTF-8 file and derives its revision from the original bytes. The revision identifies content, not a file's identity or its history. Reading needs no parser, sidecar, server or initialization.

`internal/anchor` selects [exact source bytes](decisions/0002-source-anchors.md) in Markdown or HTML. It records the revision, quote, start and, where useful, a digest of the quote with bounded surrounding context. `internal/session` computes placement against the current snapshot for each result. It never replaces the stored selection with an inferred move.

`internal/review` stores a version 1 [discussion sidecar](decisions/0001-markdown-and-discussions.md) at `PATH.doct.json`. A document ID identifies the review across edits. A highlight starts a thread with no messages. Resolution is independent of placement. Reattaching replaces the anchor but preserves the first quote, status and discussion. The [CLI and JSON interface](../README.md#review-commands) expose these operations without a server.

## Local writes

A caller can guard a write with a Markdown revision. This cannot detect two replies racing without changing a single Markdown byte. Cooperating doct writers take an advisory lock on the containing directory and reload the latest review under lock. Locking only the sidecar would not protect its replacement. The writer validates the update, prepares a private temporary file in the same directory, rechecks the Markdown revision and publishes by atomic rename.

This serializes even unrelated reviews in that directory. It requires a [supported local filesystem](../README.md#storage-and-safety) and cannot prevent a save by another editor after the check. The two files are not a transaction.

## Agent review

Optional assignments and suggestions live on version 1 threads. An inbox is a query over open threads, not a notification log. A suggestion snapshots the currently located passage with a new anchor. Reattaching or relocating the thread never changes the suggestion. Only explicit acceptance can write Markdown; acceptance requires the exact revision and matching bytes, not relocation evidence.

Acceptance holds the same directory lock across two atomic replacements, Markdown first and then review. A temporary recovery record at `PATH.doct.txn` guards against confusing an interrupted operation with an unrelated edit. Readers can observe the intermediate state. See [interrupted acceptance](agent-review.md#interrupted-acceptance) for recovery and filesystem limits.

`internal/insight` uses Goldmark heading boundaries to read a section with its descendants, but splits change records at **every** heading to avoid resending nested content. A portable cursor lets another process compare source and discussion snapshots, including placement, without a database. A watch emits differences, not every intervening edit.

`internal/agentops` shares local operations between the CLI and `internal/mcp`. The [stdio server](agent-review.md#connect-an-mcp-client) binds a local path, display handle and role at startup. Tool discovery and individual calls both enforce the role. This is not a sandbox or authentication layer. The HTTP service does not expose these new commands.

## Sharing copies and merging reviews

`internal/portable` packages the original document and selected relative files, not rendered content. A version 1 ZIP manifest identifies the document, assets and presence of the sidecar. Unpacking checks the inventory, path and size limits and validates any review before publishing a new directory. `internal/exporthtml` instead produces a [standalone reading copy](sharing.md#export-a-reading-copy) from the passive preview, with a snapshot of projected discussions only on request.

The [Git driver](sharing.md#merge-sidecars-with-git) uses `internal/review` to reconcile histories from one shared document ID. It preserves independent additions by ID and compares mutable fields to their common base. A thread anchor is one choice, not a set of independently mergeable offsets, revision and quote. Suggestion targets are immutable. Only the current-side file is replaced on a clean merge. Document content and current placements are outside the driver.

## Live review

`internal/session` routes the [review commands](../README.md#review-commands) and interactive terminal actions to a local path or a session URL. `internal/server` exposes these operations for one document and serves the embedded browser client. The sidecar remains authoritative even while the server runs. Local clients can participate without connecting.

| Endpoint | Contract |
| --- | --- |
| `GET /api/document` | Snapshot with basename `path`, `instance`, `revision`, `document_id`, exact source in `markdown`, rendered `html` when present and `threads` with current locations. Authenticated snapshots add `actor` with `name` and `role`. |
| `POST /api/threads` | JSON `op` (`init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` or `reattach`), required `revision`, `instance` (optional only on open sessions) and applicable `id`, `quote`, `start`, `body`, `author`. Returns `document_id`, `revision` and the affected `thread` except on initialization. Request errors include `error`; stale writes return 409. |
| `GET /api/events` | Server-sent events on connection and when source or review content changes, including external saves. |
| `POST /api/login` | Protected browser: same-origin JSON with `token`. Returns `name` and `role` and sets an opaque session cookie. |
| `POST /api/logout` | Protected browser: same-origin JSON with the current `instance` to guard against a changed login (optional). Revokes the cookie's session and closes its streams. |

Each server start gets a fresh opaque `instance` identifier. Browser logins have distinct instances too. The browser and interactive terminal send the displayed instance with writes so that a replacement session rejects them with 409 even if the document is identical. This guard is not authentication.

Events tell clients to fetch a fresh snapshot. They are neither durable nor a log of individual edits. Reconnecting recovers current state even if several changes were missed. Repeating a write after a lost response could duplicate a message, so clients must inspect the review first.

`internal/markup` routes Markdown to the Goldmark-based `internal/markdown` renderer. For existing HTML it emits passive structure without trusting source attributes or active content. Visible runs that match the source carry their starting byte offsets. The browser converts [selection endpoints](decisions/0003-rendered-coordinates.md) within those runs from DOM offsets to UTF-8 bytes, then slices the original source, not the visible string. This distinguishes repeated passages and preserves intervening syntax. Uncertain endpoints such as decoded entities are not rounded. Attached ranges can be projected back onto mapped text; unplaced threads remain in the margin.

### Access boundary

Open HTTP is loopback-only and unauthenticated. Host and browser-origin checks, bounded JSON requests and a restrictive content security policy limit exposure to other websites. Source cannot supply executable HTML or load remote resources; discussion content is text. These controls do not protect against other users or programs with access to the open port.

[Protected sessions](sharing.md#invite-reviewers-over-https) require direct HTTPS and a private access file, even on loopback. The advertised host must match the certificate, and the server checks the request authority and browser origin without relying on forwarded headers. Protected requests do not accept query strings. Browser login and cookie-based writes require same-origin JSON. A Secure, HttpOnly, SameSite=Strict host-only cookie identifies an in-memory session, not a token. An expired, replaced or revoked browser session cannot retain an event stream. A restart invalidates browser sessions.

CLI and terminal clients use `Authorization: Bearer` only for the configured HTTPS origin, including on event streams. The server checks access on every protected operation: missing or invalid credentials return 401, disallowed operations 403. For highlights, comments and replies, the authenticated account supplies the author; an open session requires an explicit display author instead. The same local storage and revision checks apply to both modes. Neither mode enables remote source edits.

## Interactive terminal

`internal/tui` presents the document and its discussion in a [keyboard-driven review](../README.md#terminal-review). It uses the same Markdown renderer as the browser. A visible grapheme or tab has a display width and, where known, a half-open interval of source bytes. The cursor selects whole cells, not individual screen columns. A selection spans the first cell's start through the last cell's end, preserving intervening source syntax but not inserting line breaks at screen wraps. Raw mode exposes Markdown syntax. Neither view passes through untrusted terminal controls.

Local file changes and session events both trigger snapshot refreshes. Drafts stay in the client and remain separate from their selected range or thread. A change of revision or server instance requires a fresh choice of target before posting. For a local path, the user can hand the terminal to an external editor at the source line; doct does not run a shell or treat a remote document name as a local path.
