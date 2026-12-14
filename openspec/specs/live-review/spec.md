# live-review Specification

## Purpose

Let people and agents discuss one Markdown or HTML file in a browser, terminal or CLI. Map selections to exact source bytes and show changes without a manual reload. Keep open reviews on loopback and require authenticated HTTPS with explicit roles for wider access.

## Requirements

### Requirement: Serve one local review

`doct serve PATH [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]` SHALL default to open HTTP at `127.0.0.1:7331` and print the listening base URL as the first stdout line. Open HTTP SHALL be loopback-only. An authenticated listener SHALL require all three security options and serve HTTPS, including on loopback. Expose the embedded browser client and the selected document's review only. Reading a session SHALL NOT create a sidecar or modify the source.

#### Scenario: Start on an available port

- **GIVEN** `plan.md` has no review
- **WHEN** a reviewer starts `doct serve plan.md --addr 127.0.0.1:0` and opens the printed URL
- **THEN** the URL contains the assigned port and the browser displays the document without threads
- **AND** `GET /api/document` returns JSON with `path` equal to `plan.md`, exact `markdown`, its `revision`, rendered `html`, empty `document_id` and `threads` equal to `[]`
- **AND** no files change

#### Scenario: Reject exposure beyond the session

- **WHEN** a user requests a wildcard listener, non-loopback HTTP, an incomplete set of security options, invalid access configuration or a certificate that does not match the listener host
- **THEN** startup fails without advertising a session or falling back to open HTTP

#### Scenario: Do not serve the working directory

- **WHEN** a caller requests an unrelated file beside the document through the server
- **THEN** the server does not return that file

#### Scenario: Protect a loopback session too

- **GIVEN** a private access file and a trusted certificate and key for `127.0.0.1`
- **WHEN** the owner supplies all three options and `--addr 127.0.0.1:0`
- **THEN** the printed URL uses `https` and the assigned port
- **AND** neither document, discussion nor event data is available without authentication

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

The browser SHALL offer Comment and Highlight to authorized reviewers on a rendered selection through visible controls and a context menu. It SHALL select the nonempty exact Markdown or HTML source range between mapped endpoints on the displayed revision, using zero-based UTF-8 byte offsets and an exclusive end. It SHALL decline unsupported endpoints rather than guess or search for the visible string.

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

#### Scenario: Annotate a literal HTML text run

- **GIVEN** `notes.html` contains `<p>é go <strong>go</strong></p>`
- **WHEN** a reviewer selects the bold `go` and comments
- **THEN** `notes.html.doct.json` anchors `go` at byte 17, the preview highlights only that occurrence and the HTML file is unchanged

#### Scenario: Cross an HTML entity and tags

- **GIVEN** `plan.htm` contains `<p>A &amp; <em>B</em> C</p>`
- **WHEN** a reviewer selects from the start of `A` through the end of `C`
- **THEN** the exact quote is `A &amp; <em>B</em> C`, not the decoded display string
- **AND** a boundary inside text with no reliable source mapping is not silently rounded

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

`POST /api/threads` SHALL accept JSON `op` only for `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` and `reattach`. Require `revision` and applicable `id`, `quote` and `body`. Use local `start` rules, validation and serialized storage. Return `document_id`, `revision` and any affected `thread`. Request errors SHALL include a JSON `error` string, with HTTP 409 for stale revisions or mismatched nonempty `instance`.

#### Scenario: Identify the author of a contribution

- **WHEN** a client submits a highlight, comment or reply
- **THEN** an open session requires an explicit `author`
- **AND** an authenticated session requires the displayed `instance` and derives authorship from the credential

#### Scenario: Guard writes against a server restart

- **WHEN** a client fetches `GET /api/document`
- **THEN** the snapshot includes an opaque `instance` identifier that changes on server restart
- **AND** the browser includes that identifier in every write, while other clients may omit it only on open sessions
- **AND** a nonempty `instance` that differs from the server's is rejected without a write

