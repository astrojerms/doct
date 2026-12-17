## MODIFIED Requirements

### Requirement: Present one Markdown source without rewriting it

`doct present [FILE] [--asset RELATIVE ...] [--title TITLE] [--author PRESENTER] [--temporary|--persistent] [--addr HOST:PORT] [--host-activity DIR] [--wait] [--json]` SHALL take one local Markdown file or read Markdown to EOF from stdin when `FILE` is absent or `-`. Allow image grants only for a file presented in place. Preserve the exact UTF-8 bytes and derive the revision as for `doct read --json`. Limit the source and its review to 16 MiB each, including after writes.

#### Scenario: Reject oversized identities and invalid labels without truncation

- **WHEN** at admission the selected review's `document_id` exceeds 256 bytes or either title or presenter label is blank, invalid UTF-8 or longer than 4096 bytes
- **THEN** presentation fails without advertising a destination, shortening a label or rewriting an existing review
- **AND** values exactly at the byte limits are accepted when otherwise valid, including labels containing multibyte characters

#### Scenario: Present a file in place

- **GIVEN** `design notes.md` has no sidecar
- **WHEN** the host runs `doct present "design notes.md" --title "Worker storage" --author Ada`
- **THEN** the persistent review uses that file and initializes `design notes.md.doct.json` without inserting a title, attribution or markers in the Markdown
- **AND** presenting it again, including with `--persistent`, keeps the existing document ID, discussion and sidecar version; presentation metadata alone does not rewrite the review

#### Scenario: Review an answer from a closed pipe

- **WHEN** a host pipes Markdown to `doct present` or `doct present -` and closes stdin
- **THEN** doct serves a temporary managed copy with its own adjacent review in private per-user storage outside the project and keeps serving after EOF
- **AND** `--persistent` with the same input keeps a managed copy outside the project that is not eligible for temporary cleanup

#### Scenario: Try changes without sharing an existing discussion

- **GIVEN** a file already has a review with comments
- **WHEN** the host runs `doct present FILE --temporary`
- **THEN** the managed copy starts with identical source bytes but a fresh document ID and no discussion
- **AND** subsequent changes to the copy or its review do not change the supplied file or its sidecar

#### Scenario: Select the same repeated passage from either input

- **GIVEN** the source bytes are `# A\r\n\r\nCafé: worker and worker.` with CRLF line endings and no final newline
- **WHEN** reviewers open the printed browser and terminal destinations and select the second `worker`
- **THEN** both identify `worker` at UTF-8 byte range `[25,31)` on the revision of the unmodified input, whether read from a file or stdin

#### Scenario: Do not borrow a directory for managed input

- **WHEN** the host supplies `--asset wire.png` with stdin, even with `--persistent`, or with `present FILE --temporary`
- **THEN** launch fails without opening an image in the working or source directory, registering a session or announcing readiness

### Requirement: Announce a usable foreground review before waiting

`present` and `doct resume REVIEW_ID [--asset RELATIVE ...] [--addr HOST:PORT] [--host-activity DIR] [--json] [--wait]` SHALL run in the foreground. Once the binding is recorded and the listener is ready, immediately flush the review identity, title, presenter, storage kind and location, browser URL and runnable terminal command to stdout. Keep diagnostics on stderr. Do not require a reviewer, feedback or another read from stdin before announcing readiness.

#### Scenario: Connect two clients from the first line of structured output

- **WHEN** a host starts `doct present --wait --json` with a title and author and supplies the input
- **THEN** before any feedback, the host can read one complete newline-terminated JSON object with `event: "review.ready"`, `review_id`, `document_id`, `revision`, `title`, `author`, boolean `temporary`, `archived: false`, `path`, `url` and `tui`
- **AND** `path` is the absolute local source usable by existing file commands, `url` includes the actual listening port and `tui` is a runnable `doct tui URL` command containing no user-supplied labels or paths
- **AND** opening either destination immediately shows the same presentation, document and revision without setup; a published discussion change in one appears in the other

#### Scenario: Identify this listener to an opted-in host

- **WHEN** a host supplies `--host-activity DIR --json` to `present` and again to `resume` on the same review
- **THEN** each `review.ready` object additionally identifies that launch's live `instance`, matching the document snapshot and changing even on reuse of the address
- **AND** neither readiness nor the registration includes the activity directory or task state; omitting the option on a later launch preserves the ordinary ready format without `instance` and does not inherit activity monitoring

#### Scenario: Keep serving without waiting for a particular event

