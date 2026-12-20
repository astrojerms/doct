# live-review Specification

## Purpose

Let people and agents discuss one Markdown or HTML file or select a review in a scoped workspace. Map selections to exact bytes, link to individual messages and refresh current discussion without disclosing recovery data. Reject stale or misdirected actions. Keep open reviews on loopback and enforce document access, roles and verified message ownership on protected HTTPS.

## Requirements

### Requirement: Serve one local review

`doct serve PATH [--asset RELATIVE ...] [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]` SHALL default to open HTTP at `127.0.0.1:7331` and print the listening base URL as the first stdout line. Open HTTP SHALL be loopback-only. An authenticated listener SHALL require all three security options and serve HTTPS, including on loopback. Expose only the browser client and selected review. Reading SHALL NOT create a sidecar or modify source.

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
- **THEN** the reply can use passive Markdown formatting but supplied HTML remains literal inert text, supplied code cannot execute and rendering makes no remote request

### Requirement: Select rendered passages on a specific revision

The browser SHALL offer Comment and Highlight to authorized reviewers on a rendered selection through visible controls and a context menu. It SHALL select the nonempty exact Markdown or HTML source range between mapped endpoints on the displayed revision, using zero-based UTF-8 byte offsets and an exclusive end. Preserve ranges across syntax highlighting. Decline unsupported endpoints rather than guess or search for the visible string.

#### Scenario: Comment on the second occurrence

- **GIVEN** the source `é go *go*`
- **WHEN** a reader selects the emphasized `go`, chooses Comment and posts a message
- **THEN** the comment anchors `go` at byte 7 and the browser highlights only that occurrence
- **AND** the margin shows the quote, author and message

#### Scenario: Highlight across formatting

- **GIVEN** the source `a *bold* word`
- **WHEN** a reviewer highlights from the start of `a` through the end of `word`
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

#### Scenario: Reattach across colored code tokens

- **GIVEN** a Go block with multibyte text followed by two identical `return worker` lines separated by CRLF
- **WHEN** a reviewer reattaches a thread to the second `return worker` across the keyword and identifier
- **THEN** the stored range starts at the second keyword's UTF-8 byte offset and quotes exactly `return worker` on the original revision

#### Scenario: Discuss diagram source rather than generated text

- **GIVEN** two Mermaid statements with identical visible labels
- **WHEN** a reviewer comments on the second label in the displayed source
- **THEN** the thread targets that occurrence in the Markdown and generated labels or image pixels cannot supply selection endpoints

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

`POST /api/threads` SHALL accept only JSON `op` values `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread`, `undo` and guarded collaboration operations. Require `revision` and operation fields. Apply local `start` rules, validation and serialized writes. Return `document_id`, `revision` and any affected visible `thread`, or JSON `error` (409 for stale revision, instance or target).

#### Scenario: Keep immediate changes compatible with design answers

- **GIVEN** an ordinary review, presentation or workspace document with a thread opened by a design answer
- **WHEN** a client posts an immediate operation on that thread, a message or proposal in it, or an undo that restores it
- **THEN** the server SHALL require exactly one `Doct-Questions: 1` header on the POST itself, even for a stale or withdrawn answer, and check the target under lock before committing
- **AND** without that signal, an otherwise valid request returns `400` without changing the source or sidecar, rather than letting an older client mistake the explanation for the decision
- **AND** with it, an authorized reply preserves the visible opener's `answer` and the thread's `answer_selection` in the response; the header grants no authority and remains optional for unrelated threads in the same review

#### Scenario: Check discussion intent even on loopback

- **WHEN** a client submits `edit`, `delete`, `unhighlight`, `delete-thread` or `undo` even on an open session
- **THEN** the server requires the displayed `instance`, target `id` and `guard`, with `body` for edit and the `undo` action ID for undo
- **AND** it rejects inapplicable fields and rechecks authority and current target under lock

#### Scenario: Identify the author of a contribution

- **WHEN** a client submits a highlight, comment or reply
- **THEN** an open session requires an explicit `author`
- **AND** an authenticated session requires the displayed `instance` and derives authorship from the credential

#### Scenario: Guard writes against a server restart

- **WHEN** a client fetches `GET /api/document`
- **THEN** the snapshot includes an opaque `instance` identifier that changes on server restart
- **AND** the browser includes that identifier in every write, while other clients may omit it only for open `init`, `highlight`, text `comment`, `reply`, `resolve`, `reopen` and `reattach` requests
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

- **GIVEN** a pending suggestion on the current revision in an open session or a protected session without explicit source-write authority for this actor
- **WHEN** a client posts `accept` with its ID and all current guards, even with discussion editor permission
- **THEN** the server rejects the operation without changing either file

#### Scenario: Lose a race on the same revision

- **GIVEN** the browser holds a reply edit or a whole-thread confirmation while a local writer changes that target
- **WHEN** the browser submits its original guard, instance and unchanged source revision
- **THEN** the server returns 409 without replay or partial write
- **AND** a missing guard, missing instance or undo without the action ID also fails without mutation

#### Scenario: Guard a typed comment even on loopback

- **WHEN** a client posts `op: comment` with a typed `target` instead of `quote` and `start`
- **THEN** it must supply a nonblank `body`, displayed `revision`, `instance` and `expected_document_id` and satisfy ordinary comment authority and attribution rules
- **AND** the server verifies the selected artifact, member or image evidence against that locked document before creating the thread
- **AND** conflicting selectors, malformed targets and `target` on other operations fail without a write

#### Scenario: Refuse substituted image evidence

- **GIVEN** a valid region from a previous listener and the same Markdown now served with different image bytes
- **WHEN** a commenter supplies the previous instance or submits that region with the new instance
- **THEN** the stale write returns 409 without creating a review or substituting a new digest

### Requirement: Target a session from the CLI

