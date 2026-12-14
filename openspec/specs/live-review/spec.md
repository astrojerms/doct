# live-review Specification

## Purpose

Let browser and CLI users discuss one local Markdown document together. Keep rendered selections tied to exact source bytes and show changes to the document and its review without a manual reload.

## Requirements

### Requirement: Serve one local review

`doct serve PATH [--addr ADDRESS]` SHALL listen only on loopback, default to `127.0.0.1:7331` and print the listening base URL as the first stdout line. It SHALL expose the embedded browser client and the selected document's review only. Reading a session SHALL NOT create a sidecar or modify Markdown.

#### Scenario: Start on an available port

- **GIVEN** `plan.md` has no review
- **WHEN** a reviewer starts `doct serve plan.md --addr 127.0.0.1:0` and opens the printed URL
- **THEN** the URL contains the assigned port and the browser displays the document without threads
- **AND** `GET /api/document` returns JSON with `path` equal to `plan.md`, exact `markdown`, its `revision`, rendered `html`, empty `document_id` and `threads` equal to `[]`
- **AND** no files change

#### Scenario: Reject exposure beyond the session

- **WHEN** a user requests a wildcard listener
- **THEN** startup fails without advertising a session

#### Scenario: Do not serve the working directory

- **WHEN** a caller requests an unrelated file beside the Markdown through the server
- **THEN** the server does not return that file

### Requirement: Protect the local browser boundary

The server SHALL restrict the request host to the listener, reject cross-origin browser access and require bounded JSON mutation requests with an `application/json` media type. The browser SHALL treat Markdown and review data as untrusted, without executing supplied markup or automatically loading external resources.

#### Scenario: Block a foreign page's write

- **WHEN** a POST to `/api/threads` carries a foreign browser origin, a foreign Host header or a form content type
- **THEN** the server rejects it without changing the review

#### Scenario: Render hostile input safely

- **GIVEN** Markdown with raw executable HTML, an unsafe link and a remote image, and a reply containing HTML
- **WHEN** a reader opens the review
- **THEN** the reply displays as text, supplied code cannot execute and rendering makes no remote request

### Requirement: Select rendered passages on a specific revision

The browser SHALL offer Comment and Highlight on a rendered selection through visible controls and a context menu. It SHALL select the nonempty exact Markdown range between mapped endpoints on the displayed revision, using zero-based UTF-8 byte offsets and an exclusive end. It SHALL decline unsupported endpoints rather than guess or search for the visible string.

#### Scenario: Comment on the second occurrence

- **GIVEN** the source `é go *go*`
- **WHEN** a reader selects the emphasized `go`, chooses Comment and posts a message
- **THEN** the comment anchors `go` at byte 7 and the browser highlights only that occurrence
- **AND** the margin shows the quote, author and message

#### Scenario: Highlight across formatting

- **GIVEN** the source `a *bold* word`
- **WHEN** a reader highlights from the start of `a` through the end of `word`
- **THEN** the open thread has no messages and quotes `a *bold* word`, including the intervening syntax

#### Scenario: Decline an unmapped endpoint

- **WHEN** an endpoint cannot be mapped reliably to a source byte boundary
- **THEN** the browser does not create or move a thread and indicates that the selection cannot be used

### Requirement: Work with margin threads

The browser SHALL show current placement and discussion, link to threads by `#thread-ID`, and support replying, resolving, reopening and explicit reattachment under local review rules. Only attached passages SHALL receive source highlights.

#### Scenario: Resume a discussion by link

- **WHEN** a reader follows a link to a resolved thread, reopens it, replies and resolves it again
- **THEN** the selected thread retains its ID, includes the new message after existing messages and appears resolved to the CLI

#### Scenario: Repair a lost passage

- **GIVEN** an editor removed or duplicated a selected passage
- **WHEN** the browser refreshes its snapshot
- **THEN** the detached or ambiguous thread remains accessible without a guessed highlight
- **AND** reattaching it to a new selection preserves the original quote, discussion, ID and status

### Requirement: Share revision-guarded operations

`POST /api/threads` SHALL accept JSON `op` only for `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` and `reattach`. Require `revision`, applicable `id`, `quote`, `body` and explicit `author` on highlights, comments and replies. Use local `start` rules, validation and serialized storage. Return `document_id`, `revision` and any affected `thread`. Request errors SHALL include a JSON `error` string, with HTTP 409 for stale revisions or mismatched nonempty `instance`.

#### Scenario: Guard writes against a server restart

- **WHEN** a client fetches `GET /api/document`
- **THEN** the snapshot includes an opaque `instance` identifier unique to each server start
- **AND** the browser includes that identifier in every write, while other clients may omit it
- **AND** a nonempty `instance` that differs from the server's is rejected without a write

#### Scenario: Reject stale intent

- **GIVEN** Markdown changed since a reviewer selected text, even though the quote still matches
- **WHEN** the old revision is submitted
- **THEN** the server returns 409 and neither file changes
- **AND** omitting the revision also fails without a write

#### Scenario: Reuse a session URL for another document

- **GIVEN** a reviewer is drafting a comment on `one/plan.md` and the server restarts at the same URL with a byte-identical `two/plan.md`, neither with a review
- **WHEN** a comment carrying the previous `instance` arrives before the browser refreshes
- **THEN** the server returns 409 without creating a review
- **AND** after refresh the browser preserves the draft but requires a new selection before posting

#### Scenario: Cooperate with offline writers

- **WHEN** a session client and a local CLI process successfully reply to the same open thread concurrently
- **THEN** the next document snapshot and the on-disk review include each reply exactly once

#### Scenario: Reject a remote acceptance

- **GIVEN** a pending suggestion on the current revision
- **WHEN** a client posts `accept` with its ID and the matching revision
- **THEN** the server rejects the operation without changing either file

### Requirement: Target a session from the CLI

`doct read`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen` and `reattach` SHALL accept an HTTP or HTTPS session base URL instead of a path, preserving their output and error contracts with the supplied URL as JSON `path`. URL writes SHALL send the explicit revision when given or obtain the current one before writing. The client SHALL NOT automatically replay a mutation on failure.

#### Scenario: Inspect a browser comment and respond

- **WHEN** an agent runs `doct read URL`, `doct read --json URL` and `doct threads URL --open --json`
- **THEN** plain output preserves the exact Markdown bytes, read JSON contains only `path`, `revision` and `markdown`, and the list includes the open browser comment with its location
- **AND** `doct reply URL ID --body 'Agreed.'` persists a reply in the same sidecar

#### Scenario: Keep an explicit guard

- **WHEN** the agent submits an outdated `--revision` to a session
- **THEN** the command exits nonzero with a diagnostic on stderr and empty stdout and does not retry with a newer revision

### Requirement: Refresh live clients after changes and reconnects

`GET /api/events` SHALL send server-sent data events on connection and on changes to Markdown or review data, including changes outside the server. The browser SHALL refresh from `/api/document` after notifications and reconnects without silently losing drafts or retargeting a pending selection to changed text.

#### Scenario: Receive changes from both files

- **GIVEN** a reviewer is composing a reply in the browser
- **WHEN** a CLI client posts another reply and an editor saves the Markdown
- **THEN** the browser reflects both changes without a manual reload and keeps the unsent text

#### Scenario: Catch up after a disconnect

- **GIVEN** a client misses a review change while disconnected
- **WHEN** it reconnects to the same session
- **THEN** an initial event prompts a fresh snapshot including the missed change without requiring another write
