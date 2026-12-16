## MODIFIED Requirements

### Requirement: Share revision-guarded operations

`POST /api/threads` SHALL accept only JSON `op` values `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread`, `undo` and guarded collaboration operations. Require `revision` and operation fields. Apply local `start` rules, validation and serialized writes. Return `document_id`, `revision` and any affected visible `thread`, or JSON `error` (409 for stale revision, instance or target).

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

`doct read`, `artifacts`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread`, `undo`, `link` and `trash` SHALL accept an HTTP or HTTPS session base URL instead of a path, preserving output and error contracts with the URL as JSON `path`. Never infer or replace a target guard or undo ID or automatically replay a mutation. `purge` SHALL reject URLs even for preview.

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

## ADDED Requirements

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