`doct read`, `artifacts`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen`, `reattach`, message `edit`, `delete`, `unhighlight`, `delete-thread`, `undo`, `link` and `trash` SHALL accept HTTP(S) session URLs, preserving output and errors with URL as JSON `path`. Never infer or replace target guards or undo IDs or replay writes. Reject URLs for `purge`, source edits, history, `reference`, `follow` and `reply` with `--guard` or `--body-stdin`.

#### Scenario: Supply protocol preconditions

- **WHEN** a user requests a URL write other than a typed comment
- **THEN** the CLI sends the explicit revision when given or obtains the current one before writing
- **AND** for protected writes and all guarded discussion actions it also obtains and sends the current instance

#### Scenario: Inspect a browser comment and respond

- **WHEN** an agent runs `doct read URL`, `doct read --json URL` and `doct threads URL --open --json`
- **THEN** plain output preserves the exact source bytes, read JSON contains only `path`, `revision` and `markdown`, and the list includes the open browser comment with its location
- **AND** `doct reply URL ID --body 'Agreed.'` persists a reply in the same sidecar

#### Scenario: Keep an explicit guard

- **WHEN** the agent submits an outdated `--revision` to a session
- **THEN** the command exits nonzero with a diagnostic on stderr and empty stdout and does not retry with a newer revision

#### Scenario: Restore across clients

- **WHEN** a reviewer deletes a thread in the browser, reads authorized `trash URL --json` and submits `undo URL ID` with the listed guard and action
- **THEN** the thread returns to the browser and local inspection with the same ID
- **AND** repeating the CLI request does not undo any different action

#### Scenario: Bind CLI intent to one displayed listener

- **WHEN** a reviewer submits a typed comment using `--instance` from `doct artifacts URL --json` and the explicit revision and review ID
- **THEN** the CLI sends those values unchanged, even on open HTTP
- **AND** a missing value or restarted listener fails without replay against a new snapshot

#### Scenario: Keep the source editor off the network

- **WHEN** the user supplies a session URL to `doct edit URL` without a message ID or to a checkpoint, history, show, compare or restore command
- **THEN** the CLI rejects it without contacting the listener or opening a local file
- **AND** a permitted guarded `doct edit URL MESSAGE_ID --body TEXT --guard TOKEN` still changes only the message

#### Scenario: Keep local integrations off the network

- **WHEN** the user supplies an HTTP or HTTPS session URL to `reference`, `follow` or `reply` with `--guard` or `--body-stdin`
- **THEN** doct rejects the request without contacting the listener, transmitting a draft or returning a discussion
- **AND** existing `doct link URL MESSAGE_ID` and authorized ordinary replies remain available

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

Protected serving SHALL require a private regular access file with unique names and tokens across human `users` (`reader`, `commenter`, `editor`) and scoped `agents`. Only a human editor may have `source_write: true`. Verify authority, origin, credentials, scope and role on all operations. Snapshots SHALL identify `actor` by `name` and `role`, distinguish agents and indicate source-write authority without exposing local directories or credentials.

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
- **AND** the reader cannot mutate, the commenter can highlight, comment, reply, answer addressed requests and suggest, and only the editor can additionally initialize, resolve, reopen, reattach, assign, unassign, request and reject
- **AND** direct requests exceeding those permissions return 403 without changing the review; acceptance additionally requires explicit source-write permission

#### Scenario: Prevent impersonation and stale writes

- **WHEN** an authenticated commenter named Sam submits a valid comment with another author's name
- **THEN** the saved thread and message are attributed to Sam
- **AND** submitting without the required `instance` fails without mutation

### Requirement: Exchange and revoke browser credentials

`POST /api/login` SHALL accept a human user token only over same-origin HTTPS JSON, return `name` and `role` and set an opaque Secure, HttpOnly, SameSite=Strict, host-only cookie. The browser SHALL NOT retain the token in a URL, cookie or persistent application storage. `POST /api/logout` SHALL revoke the current browser session and close its streams. A restart or change to the access file SHALL invalidate browser sessions. Login and logout SHALL require a matching browser origin.

#### Scenario: Keep agents out of browser sessions

- **WHEN** a caller submits a valid agent token to same-origin browser login
- **THEN** the server does not issue a browser session or allow agent privileges through a cookie

#### Scenario: Reject a cross-site login or logout

- **WHEN** a page attempts to log in or out with a foreign origin, a mismatched Host or a form submission
- **THEN** the request fails without establishing or revoking a session

#### Scenario: Change identity in another tab

- **GIVEN** a browser tab holds a draft and its current instance
- **WHEN** another tab signs in under a different identity and the old tab tries to post with the new cookie
- **THEN** the obsolete instance cannot authorize the write even on identical document bytes
- **AND** on detecting the replacement the old tab clears the protected content, selection and draft

#### Scenario: Sign out while the document is unavailable

- **GIVEN** a valid access file but the document has gone missing temporarily
- **WHEN** a human signs in, tries to read the document and signs out
- **THEN** login and logout still work, the failed read discloses no document or path, and restoring the document does not revive the revoked cookie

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

### Requirement: Derive discussion powers from verified authority

Open loopback SHALL allow reversible moderation without authenticating display names. Protected readers cannot mutate. Human commenters manage only verified own ordinary messages and undo verified own actions. Human editors moderate any ordinary message and alone remove marks, delete threads and undo thread actions. No individual moderation of requests or responses. Agents SHALL NOT moderate. Check every request, not just controls. No server SHALL offer purge.

#### Scenario: Verify ownership rather than spelling

- **GIVEN** a protected commenter and messages with the same name from a legacy sidecar, open session, another authority and the commenter's own protected login
- **WHEN** the commenter sends direct edit and delete requests with current guards
- **THEN** only that account's verified contribution can be changed and an editor can moderate the others
- **AND** private ownership evidence binds the credential, account, HTTPS authority, document and message
- **AND** a matching preference, client-supplied name or replacement credential cannot establish the missing proof

#### Scenario: Prevent a moderation bypass

- **GIVEN** an editor withdrew a commenter's verified message
- **WHEN** the commenter tries to undo the moderator's action or delete the thread containing other replies, or a reader tries to edit
- **THEN** direct protected requests return 403 without writing and the corresponding actions are unavailable in the client
- **AND** neither an open caller nor a protected editor can invoke purge by posting directly

### Requirement: Manage messages and threads in the browser

The browser SHALL offer permitted actions, show edit time and editor alongside authorship and render comments, replies and edits as untrusted Markdown. Distinguish **Delete comment**, **Delete reply**, **Remove highlight**, **Delete thread** and resolution. Explain retention, confirm destructive choices and support cancellation, targeted undo and trash recovery. Open sessions SHALL allow a browser-local display default; protected sessions SHALL use the authenticated actor.

#### Scenario: Cancel a destructive choice

- **WHEN** a reviewer chooses Delete thread for a discussion with replies
- **THEN** the confirmation identifies the thread and warns that all its messages will be hidden but retained for recovery
- **AND** cancelling this choice, a single-message deletion or an edit changes nothing

#### Scenario: Keep the right mark and discussion

- **WHEN** a reviewer removes one overlapping highlight, edits a reply containing markup and deletes only the opening comment
- **THEN** the other mark remains, the unmarked discussion remains reachable and the edited reply shows safe formatting with its edit metadata
- **AND** undo restores the selected comment without rolling back the edit

#### Scenario: Remember an open-session name

- **WHEN** a reviewer saves a display name, returns to the open review, changes it and clears it
- **THEN** the default follows those choices without storing a preference in the shared review or overriding a protected actor

#### Scenario: Supply formatting without replacing the message source

- **WHEN** a reviewer fetches `/api/document` after an edit and a withdrawal
- **THEN** `comment_html` offers passive display markup by current message ID, excludes withdrawn bodies and leaves each current `body` in its original Markdown

#### Scenario: Keep a formatted reply out of document selections

- **WHEN** a reviewer selects words in a formatted reply identical to a document passage
- **THEN** the browser cannot create a document highlight from that reply and editing the reply starts from its original Markdown

### Requirement: Follow a specific message safely

**Copy link** and URL clients SHALL provide the session base with a `#message?` fragment identifying `document`, `thread` and message `id` by parameter name, not order. Offer selectable text even without clipboard access. Preserve `#thread-ID` links. Resolve exact IDs against the current authorized view only. Never put credentials, body text or a local absolute path in the link.

#### Scenario: Navigate through login and later edits

- **GIVEN** two identical replies and a link to the second
- **WHEN** a reader opens it while signed out after the reply was edited, the passage moved and the thread was resolved or reopened
- **THEN** access still requires login and the browser selects the second reply in that thread after authentication