- **WHEN** a host starts a presentation without `--wait` and a reviewer finishes the review
- **THEN** the review stays readable at the printed destinations until the host stops the process; in JSON mode only the ready line was printed
- **AND** stopping the process closes the listener without leaving a detached server, recording a finish or deleting review data

#### Scenario: Stream through the final acknowledgement

- **WHEN** a host uses `--wait` and reviewers submit two rounds and then finish
- **THEN** after readiness the host receives the same events as `doct feedback` from cursor zero: `review.submitted` at cursors 1 and 2 and `review.finished` at cursor 3, each with the announced `review_id` and `document_id`, one JSON object per line with `--json`, without log output on stdout
- **AND** doct lets the finish acknowledgement complete before exiting; resuming with `--wait` announces readiness first and replays that presentation's events from the beginning

#### Scenario: Fail before advertising a destination

- **WHEN** the caller supplies multiple inputs or both storage flags, a read fails after a valid prefix, the Markdown is invalid UTF-8 or oversized, an existing review is unusable, local registration fails or the requested port is occupied
- **THEN** startup exits nonzero with a diagnostic on stderr, no stdout or working listener and no false active session
- **AND** doct neither presents partial input nor overwrites a user file, existing review or previous registration

### Requirement: Reopen the submitted artifact discussion

Presentation admission, resume and promotion SHALL validate v5 and v6 reviews and preserve original artifact targets, thread and message IDs and delivery history. Recompute placement against the bound source and that launch's image grants. A saved image identity SHALL NOT grant access, identify a new listener or change the Markdown revision.

#### Scenario: Resume a review of a replaced wireframe

- **GIVEN** a submitted region on a granted image and unchanged Markdown
- **WHEN** the host stops and resumes first without the grant and then with different bytes at the same granted name
- **THEN** the region is unplaced in both sessions, distinguishing unavailable evidence from a changed image; the old selection and cursor survive
- **AND** resuming with the original bytes explicitly granted verifies the same region again without rewriting the review

#### Scenario: Promote and resume a submitted diagram

- **WHEN** a reviewer submits an edge comment on a temporary answer and the host stops, promotes and resumes it
- **THEN** the same review, document, submission, cursor, thread, opener and edge identity remain available at the new location
- **AND** an ordinary CLI reply there is visible by ID without another submission or an implicit finish
- **AND** a reply queued in the live browser or terminal stays private until sent; after another stop and resume its committed message belongs to the same thread and its own submission, with no new selection

#### Scenario: Reject damaged target history

- **WHEN** presentation startup, resume or promotion encounters an invalid retained selection or inconsistent delivery binding
- **THEN** it fails without advertising a listener, publishing a destination, changing the registration or repairing the review

### Requirement: Try an inline comment without a project

`doct demo [--json]` SHALL start a fresh foreground `present` session with a built-in Markdown sample, private managed temporary storage, and the default open loopback listener. It SHALL require no project, stdin, agent, or network service and grant no asset access. The sample SHALL use the same presentation controls, discussion storage, and lifecycle as any other temporary presentation. Neither draft recovery nor host activity SHALL be enabled by default.

#### Scenario: Start with only a working binary

- **GIVEN** a fresh home and an empty working directory
- **WHEN** a reviewer runs `doct demo` with stdin still open
- **THEN** once ready, it prints the actual loopback URL, a runnable `doct tui URL` command for another terminal, and a short first action identifying a passage to comment on and how to send the review
- **AND** it explains how to stop the foreground process, then run `doct archive REVIEW_ID` and `doct cleanup REVIEW_ID` with that sample's actual ID in both commands
- **AND** it neither reads a project nor writes in the working directory

#### Scenario: Use the existing ready record

- **WHEN** the user starts `doct demo --json`
- **THEN** stdout contains only the normal newline-terminated `review.ready` object with `review_id`, `document_id`, `revision`, `title`, `author`, `temporary: true`, `archived: false`, `path`, `url`, and `tui` while the process keeps serving
- **AND** both destinations immediately open the same fresh review without any submitted feedback

#### Scenario: Measure a first saved comment in either client

- **GIVEN** separate first runs with clean profiles and a working binary
- **WHEN** a reviewer follows the browser route or the live terminal route, chooses a name, selects the suggested text, and queues a comment
- **THEN** the comment stays private until the reviewer previews and sends the review, without setting up recovery or a host
- **AND** each route targets under 60 seconds from launching demo to saving the comment, measured separately and identified as manual or automated
- **AND** after stopping, the CLI can still read the submitted thread with the selected quote, reviewer, and message on the unchanged sample

