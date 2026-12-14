## MODIFIED Requirements

### Requirement: Share revision-guarded operations

`POST /api/threads` SHALL accept JSON `op` only for `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread` and `undo`. Require `revision` and applicable `id`, `quote` and `body`. Use local `start` rules, validation and serialized storage. Return `document_id`, `revision` and any affected visible `thread`. Return JSON `error` on failure and HTTP 409 for stale revision, instance or target.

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

- **GIVEN** a pending suggestion on the current revision
- **WHEN** a client posts `accept` with its ID and the matching revision, even with editor permission and the current instance
- **THEN** the server rejects the operation without changing either file

#### Scenario: Lose a race on the same revision

- **GIVEN** the browser holds a reply edit or a whole-thread confirmation while a local writer changes that target
- **WHEN** the browser submits its original guard, instance and unchanged source revision
- **THEN** the server returns 409 without replay or partial write
- **AND** a missing guard, missing instance or undo without the action ID also fails without mutation

### Requirement: Target a session from the CLI

`doct read`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen`, `reattach`, `edit`, `delete`, `unhighlight`, `delete-thread`, `undo`, `link` and `trash` SHALL accept an HTTP or HTTPS session base URL instead of a path, preserving output and error contracts with the URL as JSON `path`. Never infer or replace a target guard or undo ID or automatically replay a mutation. `purge` SHALL reject URLs even for preview.

#### Scenario: Supply protocol preconditions

- **WHEN** a user requests a URL write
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

## ADDED Requirements

### Requirement: Derive discussion powers from verified authority

Open loopback sessions SHALL allow reversible moderation without authenticating display names. In protected sessions readers SHALL NOT mutate. Commenters SHALL manage only verified own messages and undo only verified own actions. Editors SHALL moderate any message and alone among protected roles remove marks, delete threads and undo thread actions. Check every request, not just controls. No server SHALL offer purge.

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

The browser SHALL offer permitted actions, show edit time and editor alongside authorship and treat edits as untrusted text. Distinguish **Delete comment**, **Delete reply**, **Remove highlight**, **Delete thread** and resolution. Explain retention, confirm destructive choices and support cancellation, targeted undo and trash recovery. Open sessions SHALL allow a browser-local display default; protected sessions SHALL use the authenticated actor.

#### Scenario: Cancel a destructive choice

- **WHEN** a reviewer chooses Delete thread for a discussion with replies
- **THEN** the confirmation identifies the thread and warns that all its messages will be hidden but retained for recovery
- **AND** cancelling this choice, a single-message deletion or an edit changes nothing

#### Scenario: Keep the right mark and discussion

- **WHEN** a reviewer removes one overlapping highlight, edits a reply containing markup and deletes only the opening comment
- **THEN** the other mark remains, the unmarked discussion remains reachable and the edited reply is displayed as text with its edit metadata
- **AND** undo restores the selected comment without rolling back the edit

#### Scenario: Remember an open-session name

- **WHEN** a reviewer saves a display name, returns to the open review, changes it and clears it
- **THEN** the default follows those choices without storing a preference in the shared review or overriding a protected actor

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