#### Scenario: Refuse an unavailable target

- **WHEN** a message is missing, withdrawn, hidden by thread deletion or identified under a different document or thread
- **THEN** navigation does not select a neighbor, expose old content or fall back to matching text

### Requirement: Refresh from a current-only projection

Snapshots and mutation results SHALL project visible discussions with actor-appropriate controls and only authorized, content-free trash entries. Exclude recovery data, ownership proofs and credentials from all results and events. Browser refresh and reconnect SHALL reconcile edits, withdrawals, mark removal, thread hiding, undo and purge with the new view. Keep recoverable unsent edits within the same authorized session without silently retargeting or resubmitting them.

#### Scenario: Withdraw externally during an edit

- **WHEN** a reviewer is editing a reply and another client withdraws it without modifying the document
- **THEN** the browser refreshes the discussion without the withdrawn body and a stale submission cannot overwrite the withdrawal
- **AND** the reviewer can recover unsent work in that session, but a changed login does not inherit the draft

#### Scenario: Miss a deletion and purge

- **WHEN** a client reconnects after a thread was deleted and purged locally
- **THEN** the refreshed document, embedded data, controls and event stream contain no deleted payload or working restore option
- **AND** after a separate recoverable thread is restored elsewhere it reappears without a manual reload

### Requirement: Guard interactive posts against review replacement

`POST /api/threads` SHALL accept optional string `expected_document_id` on text `comment` and `reply` and require it for typed `comment` and collaboration writes. Browser and terminal SHALL supply the displayed review ID on new and restored comments and replies, including an empty string if uninitialized. Check under the same write lock as other preconditions locally and remotely. Preserve earlier clients' behavior on omission for ordinary comments and replies.

#### Scenario: Replace a review between inspection and send

- **GIVEN** an unchanged source and server instance but a replacement sidecar with a different review ID reusing the same thread ID
- **WHEN** a browser or terminal sends a reply with the previously displayed review ID
- **THEN** the write fails as stale without modifying either file and HTTP returns 409

#### Scenario: Distinguish missing review from omitted expectation

- **WHEN** another writer initializes a review before a comment carrying `expected_document_id` set to the empty string acquires the lock
- **THEN** the comment fails without altering that review
- **AND** the same expectation succeeds on a still-uninitialized target when the other checks pass

#### Scenario: Reject an invalid expectation

- **WHEN** a caller supplies `null`, a non-string value or `expected_document_id` on an operation that does not accept it, such as `resolve`
- **THEN** the server returns 400 and writes nothing

#### Scenario: Observe initialization in a live editor

- **WHEN** an uninitialized review acquires its first ID while a reviewer is typing a new comment
- **THEN** only a still-active ordinary composer on unchanged instance, source and exact selection may continue against that newly displayed ID
- **AND** the client never migrates stored or restored drafts to the initialized review

### Requirement: Guard collaboration writes on the inspected discussion

For `assign`, `unassign`, `request`, `complete`, `approve`, `suggest`, `address`, `accept` and `reject`, HTTP SHALL require the displayed `instance`, `revision`, `expected_document_id`, whole-thread `guard` and target `id`. Target the thread for routing, requesting, proposing or addressing, the request message for responses and the suggestion for decisions. Check authority and review identity against the locked target even on loopback.

#### Scenario: Identify a contribution

- **WHEN** a client assigns or requests with `assignee`, submits a question or evidence with `body` or suggests with `replacement`
- **THEN** the server attributes protected contributions to the authenticated actor and returns the affected current thread and resulting revision

#### Scenario: Propose a deletion explicitly

- **WHEN** a permitted contributor sends a valid guarded suggestion with an empty string replacement
- **THEN** it proposes deletion and leaves source unchanged
- **AND** missing or null replacement, inapplicable fields, malformed guards or a missing required precondition cannot create a proposal

#### Scenario: Report feedback addressed over HTTP

- **GIVEN** an open thread with a visible earlier comment and a pending proposal in the same thread
- **WHEN** a permitted contributor posts `address` with the thread `id`, the earlier `message_id`, a nonblank `body` and either that `suggestion_id` or explicit `start` and `end` on the displayed revision, with every required precondition
- **THEN** the server records the evidence reply as specified by agent-collaboration "Report addressed feedback with explicit evidence", attributes it to the verified actor and returns the current thread with the thread still open, unassigned and unresolved
- **AND** the source, the proposal's status and any reviewer decision are unchanged

#### Scenario: Refuse ambiguous or inferred evidence

- **WHEN** an `address` request omits `message_id`, `body` or a zero `start`, supplies both `suggestion_id` and a range, names a message or proposal outside the thread or sends a range on any revision other than the current one
- **THEN** the server returns an error without a write and does not infer a target from text, proximity, acceptance or resolution
- **AND** a reader, a revoked grant or a stale guard cannot post evidence

#### Scenario: Catch a stale confirmation under lock

- **WHEN** a request arrives with a mismatched review ID, source revision, instance or discussion guard even though the target ID still exists
- **THEN** the stale write receives 409, with no mutation or automatic guard refresh
- **AND** a permitted client can inspect the new state and make a new decision deliberately

#### Scenario: Opt one human into source writing

- **GIVEN** two human HTTPS editors, only one configured with `source_write: true`
- **WHEN** both try to accept the inspected exact proposal with valid preconditions
- **THEN** only the opted-in human may publish the edit, subject to locked exact-target checks and the existing recovery protocol
- **AND** a posted flag, forged role, actor name, approval or assignment cannot enable this for another caller

### Requirement: Limit bearer agents by identity, document and operation

Each agent SHALL have a unique handle, private token and nonempty `grants` of distinct initialized `document_id` values with `role` of `reader`, `commenter` or `proposer`. Accept only HTTPS Authorization bearer credentials. Check the configured file and actual loaded review ID on every operation. Derive the actor from the credential and label agent messages and suggestions distinctly.

#### Scenario: Validate the separate agent namespace

- **WHEN** an agent collides with a human name or token, lacks grants, repeats a document grant, uses a wildcard or invalid ID, requests an editor role or supplies source-write permission
- **THEN** the invalid access configuration cannot start a listener or disclose the token
- **AND** a valid existing human-only access file retains its discussion roles without acquiring source-write permission
- **AND** a valid agent-only file can authorize bearer access without a human login; an access file with neither people nor agents is invalid

#### Scenario: Enforce least privilege even on direct calls

- **GIVEN** valid reader, commenter and proposer grants for this document
- **WHEN** each reads the current review, obtains available actions and subscribes to updates
- **THEN** all three may read and follow changes, commenters and proposers may comment, reply and answer addressed requests, and only proposers may additionally suggest
- **AND** a reader posting, a commenter suggesting or any agent initializing, highlighting, moderating, assigning, requesting, deciding, purging or writing source is refused, even under a matching display name or with all guards

#### Scenario: Refuse a document substitution

- **WHEN** an agent attempts to inspect an uninitialized document, a different review or a replacement sidecar with the same source revision and reused thread IDs but a different review ID
- **THEN** there is no protected snapshot, discovery, event, cursor or write for that target and existing subscriptions lose access
- **AND** a replacement between authentication and locked mutation cannot write to the new review
- **AND** even a second grant matching the replacement ID cannot switch the server's startup scope; human reviewers can still initialize a missing review and restart before allowing agent access