#### Scenario: Reject stale intent

- **GIVEN** Markdown changed since a reviewer selected text, even though the quote still matches
- **WHEN** the old revision is submitted
- **THEN** the server returns 409 and neither file changes
- **AND** omitting the revision also fails without a write

#### Scenario: Reuse a session URL for another document

- **GIVEN** a reviewer is drafting a comment on `one/plan.md` and the open server restarts at the same URL with a byte-identical `two/plan.md`, neither with a review
- **WHEN** a comment carrying the previous `instance` arrives before the browser refreshes
- **THEN** the server returns 409 without creating a review
- **AND** after refresh the browser preserves the draft but requires a new selection before posting

#### Scenario: Cooperate with offline writers

- **WHEN** a session client and a local CLI process successfully reply to the same open thread concurrently
- **THEN** the next document snapshot and the on-disk review include each reply exactly once

#### Scenario: Reject a remote acceptance

- **GIVEN** a pending suggestion on the current revision
- **WHEN** a client posts `accept` with its ID and the matching revision, even with editor permission and the current instance
- **THEN** the server rejects the operation without changing either file

### Requirement: Target a session from the CLI

`doct read`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen` and `reattach` SHALL accept an HTTP or HTTPS session base URL instead of a path, preserving their output and error contracts with the supplied URL as JSON `path`. URL writes SHALL send the explicit revision when given or obtain the current one before writing. Protected writes SHALL also obtain and send the current instance. The client SHALL NOT automatically replay a mutation on failure.

#### Scenario: Inspect a browser comment and respond

- **WHEN** an agent runs `doct read URL`, `doct read --json URL` and `doct threads URL --open --json`
- **THEN** plain output preserves the exact source bytes, read JSON contains only `path`, `revision` and `markdown`, and the list includes the open browser comment with its location
- **AND** `doct reply URL ID --body 'Agreed.'` persists a reply in the same sidecar

#### Scenario: Keep an explicit guard

- **WHEN** the agent submits an outdated `--revision` to a session
- **THEN** the command exits nonzero with a diagnostic on stderr and empty stdout and does not retry with a newer revision

### Requirement: Refresh live clients after changes and reconnects

`GET /api/events` SHALL send server-sent data events on connection and on changes to source or review data, including changes outside the server. The browser SHALL refresh from `/api/document` after notifications and reconnects without silently losing drafts or retargeting a pending selection to changed text. On confirmed loss or replacement of a browser login, the client SHALL discard the previous protected view and drafts instead of transferring them to another session.

#### Scenario: Receive changes from both files

- **GIVEN** a reviewer is composing a reply in the browser
- **WHEN** a CLI client posts another reply and an editor saves the Markdown
- **THEN** the browser reflects both changes without a manual reload and keeps the unsent text

#### Scenario: Catch up after a disconnect

- **GIVEN** a client misses a review change while disconnected
- **WHEN** it reconnects to the same session
- **THEN** an initial event prompts a fresh snapshot including the missed change without requiring another write

### Requirement: Preview existing HTML as passive content

For `.htm` and `.html` paths, case-insensitively, the browser SHALL present a restricted HTML view with mapped text runs. It SHALL NOT run supplied code, retain author-controlled attributes, follow source URLs or load supplied resources. The session SHALL retain the exact source in the `markdown` field and derive its revision from those original bytes.

#### Scenario: Suppress active input

- **GIVEN** a document with headings, emphasis, script, styles, event handlers, forged source offsets, links and remote images
- **WHEN** a reviewer opens the preview
- **THEN** safe structure is visible but the document cannot execute code, initiate a fetch or supply the offsets used for review
- **AND** `doct read URL` still returns the original bytes

### Requirement: Enforce authenticated access to the whole review

Protected serving SHALL require a private regular access file with distinct user names and tokens and only `reader`, `commenter` or `editor` roles. The server SHALL verify the configured authority, reject foreign origins and enforce authentication and role checks on snapshots, streams and mutations. A protected snapshot SHALL identify the authenticated `actor` by `name` and `role` without exposing the local directory or credentials.

#### Scenario: Refuse ambiguous or exposed credentials

- **WHEN** the access file is readable by others, a symlink, empty, malformed or contains duplicate identities, reused tokens, an unknown role or a token shorter than 32 visible ASCII characters
- **THEN** no session starts and diagnostics do not disclose the token

#### Scenario: Require credentials even for a stream

- **WHEN** a caller without valid credentials requests the document, opens `/api/events` or tries to post a comment on a protected review
- **THEN** the server refuses access with 401 without returning protected data, opening a stream or mutating the review

#### Scenario: Enforce cumulative roles

- **GIVEN** a reader, a commenter and an editor with valid credentials
- **WHEN** each opens a protected session
- **THEN** all three can read the whole review and follow events and the browser shows the current name, role and available actions
- **AND** the reader cannot mutate, the commenter can highlight, comment and reply, and only the editor can additionally initialize, resolve, reopen and reattach
- **AND** direct requests exceeding those permissions return 403 without changing the review

#### Scenario: Prevent impersonation and stale writes

- **WHEN** an authenticated commenter named Sam submits a valid comment with another author's name
- **THEN** the saved thread and message are attributed to Sam
- **AND** submitting without the required `instance` fails without mutation

### Requirement: Exchange and revoke browser credentials

`POST /api/login` SHALL accept a token over same-origin HTTPS JSON, return `name` and `role` and set an opaque Secure, HttpOnly, SameSite=Strict, host-only cookie. The browser SHALL NOT retain the token in a URL, cookie or persistent application storage. `POST /api/logout` SHALL revoke the current browser session and close its streams. A restart SHALL invalidate browser sessions. Login and logout SHALL require a matching browser origin.

#### Scenario: Reject a cross-site login or logout

- **WHEN** a page attempts to log in or out with a foreign origin, a mismatched Host or a form submission
- **THEN** the request fails without establishing or revoking a session

#### Scenario: Change identity in another tab

- **GIVEN** a browser tab holds a draft and its current instance
- **WHEN** another tab signs in under a different identity and the old tab tries to post with the new cookie
- **THEN** the obsolete instance cannot authorize the write even on identical document bytes
- **AND** on detecting the replacement the old tab clears the protected content, selection and draft

#### Scenario: Limit browser sessions per user

- **GIVEN** one user has 32 active browser sessions
- **WHEN** that user attempts to sign in from an additional browser
- **THEN** the server returns 429 without preventing other users from signing in
- **AND** signing in again from an existing session replaces it instead of consuming an additional slot

#### Scenario: End access

- **WHEN** the reviewer signs out or the authenticated server restarts
- **THEN** existing browser streams end, the old cookie cannot read or mutate the review and the browser returns to sign-in on detecting the loss

### Requirement: Bind CLI and terminal tokens to one trusted HTTPS origin

When either `DOCT_ORIGIN` or `DOCT_TOKEN` is configured, URL clients SHALL require both, verify the server certificate and send bearer credentials only to the configured HTTPS origin. This SHALL apply to snapshots, mutations and event subscriptions. Clients SHALL NOT forward credentials on redirects or disclose tokens in URLs or diagnostics.

#### Scenario: Join the configured origin

- **GIVEN** a valid commenter token and a trusted HTTPS origin matching the URL
- **WHEN** a CLI reviewer reads the discussion and replies using `--author` with a different display name
- **THEN** the command succeeds and the saved reply uses the authenticated name

#### Scenario: Refuse credential disclosure

- **WHEN** a URL client has incomplete credentials, targets HTTP, a different host or port, an untrusted certificate or a redirect
- **THEN** the operation fails without sending the secret to a cleartext, unverified or redirected destination
- **AND** local file commands still work independently of the URL credentials
