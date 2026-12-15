## MODIFIED Requirements

### Requirement: Share revision-guarded operations

`POST /api/threads` SHALL accept JSON `op` only for `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread`, `undo` and guarded collaboration operations. Require `revision` and applicable `id`, `quote` and `body`. Use local `start` rules, validation and serialized storage. Return `document_id`, `revision` and any affected visible `thread`. Return JSON `error` on failure and HTTP 409 for stale revision, instance or target.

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
- **AND** the browser includes that identifier in every write, while other clients may omit it only for open `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` and `reattach` requests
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

### Requirement: Guard interactive posts against review replacement

`POST /api/threads` SHALL accept optional string `expected_document_id` on `comment` and `reply` and require it for collaboration writes. Browser and terminal SHALL supply the displayed review ID on new and restored comments and replies, including an empty string if uninitialized. Check under the same write lock as other preconditions locally and remotely. Preserve earlier clients' behavior on omission for ordinary comments and replies.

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

## ADDED Requirements

### Requirement: Guard collaboration writes on the inspected discussion

For `assign`, `unassign`, `request`, `complete`, `approve`, `suggest`, `accept` and `reject`, HTTP SHALL require the displayed `instance`, `revision`, `expected_document_id`, whole-thread `guard` and target `id`. Target the thread for routing, requesting or proposing, the request message for responses and the suggestion for decisions. Check authority and review identity against the locked target even on loopback.

#### Scenario: Identify a contribution

- **WHEN** a client assigns or requests with `assignee`, submits a question or evidence with `body` or suggests with `replacement`
- **THEN** the server attributes protected contributions to the authenticated actor and returns the affected current thread and resulting revision

#### Scenario: Propose a deletion explicitly

- **WHEN** a permitted contributor sends a valid guarded suggestion with an empty string replacement
- **THEN** it proposes deletion and leaves source unchanged
- **AND** missing or null replacement, inapplicable fields, malformed guards or a missing required precondition cannot create a proposal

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