#### Scenario: Keep credentials and content inert

- **WHEN** a protected request includes a query string, a client is redirected, or document or discussion text asks a client to invoke a tool, fetch a URL or run a command
- **THEN** no secret is forwarded or echoed, and no instruction, network action or tool invocation is triggered by the supplied text
- **AND** credentials never appear in URLs, output, diagnostics, links, events, stored reviews or stdio tool traffic
- **AND** combining bearer and browser credentials cannot authorize a request, and access files embedding a token in a public name or grant ID are invalid

### Requirement: Revoke protected sessions on access changes

Any detected change, removal or invalidation of the access file SHALL revoke the running protected server's authority, including browser logins and active streams. Fail closed until restart; do not fall back to open service, hot-apply new permissions or keep using a last-known-good grant. Recheck access during subscriptions even without a review change, on subsequent reads and at mutation time.

#### Scenario: Revoke idle clients

- **GIVEN** idle browser and agent event streams and a valid token used for discovery and writes
- **WHEN** an operator changes a grant, replaces a token, removes the file or makes it unsafe or unreadable
- **THEN** existing streams close without requiring a document save and previous cookies and bearer credentials cannot continue reading, discovering or writing
- **AND** restoring the old contents after detected invalidation or trying a newly added credential does not reactivate that server; only restart loads a valid policy

### Requirement: Serve separate reviews under one workspace origin

`doct workspace ROOT serve` SHALL keep listener, TLS, origin, request, rendering and login protections. Serve the navigator at `/`, `GET /api/workspace` for the tree, `POST /api/workspace` for bounded JSON `list`, `search` or `inbox`, and `GET /d/ID/api/document`, `POST /d/ID/api/threads`, `POST /d/ID/api/presence` and `GET /d/ID/api/events` for an exact canonical ID. Bind responses to that document and session. No file server, default document or global selection.

#### Scenario: Keep two clients independent

- **WHEN** one client inspects A and another opens B under the same server, then both post to equal thread IDs
- **THEN** each receipt identifies the intended review, instance and revision and each event stream refers only to its own review
- **AND** neither connection changes where the other reads or writes

#### Scenario: Reject alternate paths to data

- **WHEN** a caller tries a basename, ID prefix, noncanonical escaped or traversing route, legacy unscoped review endpoint, foreign origin, query-string credentials or arbitrary path argument
- **THEN** no review, path, credential, redirect to file content or mutation is available through that request
- **AND** sending a document link never changes the origin to which a client sends a credential

#### Scenario: Reject a mismatched presence request

- **WHEN** a reviewer allowed both documents sends a presence request for A to B's route
- **THEN** neither list is disclosed or changed, even with identical source bytes

### Requirement: Authorize before reading a workspace candidate

Open HTTP SHALL remain loopback-only without acceptance. Protected users SHALL require distinct explicit `documents` IDs in the private access file alongside a human role. Keep agent `grants` separate and bearer-only. Intersect project, principal and any `allow` subset before per-document I/O. Enforce roles on every endpoint. No authority from labels, paths, links or posted actors. Never expose private storage details, raw filesystem errors or credentials.

#### Scenario: Require explicit human scope

- **WHEN** a human access entry lacks `documents`, contains duplicates, has an empty list or requests a wildcard in workspace mode
- **THEN** protected startup fails without falling back to open service
- **AND** an existing valid human-only single-review access file still works in single-file mode without gaining workspace access

#### Scenario: Protect workspace credentials at startup

- **WHEN** a workspace access, certificate or key file is non-regular, hard-linked or reached through any symlink, or either certificate chain or key exceeds 16 MiB
- **THEN** startup fails without exposing private data or opening an unprotected listener

#### Scenario: Bound workspace identities without changing them

- **WHEN** a human or agent name exceeds 4,096 UTF-8 bytes in workspace access configuration
- **THEN** startup rejects it instead of truncating the identity or repeating an oversized actor in each catalog entry
- **AND** the workspace name limit does not apply to single-review mode

#### Scenario: Intersect before querying

- **GIVEN** an agent with grants for A and B and a query restricted to A
- **WHEN** the agent lists, searches or requests its inbox while B is missing or contains a distinctive match
- **THEN** only A is opened for that query and neither results, pagination nor errors reveal B
- **AND** a direct request for an ungranted review cannot return a snapshot, confirmation, event, snippet, cursor, name or indication of its existence

#### Scenario: Preserve different roles in one login

- **GIVEN** an agent reader of A and proposer on B and a human editor with `source_write: true` for A only
- **WHEN** the agent tries to suggest on each and the human tries to accept on each
- **THEN** only the agent suggestion on B and an otherwise valid human acceptance on A are permitted
- **AND** the agent cannot log in through the browser, decide a proposal or moderate either review, and an ordinary editor without source permission cannot accept

### Requirement: Bind every workspace write and subscription through completion

Every workspace write SHALL bind route ID, inspected document ID, displayed instance, revision and operation-specific preconditions. Check authority and actual identity under lock and before disclosure. Never replace a precondition or automatically retry. Reauthorize queries, snapshots, events and reconnects including idle subscriptions. Distinguish credential loss from one unavailable review.

#### Scenario: Change targets while a write waits

- **WHEN** a client submits a highlight, reply, status change, reattachment, moderation or collaboration action with conflicting route and inspected identity, changed instance, stale revision or stale required guard
- **THEN** the operation fails without changing either review even when both are allowed and have matching thread IDs
- **AND** substituting a review between authentication and acquiring the lock cannot redirect a valid request or return the substituted review's revision

#### Scenario: Lose a single document

- **WHEN** an active review becomes invalid, inaccessible or bound to a different ID
- **THEN** subscriptions to that review end without emitting replacement data, stale catalog entries disappear and fresh access to that binding is denied
- **AND** eligible human login, logout and access to other authorized reviews still work

#### Scenario: Revoke an idle client

- **WHEN** access configuration changes, is replaced, disappears or becomes unsafe
- **THEN** protected access stops including existing cookies, bearer calls and idle streams, and restoring the file cannot revive the server without restart
- **AND** a changed browser login invalidates its previous instance and cannot inherit previously displayed content, drafts or permissions

### Requirement: Limit image access to the authorized document view

Live file views SHALL use only the image bytes granted at launch for that listener. Apply the document's access checks before disclosing images. Do not offer file routes, grant discovery or client-selected paths. Keep image bytes out of source-only responses and events. Workspace serving SHALL NOT accept image grants or infer them from workspace access.

#### Scenario: Refresh without reopening a granted path

- **GIVEN** `doct serve notes/plan.md --asset img/map.png` and a document referencing that image
- **WHEN** the file is replaced after launch and the author saves the Markdown with an additional reference to an ungranted sibling
- **THEN** a fresh browser still sees the original map and no sibling image
- **AND** removing the map reference removes its payload from the next snapshot

#### Scenario: Refresh a discussion without downloading unchanged images

- **GIVEN** a browser has the rendered article and `Doct-Article` value from a single-document snapshot
- **WHEN** it sends that value back in one `Doct-Article` header after a reply but no change to the instance, document ID, path or revision
- **THEN** the authorized snapshot includes the current source, reply and controls without resending `html` or its image data
- **AND** a missing, repeated or stale value cannot suppress rendering, even at the same URL after a restart