#### Scenario: Continue the sample without an agent

- **WHEN** the reviewer starts a reply to the submitted comment in either client
- **THEN** it joins a new private draft with the same preview, optional recovery and explicit send as on a real design
- **AND** the sample neither claims a host is working nor requires a chat task to read or send discussion

#### Scenario: Remove only this sample

- **GIVEN** two runs with different review IDs, document IDs, and managed pairs, and an unrelated project review
- **WHEN** the reviewer stops the first run and follows its printed archive and cleanup commands
- **THEN** only the first registration and its verified managed pair disappear; the second sample and the project review remain usable
- **AND** neither stopping alone nor attempting cleanup while active or unarchived deletes a sample

#### Scenario: Refuse other inputs or failed startup

- **WHEN** a user supplies a file, `--asset`, `--addr`, `--host-activity`, or another unsupported argument, or registration or listener startup fails
- **THEN** demo exits nonzero with a diagnostic on stderr, empty stdout, no working listener, and no false active session

## ADDED Requirements

### Requirement: Choose encrypted recovery for one private review draft

The browser and live terminal SHALL offer keyboard-accessible controls to enable local recovery for one presentation draft, unlock it or deliberately discard it. Start each new draft in memory only. Explain the choice before saving: use a trusted page and profile, keep the random recovery code separately, and expect no recovery after losing the code or the local data. A display name, review link or session command SHALL NOT unlock a draft.

#### Scenario: Enable recovery while composing

- **WHEN** a reviewer enables recovery partway through writing a reply or before preparing feedback or finish
- **THEN** the client gives that reviewer a fresh cryptographically random code to keep out of band and identifies where recovery will work
- **AND** it saves the current work and subsequent changes with authenticated encryption, a fresh nonce per save and authenticated binding to a random draft identity, exact reviewer name, `review_id` and `document_id`
- **AND** sending and confirming that round does not enable recovery for the next one

#### Scenario: Inspect local storage without the code

- **GIVEN** a reviewer has saved a draft, including an unfinished edit, quote, reply and cover note
- **WHEN** another person inspects the client storage, including names, indexes and temporary files, or opens the same review under the same display name
- **THEN** there is no readable draft index, attribution, target, text or recovery key in the saved records, and the client does not reveal whose work is present or offer a preview
- **AND** doct never puts the code or key in a URL, command line, history, logs, preferences, shared review, host state or network request, or shares it with another tab; unlocking is local, not a server login

#### Scenario: Save only in the chosen client

- **WHEN** the reviewer enables recovery in the browser
- **THEN** the encrypted draft is confined to that browser profile and origin in IndexedDB; the client explains that eviction, clearing storage or changing scheme, host or port can prevent recovery
- **AND** the terminal instead uses private storage in the current user's profile outside the project and session registry, with owner-only directories (`0700`) and files (`0600`), rejecting unsafe ownership, permissions, links, substituted paths and special files without following or modifying them

#### Scenario: Unlock or discard one of two drafts

- **GIVEN** two saved drafts for the same reviewer and presentation
- **WHEN** the reviewer returns to the matching review and deliberately supplies one code
- **THEN** the client authenticates and checks the complete record before exposing that draft, without replacing unrelated in-progress work or sending anything
- **AND** explicitly confirming discard of that unsent draft removes only its matching local copy and active work, not the other draft or any shared discussion; reopening cannot recover the discarded copy
- **AND** a wrong code, different author even by case, different review or document, corrupt record or swapped ciphertext cannot reveal, clear or overwrite the saved work

### Requirement: Save the complete draft before claiming recovery

With recovery enabled, both clients SHALL save changes to composition, edits, preview order, targets, reviewed evidence, stale state and note. Distinguish unsaved, saving, saved locally, awaiting confirmation and published. Save or remove atomically against the last observed draft generation in a browser transaction or locked, staged terminal write. Never overwrite competing changes, revive a removed draft or fall back to plaintext.

#### Scenario: Resume an interrupted edit

- **GIVEN** a saved preview interleaves two replies to one thread with a passage comment and a region comment, plus a cover note
- **WHEN** the reviewer edits the second reply, closes the client after the new text is saved but before accepting the edit, then reopens and unlocks the draft
- **THEN** the reviewer can continue the unfinished edit on that item or cancel back to the saved preview, with the exact order, bodies, attribution, thread identities, inspected guards, quotes, byte starts, typed targets, revisions and note intact
- **AND** the same recovery preserves an unqueued composition, a note alone and deliberate removals without reinstating earlier work

