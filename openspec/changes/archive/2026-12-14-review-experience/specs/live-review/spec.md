## MODIFIED Requirements

### Requirement: Protect the local browser boundary

The server SHALL restrict the request host to the listener, reject cross-origin browser access and require bounded JSON mutation requests with an `application/json` media type. The browser SHALL treat Markdown and review data as untrusted, without executing supplied markup or automatically loading external resources.

#### Scenario: Block a foreign page's write

- **WHEN** a POST to `/api/threads` carries a foreign browser origin, a foreign Host header or a form content type
- **THEN** the server rejects it without changing the review

#### Scenario: Render hostile input safely

- **GIVEN** Markdown with raw executable HTML, an unsafe link and a remote image, and a reply containing HTML
- **WHEN** a reader opens the review
- **THEN** the reply can use passive Markdown formatting but supplied HTML remains literal inert text, supplied code cannot execute and rendering makes no remote request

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

## ADDED Requirements

### Requirement: Guard interactive posts against review replacement

`POST /api/threads` SHALL accept optional string `expected_document_id` on `comment` and `reply`. Browser and terminal SHALL supply the displayed review ID on new and restored comments and replies, including an explicit empty string for a review not yet initialized. Check the expectation against the current review under the write lock for both local and live interactive writes, in addition to existing preconditions. Omission by earlier clients SHALL preserve existing behavior.

#### Scenario: Replace a review between inspection and send

- **GIVEN** an unchanged source and server instance but a replacement sidecar with a different review ID reusing the same thread ID
- **WHEN** a browser or terminal sends a reply with the previously displayed review ID
- **THEN** the write fails as stale without modifying either file and HTTP returns 409

#### Scenario: Distinguish missing review from omitted expectation

- **WHEN** another writer initializes a review before a comment carrying `expected_document_id` set to the empty string acquires the lock
- **THEN** the comment fails without altering that review
- **AND** the same expectation succeeds on a still-uninitialized target when the other checks pass

#### Scenario: Reject an invalid expectation

- **WHEN** a caller supplies `null`, a non-string value or `expected_document_id` on an operation other than comment or reply
- **THEN** the server returns 400 and writes nothing

#### Scenario: Observe initialization in a live editor

- **WHEN** an uninitialized review acquires its first ID while a reviewer is typing a new comment
- **THEN** only a still-active ordinary composer on unchanged instance, source and exact selection may continue against that newly displayed ID
- **AND** the client never migrates stored or restored drafts to the initialized review