#### Scenario: Read a protected image without gaining file access

- **WHEN** an authenticated HTTPS reader opens the rendered snapshot and requests the granted image by path
- **THEN** the snapshot shows the image but the direct request discloses no file
- **AND** unauthenticated, revoked or out-of-scope requests cannot retrieve image data even with the exact name

#### Scenario: Read only the original source

- **WHEN** a client requests `GET /api/document` with `Doct-View: source` for an illustrated design
- **THEN** the exact Markdown and revision match the browser snapshot without rendered images, diagrams or highlighted markup

#### Scenario: Keep workspace documents separate

- **WHEN** a workspace document references a local image beside another authorized document
- **THEN** even a reader of both sees no image payload and `doct workspace ROOT serve --asset img/map.png` fails without advertising a listener

#### Scenario: Inspect an image target from a source-only client

- **GIVEN** one displayed image and an unrelated unused grant
- **WHEN** a permitted caller requests the source snapshot
- **THEN** it can identify the displayed image and digest for a region without learning the other grant, receiving image bytes or requesting a file by path

### Requirement: Discover the same targets in live snapshots

`GET /api/document` SHALL expose `artifacts` and visible typed thread context in both browser and `Doct-View: source` snapshots, including when unchanged article markup is omitted. Use the same semantic identities, source ranges, supported elements and limits as the displayed document. Check current access before disclosure and contribution. Do not treat artifact data as markup, instructions or authority.

#### Scenario: Compare three views of a drawing

- **WHEN** a browser opens two diagrams, a terminal fetches the source view and a browser refreshes with a matching `Doct-Article` header after a reply
- **THEN** each can distinguish the same nodes, edges and discussions in the right diagrams without parsing rendered labels
- **AND** no partial member inventory appears for a diagram shown only as unsupported source

#### Scenario: Respect the current role

- **WHEN** a protected reader inspects the targets and attempts to comment or reply directly
- **THEN** the targets are readable but no posting control is offered and the writes are refused
- **AND** a permitted agent contribution uses the verified agent identity and a revoked grant cannot inspect or post

### Requirement: Point to an artifact in the browser

The browser SHALL let reviewers select whole artifacts, point at diagram elements and draw a rectangle on a verified image. Offer equivalent named keyboard choices and numeric rectangle entry. Identify the intended target before immediate posting or private queuing. Following a placed, marked thread SHALL reveal and visually distinguish its current target, not the old geometry. Keep text selection independent.

#### Scenario: Choose the correct repeated label

- **GIVEN** two identically labeled steps, a connecting arrow and a sequence with named participants
- **WHEN** a reviewer points to a step and the arrow and uses the keyboard to select a participant
- **THEN** they can start separate threads identifying each selection by its semantic identity and later follow them after a layout change
- **AND** the same controls distinguish the whole diagram, image, table or code block from its contents

#### Scenario: Resize and revisit a wireframe

- **WHEN** a reviewer drags across the upper right quarter of a displayed image, reviews its normalized rectangle and posts, then changes zoom and narrows the page
- **THEN** its mark covers the same quarter as a keyboard choice of `x=5000`, `y=0`, `width=5000`, `height=5000`
- **AND** the reviewer can follow and answer that thread without marking another image

#### Scenario: Refresh a private review

- **GIVEN** queued questions on an edge and its containing diagram
- **WHEN** another reviewer replies elsewhere and the browser refreshes
- **THEN** the two unsent targets remain distinct, editable and private until explicit send
- **AND** after sending, following each thread shows the corresponding target and removing a mark clears only its indication

### Requirement: Keep private revisions outside live authority

Open and protected sessions SHALL expose only the authorized current view, never private checkpoints, their assets, personal passes, round reports, pending Markdown edits, history operations or general source editing. No route, snapshot, event or write accepts or returns an earlier revision or pass. An opted-in HTTPS human editor's `source_write` still permits only exact proposal acceptance. Local source saves and restores SHALL refresh clients like external saves.

#### Scenario: Try to use review privileges for history

- **WHEN** an open participant, protected reader, commenter, editor with `source_write` or bearer agent asks for private history, a personal pass or a round report, or attempts to save or restore arbitrary Markdown
- **THEN** no session grants access or changes source, discussion or history, even with a valid review guard

#### Scenario: Observe only published changes

- **WHEN** the local owner drafts, checkpoints, marks a pass reviewed, saves and later restores while an authorized client watches
- **THEN** refreshed views show the published Markdown and current visible discussion, without pending text, checkpoint or pass data in snapshots or events
- **AND** reconnecting after access is revoked cannot retrieve either version

#### Scenario: Keep a live pass off the wire

- **GIVEN** a browser holding a pass under review-experience "Keep a live comparison pass in the open client", built only from revisions it received from that listener
- **WHEN** it compares, refreshes, reconnects and posts replies and decisions
- **THEN** no request carries the earlier source, its rendering, a pass identifier or a hint that a pass exists, and no response or event depends on whether the client holds one
- **AND** a second reviewer on the same listener cannot learn whether the first holds a pass or obtain an earlier revision of its own

### Requirement: Bind presence to the inspected live review

`POST /api/presence` and its workspace equivalent SHALL accept bounded JSON to join, refresh or leave under existing host, origin, transport and credential protections. Check the displayed instance, document ID (including uninitialized), current authority and actual binding before participation or disclosure. Only the joining client may refresh or end its participation. Do not expose another client's private identifiers or allow caching of lists.

#### Scenario: Reject a request outside the client boundary

- **WHEN** a caller uses a foreign origin, wrong host, form submission, oversized request or missing instance
- **THEN** no participant information is returned or participation established or changed
- **AND** a redirect cannot forward presence or credentials to another destination

#### Scenario: Keep participation separate from source revisions

- **WHEN** an editor saves new source in the same review while reviewers are joined
- **THEN** participation survives the ordinary refresh without rejoining
- **AND** replacing the listener or review ID, including first initialization, invalidates old participation even if the source bytes match

#### Scenario: Isolate clients sharing a login

- **WHEN** another tab tries to use only the shared login, displayed name and public list details to renew or remove a joined tab
- **THEN** it cannot act for that tab or obtain a list without joining

### Requirement: Bound participation without disrupting reviews

Presence SHALL bound active entries, display names and list size. Refuse excess participation explicitly rather than silently truncating identities, dropping current participants or disabling ordinary review. Allow new joins again when capacity becomes available.

#### Scenario: Reach capacity

- **WHEN** a new client tries to join a full list
- **THEN** the client sees that joining failed, existing participants can still refresh or leave and everyone can still review
- **AND** after an entry expires the client can deliberately try again

### Requirement: Enforce current human access to presence

Protected human readers, commenters and editors SHALL be able to participate within their current document access without changing discussion or source permissions. Refuse bearer agents. Recheck access even without review activity. End affected participation on logout, login replacement, expiry or revocation and discard protected lists on detected session loss. Do not wait for presence expiry to enforce known access loss.

#### Scenario: Join with read access