#### Scenario: Race two copies

- **WHEN** two tabs or terminals unlock the same draft and one saves a change or discards the draft before the other saves, discards or prepares to send
- **THEN** the stale client reports a conflict, preserves its unsaved work for its reviewer and cannot overwrite, remove, recreate or send from the obsolete copy
- **AND** a delayed save completion cannot mark newer edits saved or clear a different draft

#### Scenario: Lose storage while typing

- **WHEN** encryption is unavailable, storage is denied or full, or a checkpoint is interrupted
- **THEN** the client does not claim unsaved work is recoverable, warns of potential loss before a voluntary exit and keeps current text available in the authorized client
- **AND** a partially written checkpoint cannot replace the last complete one; a failed removal is reported rather than claimed as a discard

#### Scenario: Stop immediately after sending or finishing

- **WHEN** a reviewer confirms Send review or Finish review with recovery enabled
- **THEN** before transmitting the operation the client durably saves its frozen intent, including the complete original request, submission ID, listener binding, original cursor floor and any sealed browser request needed for an exact retry
- **AND** failure to save that intent blocks transmission and leaves the work available; an interrupted client that saved it but has no checked result restores it as uncertain, even if the interruption preceded transmission
- **AND** receipt cleanup removes only that operation's matching saved generation; a failed cleanup is reported and a surviving pending record cannot become a fresh editable submission

### Requirement: Check restored feedback against the live presentation

The browser and terminal SHALL separate loss of connectivity from replacement of the live binding. Keep old work isolated from a replacement context. On deliberate recovery, reconnect, refresh and before a new send, check access, identity, finish state and each item's evidence against the current presentation. Never silently repair stale work, retry a mutation or treat an uncertain operation as a new draft.

#### Scenario: Lose the connection while composing

- **WHEN** live reads fail and then recover under the same listener and reviewer
- **THEN** both clients distinguish disconnected from finished, keep the private composition and preview intact and recheck current evidence without posting or marking work delivered
- **AND** an observed change of reviewer, review, document or listener instead isolates the old work and its controls; a late read, unlock, save or receipt cannot display it, clear it or act on it in the new context

#### Scenario: Recover after restarting the listener

- **GIVEN** an encrypted draft and a stopped listener
- **WHEN** the host runs `doct resume REVIEW_ID` and the reviewer opens the fresh trusted destination in the same terminal profile or the same browser profile and origin, using `--addr HOST:PORT` on resume to reuse the saved browser address
- **THEN** the reviewer can explicitly unlock for the exact author and matching presentation and document, inspect the changed listener and deliberately confirm the new binding before use
- **AND** neither matching URLs, titles, names and source bytes nor a refresh of the old client automatically adopts a new instance or key; a new browser origin cannot fetch the prior origin's draft

#### Scenario: Recheck the whole preview after a save

- **WHEN** the Markdown revision changes, even outside a selected passage and even if every quote still matches
- **THEN** both clients identify all affected compositions and queued items and the cover note as stale, preserve the private input and block a new send of the batch
- **AND** the reviewer must individually reselect each stale comment against current bytes, inspect each reply's thread again and reconsider the note against the new revision, or remove the affected work, before previewing and sending again
- **AND** editing a body, refreshing a snapshot or repairing one item cannot accept a new revision for another, including a note-only draft

#### Scenario: Check more than the Markdown revision

- **WHEN** a restored or live draft includes typed selections or replies and a diagram member becomes ambiguous, a region no longer has the same verified image or a thread is changed, reattached, resolved or hidden
- **THEN** check the exact target against current inventory and admitted evidence and each reply against the same visible open thread, current placement and inspected whole-thread guard; show the failing items without substituting a nearby match, copying hidden discussion or treating a saved image identity as a grant
- **AND** a stale reply can be removed or deliberately renewed only after inspecting that same eligible thread in its current context; another reply to it still requires its own check

#### Scenario: Return after a peer finishes

- **WHEN** the reviewer unlocks unsent work on a now-finished presentation
- **THEN** the reviewer can inspect or discard the private work but cannot send a new round or silently move it into an immediate discussion
- **AND** a restored uncertain send or finish stays frozen for explicit reconciliation with its original identity, not cleared or reopened for editing by the changed revision, stale target, cursor advance or finish state
