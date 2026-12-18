## MODIFIED Requirements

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

## ADDED Requirements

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