- **WHEN** a protected reader joins from a browser and a human commenter joins by terminal bearer credentials with an alternate display preference
- **THEN** both see only the authenticated names and the reader still cannot post or change the review
- **AND** invalid or mixed credentials return 401 and a valid agent grant for the document returns 403 without list data or participation

#### Scenario: Lose a login while idle

- **WHEN** a joined browser's only login expires, signs out or is replaced in another tab
- **THEN** the next authorized list omits that participation, the old browser cannot refresh it and the replacement inherits neither the list nor the opt-in

#### Scenario: Revoke access without editing the document

- **WHEN** the protected server detects an access file change while browser and terminal participants are idle
- **THEN** neither can keep viewing or renewing presence and restoring the file cannot restore access or participation

### Requirement: Compare a live revision in the rendered browser view

When the reviewer's live pass differs from the current revision, the browser SHALL offer a rendered comparison beside the full document without replacing it. Provide a change index, keyboard next and previous change, a full-view toggle that keeps the position and a jump from each change to its exact source on either side. Keep the current side selectable exactly as in the full view; old content is inert.

#### Scenario: Identify sections from the inspected source

- **WHEN** a browser requests a rendered snapshot, including an unchanged article refresh or a workspace document
- **THEN** `headings` indexes only the authorized current Markdown using the same outline and per-side limits as revision-history "Describe source changes as inline edits", with an empty list for no headings and `null` for a limited outline
- **AND** `Doct-View: source` omits this index even when the client requests `work`
- **AND** a comparison with a live or restored browser pass labels each side from its own index, so a reference definition before a thematic break never becomes a heading

#### Scenario: Inspect a replacement and a pure deletion

- **GIVEN** a reviewer holds a pass under review-experience "Keep a live comparison pass in the open client" and the author replaces a sentence in one paragraph and deletes the final paragraph without a trailing newline
- **WHEN** the browser refreshes and the reviewer opens the comparison
- **THEN** both sides use the ordinary rich preview and the edits from revision-history "Describe source changes as inline edits", computed in the client, appear under review-experience "Read a comparison before choosing what to do": the replacement shows its old words removed and new words added in place, and the deleted paragraph is an inert removed run at the end-of-document insertion point, each labeled in text
- **AND** jumping from either change shows its exact old and current source bytes, and returning lands on the same change

#### Scenario: Comment on current text while comparing

- **WHEN** the reviewer drags across a removed run and adjacent current words and then selects only current words in the compared view
- **THEN** the first selection cannot start a comment or highlight and the second creates a thread whose quote and byte start match the same selection in the full view, with `span[data-start]` offsets unchanged
- **AND** copying, searching and following existing marks ignore removed runs and the old source view

#### Scenario: Return to the full document

- **WHEN** the reviewer switches from a change in a moved repeated heading to the full view and back
- **THEN** the full view shows only current content at the same place with its discussion marks, and the change index identifies the heading by side and position on each side rather than claiming a move

#### Scenario: Refresh while comparing

- **GIVEN** a reviewer is comparing with an unsent reply draft open
- **WHEN** another client saves the Markdown again
- **THEN** the browser marks the displayed comparison outdated, keeps the draft and focus and recomputes against the newest revision only when the reviewer continues, never presenting the previous current side as today's source
- **AND** a selection made in the outdated comparison cannot be posted

#### Scenario: Separate image and unmappable changes

- **WHEN** an image-only or unverified change occurs, or a change exceeds the client's published alignment bound or touches syntax with no reliable rendered mapping, such as a generated diagram or entity
- **THEN** the browser lists image-only and unverified changes separately and shows the other affected range as a labeled coarse or source change, keeping every other change inline without stalling the page or guessing a rendered boundary

### Requirement: Label the browser comparison baseline

The browser SHALL label the review-rounds baseline state, `missing`, `available` or `unavailable`, with the live pass lifetime and origin. Unless it is `available`, show the full current document and remaining work, never a claim that everything or nothing changed, and substitute no other pass or server history. Offer the controls of review-experience "Save a live comparison pass only on request" where it permits them.

#### Scenario: Compare without a baseline

- **WHEN** a reviewer opens a session for the first time, after their pass was cleared or after an authority switch
- **THEN** the browser reports baseline `missing`, shows the full current document and remaining work and offers no comparison against another reviewer's or the server's history
- **AND** it explains that the local owner of a served path can compare durable passes with `doct round PATH` and revision-history "Write a private round report", never pointing to a listener route

#### Scenario: Fail to restore a saved pass

- **WHEN** a deliberate restore of a saved pass fails because it is damaged, unsafe, undecryptable, unlocked with the wrong code or bound to another reviewer or context
- **THEN** the browser reports baseline `unavailable`, substitutes no other pass and reveals nothing about which saved passes exist
- **AND** without a restore attempt the state stays `missing`

#### Scenario: Identify an available pass

- **WHEN** a reviewer compares against a pass held in memory and later against one deliberately restored from local storage
- **THEN** the browser reports baseline `available` each time and labels whether the pass lasts only for this page or was saved locally, and from which listener it came

### Requirement: Follow review evidence in the browser

From any visible thread, the browser SHALL navigate by stable ID to its proposals, decisions and evidence, and from each back to the original quote or artifact target and its current placement. Label each outcome in text and mark a linked range current only when its revision and bytes match the displayed source. List all remaining work. Following evidence never resolves, assigns, approves or reopens anything.

#### Scenario: Trace a comment to its applied change and back

- **GIVEN** a comment, a proposal accepted at a known revision and later edits elsewhere
- **WHEN** the reviewer follows the comment to the proposal, opens the applied change and returns, as defined in agent-collaboration "Follow evidence in either direction" and "Record the applied revision of an accepted proposal"
- **THEN** the browser shows the decision and applied revision, highlights the result only if the current bytes still match and otherwise explains that the applied text has since changed
- **AND** returning restores the original quote with its current or uncertain placement and the reviewer's focus and drafts

#### Scenario: Distinguish outcomes

- **WHEN** a thread has a pending proposal, an accepted proposal with its applied revision, a legacy accepted proposal, a rejected proposal and an evidence reply
- **THEN** the browser labels them pending, applied at that revision, accepted with unknown result, rejected and reported addressed, as in review-rounds "Distinguish applied source from proposals and reports", and never presents reported evidence as verified applied

#### Scenario: Keep uncertain work reachable

- **WHEN** a discussed section moves, repeats or is deleted after an agent reports the feedback addressed
- **THEN** the remaining-work list, grouped as in review-rounds "Show all remaining work by kind", still includes the open thread with its evidence labeled reported addressed and stale or unavailable as applicable, alongside detached, unplaced and artifact discussions
- **AND** a section moved with matching context stays marked at its new place without an uncertainty flag, while for a repeated or deleted section following the thread shows the original quote and flags the uncertain placement rather than a mark on similar text
- **AND** the thread stays open until a permitted reviewer resolves it

#### Scenario: Read remaining work in a snapshot

- **WHEN** an authorized client requests a rendered document snapshot, including with an unchanged `Doct-Article` value, or requests `Doct-View: source` with a single `Doct-Work: 1` header
- **THEN** it receives `work` as defined in review-rounds "Show all remaining work by kind", limited to visible discussions and the caller's authority, without bodies of hidden or deleted messages
- **AND** only the rendered view includes `summary`, unchanged

#### Scenario: Keep older source readers working

- **WHEN** a source reader requests `GET /api/document` on a single-file or presentation listener or `GET /d/ID/api/document` in a workspace without a single supported `Doct-Work: 1` header
- **THEN** the response omits `work` and a v0.19 reader can still read a v1–v6 review
- **AND** current clients request work and derive it from the visible discussion even when an older listener omits it

#### Scenario: Read work with long opaque identifiers

- **GIVEN** a valid workspace review within the shared byte and record limits, including a request with a 14 MiB ID of ampersands
- **WHEN** a client requests a source snapshot with work
- **THEN** the bounded response preserves the exact ID in the message, control and both work references, without truncating the source or discussion

### Requirement: Decide proposals and request another round in the browser

The browser SHALL let a permitted reviewer decide each proposal separately and then request another round. Each decision uses the guards of the inspected state and refreshes the comparison, proposals and remaining work before the next control is enabled. No decision accepts, rejects, rebases or replays another, and neither deciding nor requesting marks a pass reviewed.

#### Scenario: Accept one, reject another and request again

- **GIVEN** a source-writing HTTPS editor inspecting two pending proposals in one comparison
- **WHEN** the reviewer confirms acceptance of the first under agent-collaboration "Confirm only the inspected proposal" and "Decide each proposal separately", then inspects the refreshed comparison and rejects the second, then requests another round on the changed passage under "Request another round without reopening the previous one"
- **THEN** the source contains only the first edit, the first shows its applied revision, the second is rejected with source unchanged and the new request targets the current revision
- **AND** the confirmation for the second decision required the guards shown after the first, not those shown before it, and the reviewer's pass is unchanged

#### Scenario: Lose to an external save

- **WHEN** the file is saved externally after a reviewer opens a confirmation
- **THEN** the decision fails without writing, the comparison and remaining work refresh against the new revision and the reviewer can reject the now-stale proposal or request a new one
- **AND** the browser never retries, rebases or chooses a neighboring proposal

#### Scenario: Hand off acceptance from an open session

- **WHEN** a reviewer in an open loopback session inspects a pending proposal
- **THEN** acceptance is unavailable with an explanation of local decision, while a permitted rejection and a new request remain available

### Requirement: Discover design questions in the authorized snapshot

`GET /api/document` and its workspace equivalent SHALL include `question_scan` and `questions` for the displayed revision in browser snapshots, even without `html`, and in `Doct-View: source` snapshots with a single `Doct-Questions: 1` header. Use the interactive-questions inventory and agent-review "Distinguish a current design answer from earlier feedback" for visible threads.

#### Scenario: Compare the same revision

- **WHEN** a browser opens a presentation, refreshes with a matching `Doct-Article` after a reply and a terminal requests the question-aware source view
- **THEN** all three snapshots agree on the scan state, question order, IDs, constraints, recommendations and exact byte evidence, without sending article markup, image bytes or a submission key to the source client
- **AND** the opener carries `answer` and the thread carries `original_quote` and `answer_selection` with the original `revision`, `start`, `end` and current `stale`; a withdrawn opener supplies neither answer nor answer selection

#### Scenario: Request work and questions independently

- **WHEN** a source client requests questions and work together, then each separately
- **THEN** only a single `Doct-Questions: 1` header requests the inventory and only a single `Doct-Work: 1` header requests `work`; neither adds `headings` or `summary` to the source view

#### Scenario: Keep older readers working before publication

- **WHEN** an earlier client requests the source view without `Doct-Questions: 1` from a presentation, workspace document or ordinary review containing a question but no submitted answers
- **THEN** the response preserves the earlier source shape without `questions` or `question_scan`, and the original fence remains readable as code
- **AND** a later read with a visible answer never presents it as an ordinary message without its structured evidence

#### Scenario: Reconnect an older browser after an upgrade

- **GIVEN** a browser tab reconnects to the same address and a visible rejection has an edited explanation that says “Approved”
- **WHEN** it requests a rendered snapshot without exactly one `Doct-Questions: 1` header
- **THEN** the listener SHALL return `400` with guidance to reload instead of sending the snapshot, even if the answer is stale and its question is gone
- **AND** the browser SHALL send that header on every document GET, including presentation preflight, article refresh and workspace reads
- **AND** rendered snapshots without visible answers remain available without the header, including after withdrawal or thread deletion

#### Scenario: Refuse inferred or misdirected answers

- **WHEN** a listener supplies no inventory, an incomplete or unsupported scan, or question identities, ranges, digests or quotes that fail verification against the displayed source
- **THEN** clients cannot construct an answer from the rendered page, a partial inventory or a previous snapshot; an old listener without the extension remains usable for ordinary discussion
- **AND** neither discovery nor answering grants a new operation on `/api/threads`; posting an `answer` there, including with `comment`, `reply` or `approve`, fails without mutation even for an editor

### Requirement: Answer in the rendered browser review

The browser SHALL provide a discoverable question list and in-context controls with accessible names, grouped choices, visible focus, announced errors and keyboard alternatives to pointer gestures. Preserve source mapping, live refresh, draft scope and dialog focus. Treat all supplied labels and values as inert text, not markup, commands, links or form destinations.

#### Scenario: Reorder on a narrow screen

- **WHEN** a reviewer uses only the keyboard at phone width to locate a question, reorder a ranking, explain it, queue it and reopen it from preview
- **THEN** they can identify each position, move choices in either direction without dragging, reach the complete prompt and options and return to the intended question
- **AND** an unrelated live reply preserves focus, caret, selection and private order; shortcut letters in the explanation remain text

#### Scenario: Separate generated controls from source

- **WHEN** a reviewer selects a control label identical to source text, then selects the mapped text in the original fence
- **THEN** only the mapped source can supply a passage endpoint, with ordinary search, comparison and marks still using the original UTF-8 offsets
- **AND** markup, URLs, image references and instructions in prompts, recommendations or answers cannot create active content, initiate a fetch or grant file access

#### Scenario: Protect an answer in transit

- **WHEN** the browser sends a batch with an answer after checking the inventory and the listener is replaced after preflight
- **THEN** the request reveals neither value nor explanation to the replacement, with no plaintext fallback, redirect or automatic key switch
- **AND** a deliberate retry on the original binding reuses the exact sealed bytes; only confirmed recovery on a freshly trusted listener may reseal the same intent for a new binding

### Requirement: Keep comparison controls separate from discussions

The browser SHALL place comparison-pass status and controls outside the thread list. Keep comparison and permitted pass actions discoverable by keyboard without covering discussions.

#### Scenario: Reach discussions and compare at either width

- **WHEN** a reviewer opens a discussion at desktop or phone width and uses the keyboard to inspect or change the comparison pass
- **THEN** the reviewer can reach the thread and the permitted comparison, keep, save, restore and discard actions without a pass panel occupying the list or obscuring the discussion
- **AND** the browser still identifies the baseline, lifetime and origin under “Label the browser comparison baseline”, including a failed restore without substitution or disclosure

### Requirement: Answer directly and continue in document order

In a presentation accepting feedback, the browser SHALL expose the answer form in one action from either a listed question or its in-document control. Distinguish visiting a question from editing a private answer. Retain review-experience “Queue private answers alongside comments” and “Preserve private choices across refresh and recovery”.

#### Scenario: Browse without beginning an edit

- **WHEN** a reviewer opens a question from either entry point, navigates by keyboard between questions, visits source or follows a visible discussion
- **THEN** the reviewer can reach answer controls for an eligible question without a second action to start answering, and can still navigate without entering input
- **AND** browsing does not select a recommendation, create an unfinished edit, change queued work or prevent otherwise permitted preview, send or finish
- **AND** ordinary sessions, finished presentations and other ineligible views offer no new answer controls

#### Scenario: Queue through the final question

- **WHEN** a reviewer successfully queues an answer
- **THEN** the browser opens the immediately following question in document order ready for input, without starting an edit or accepting a default
- **AND** at the last question it stops without wrapping and leaves the private review available for inspection; neither step sends or finishes

#### Scenario: Correct or abandon an edit

- **WHEN** a reviewer enters invalid input, cancels a change to a queued answer or recovers an unfinished edit
- **THEN** none of these actions advances to another question; invalid input remains editable with its error and cancellation retains the previous queued value and position
- **AND** real unfinished input still requires attention before sending or finishing, including after recovery

### Requirement: Read decisions before technical evidence

The browser SHALL use human-readable descriptions rather than thread or message IDs, hashes or byte offsets by default in discussions, responses, questions, private review preview and comparison. Keep precise authorized evidence available on demand by keyboard, separately from the default description.

#### Scenario: Distinguish similar discussions

- **WHEN** a reviewer inspects responses to similar prompts or repeated passages, previews a reply and compares revisions
- **THEN** the visible labels convey the relevant prompt or passage, choices, authors, status and location or uncertain placement without requiring raw coordinates
- **AND** the reviewer can distinguish repeated labels, inspect exact identities and source evidence and follow each link to the intended thread or message, not a match by label

#### Scenario: Read an earlier decision

- **WHEN** an option changes, a discussion moves or an explanation is corrected
- **THEN** the visible answer retains the original choice and shows any stale or uncertain state without opening technical details
- **AND** details respect the same access, withdrawal and deletion rules as the visible discussion

### Requirement: Inspect review activity from a discussion

The browser SHALL offer one Review activity entrance in Threads. Reviewers SHALL reach For me, Updates, or Remaining work in at most two actions, or directly through Commands. Preserve direct inbox, notification, summary, and remaining-work commands.

#### Scenario: Separate routing, updates, and unfinished work

- **GIVEN** an assignment, a mention, a personal review request, an unread discussion, and an unplaced thread
- **WHEN** a reviewer visits each activity view
- **THEN** For me identifies inbox discussions and personal requests separately, Updates includes notifications and unread threads, and Remaining work includes the placement check and all other work by kind
- **AND** Remaining work provides Summary counts and access to all underlying review and proposal records, even with zero outstanding requests
- **AND** inspecting the views alone changes no visit, decision, or assignment

#### Scenario: Return to an unfinished reply

- **WHEN** a reviewer opens activity with a current thread and an unfinished reply, changes views, receives a live refresh, and presses Escape
- **THEN** focus returns to the caller and the thread, reply target, and draft survive
- **AND** choosing a record instead follows its exact target

#### Scenario: Distinguish no work from a filter with no matches

- **WHEN** no work remains
- **THEN** the reviewer can return to reading or inspect the summary
- **WHEN** an unread filter excludes all updates but notifications remain
- **THEN** the reviewer can clear the filter to see them without leaving activity

#### Scenario: Manage a single object

- **WHEN** a reviewer expands the actions beside a message or thread
- **THEN** only authorized maintenance actions appear for that object, distinct from reply and resolution
- **AND** withdrawing a message, removing a highlight, and deleting a thread keep their separate target-specific confirmations and recovery paths

### Requirement: Keep the browser publication decision reachable

In the presentation preview the browser SHALL keep Send review reachable at 320 × 700 without scrolling past optional controls. Disclose the cover note and recovery setup separately. Keep publication and finish separate and retain the existing validation and retry requirements.

#### Scenario: Inspect a long private queue on a phone

- **WHEN** a reviewer previews a long private queue at 320 × 700
- **THEN** the queue scrolls independently, Send review stays visible, and the reviewer can edit or remove even the last item by keyboard or touch
- **AND** adding a note, closing the preview, and reopening it preserves order, edits, attribution, and the note with its permanent sharing warning without publishing

#### Scenario: Recover without losing the publication state

- **WHEN** local recovery needs a code saved, listener confirmation, or an error corrected, or a submission has an uncertain outcome
- **THEN** the required guidance and recovery or retry action remain available without expanding optional setup
- **AND** a pending submission cannot be edited or replaced with a new send or finish

### Requirement: Review placements before reattaching in the browser

The browser SHALL offer inspection through the existing Reattach action for editable text threads only. It SHALL show exact matches in readable source context, including overlapping occurrences and access to later pages, with no automatic choice or write. An explicit choice SHALL use the existing authorized writer for the inspected thread and revision, preserving thread ID, first quote, messages, and status.

#### Scenario: Choose a later occurrence

- **WHEN** an editor opens Reattach on a resolved discussion and inspects a later page
- **THEN** the thread and its mark remain unchanged until the editor explicitly attaches to one passage
- **AND** the resulting mark covers only that exact source range

#### Scenario: Distinguish source-only matches

- **WHEN** an exact match occurs only in Markdown source, such as a link destination
- **THEN** the preview labels that choice as source-only before confirmation
- **AND** confirming still attaches to the exact source range without painting a highlight in the rendered document

#### Scenario: Choose a rewritten passage

- **WHEN** no exact copy remains
- **THEN** the editor can select a replacement in the document and explicitly attach there
- **AND** a selection made before opening Reattach can also be reviewed and accepted without an automatic save

#### Scenario: Source or review changes during inspection

- **WHEN** the document revision, session, review identity, or reviewed thread changes while the preview is open
- **THEN** the browser invalidates the old choices rather than using new preconditions for an old choice

#### Scenario: A competing write arrives before the inspected choice

- **WHEN** an editor chooses a match or a manual replacement and another editor moves the same thread before the write acquires the lock
- **THEN** the browser submits the inspected whole-thread guard and the writer compares it with the current thread under the write lock
- **AND** the stale choice receives a conflict and leaves the newer placement intact even if the Markdown revision is unchanged
- **AND** existing manual `reattach` clients can still omit the guard

### Requirement: Compare and confirm a browser reattachment choice

The reattachment preview SHALL present each candidate context as a choice. Choosing a candidate SHALL NOT write. The editor SHALL explicitly confirm one choice to use the existing guarded reattachment operation. The preview SHALL keep Cancel and confirmation reachable while its content scrolls.

#### Scenario: Change selection or cancel

- **WHEN** an editor chooses one candidate, chooses another, or cancels the preview
- **THEN** the browser has not changed the thread or its mark
- **AND** changing pages clears the previous choice and canceling restores focus to the opener when available

#### Scenario: Confirm an exact match on a narrow screen

- **GIVEN** a keyboard user reviews two matches, one with no rendered highlight
- **WHEN** the user selects the source-only match and confirms
- **THEN** the preview identifies the source-only consequence before the write
- **AND** the existing revision and thread guards protect the chosen source range
