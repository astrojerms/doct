# presentations Specification

## Purpose

Present Markdown or passive HTML files, Markdown from stdin, or a built-in Markdown or HTML sample for live local review in the browser and terminal. Keep drafts private and let reviewers opt into encrypted local recovery. Keep each presentation identifiable across restarts and let the owner save a temporary answer with its discussion, archive it or explicitly remove eligible temporary work.

## Requirements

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

`present` and `doct resume REVIEW_ID` SHALL run in the foreground. Once the binding is recorded and the listener is ready, immediately flush the review identity, title, presenter, storage kind and location, and browser URL to stdout. Include the runnable terminal command only for open loopback. Keep diagnostics on stderr. Do not require a reviewer, feedback or another read from stdin before announcing readiness.

#### Scenario: Connect two clients from the first line of structured output

- **WHEN** a host starts an open `doct present --wait --json` with a title and author and supplies the input
- **THEN** before any feedback, the host can read one complete newline-terminated JSON object with `event: "review.ready"`, `review_id`, `document_id`, `revision`, `title`, `author`, boolean `temporary`, `archived: false`, `path`, `url` and `tui`
- **AND** `path` is the absolute local source usable by existing file commands, `url` includes the actual listening port and `tui` is a runnable `doct tui URL` command containing no user-supplied labels or paths
- **AND** opening either destination immediately shows the same presentation, document and revision without setup; a published discussion change in one appears in the other

#### Scenario: Announce a protected browser destination

- **WHEN** a host starts or resumes a protected presentation with `--json`
- **THEN** `review.ready` retains the same local binding fields but omits `tui`, and `url` is the direct HTTPS sign-in destination using `--public-host` and the actual port
- **AND** readiness and the browser URL don't contain credentials, and the local feedback stream and bound MCP work with the same IDs as on loopback

#### Scenario: Identify this listener to an opted-in host

- **WHEN** a host supplies `--host-activity DIR --json` to `present` and again to `resume` on the same review
- **THEN** each `review.ready` object additionally identifies that launch's live `instance`, changing even on reuse of the address and matching the document snapshot on open loopback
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

### Requirement: Keep launch and administration local

By default, `present`, `resume`, and `demo` SHALL use open numeric loopback HTTP, defaulting to `127.0.0.1:0`, with the live review host, origin, request and passive rendering protections. A local program able to reach the open port can participate. Names in an open session are display attribution, not credentials. A host can explicitly opt into protected HTTPS for `present` and `resume`. Neither listener mode SHALL grant source writes, run instructions or expose session administration.

#### Scenario: Decline a wider scope

- **WHEN** a caller supplies a wildcard or non-loopback address to open `present` or `resume`
- **THEN** startup fails without advertising a URL or falling back to a different listener
- **AND** ordinary `doct serve`, workspace and local file review retain their existing launch, initialization and permission rules

#### Scenario: Treat supplied content as data

- **GIVEN** Markdown, title or presenter text containing markup, commands or terminal controls
- **WHEN** a reviewer opens an open presentation and comments as Sam on a document presented by Ada
- **THEN** neither the host output nor either client executes the text, fetches linked resources automatically or lets the text forge a command or ready record
- **AND** both clients distinguish the presenter from the reviewer; the contribution is attributed to Sam, not automatically to Ada

#### Scenario: Recognize a presentation without disclosing the local binding

- **WHEN** an authorized client reads the rendered `GET /api/document` snapshot at the announced URL
- **THEN** alongside `document_id`, `revision` and `instance` the snapshot includes `presentation` with `review_id`, `title`, presenter `author`, `finished` and the latest `cursor` (zero before any submission or finish), never the absolute local path
- **AND** ordinary file and workspace servers omit `presentation` and do not enable presentation submission

#### Scenario: Restrict the live endpoint to this review

- **WHEN** a client requests a neighboring file, raw sidecar, absolute local binding, session list or promotion, supplies an alternative file path, attempts a source edit or submits a cross-origin browser write
- **THEN** no private file, registry data or other review is disclosed and no such action changes the source, review or session

### Requirement: Identify and reopen local presentations independently

A private per-user registry SHALL retain each presentation's stable `review_id`, document binding, title, presenter and storage status across process exits. `doct sessions [--json]` SHALL list sessions including archived ones. Session commands SHALL select by exact review ID, not a title, path or current directory.

#### Scenario: List persistent identities after exit

- **WHEN** the host stops serving and runs `doct sessions --json`
- **THEN** each session record contains `review_id`, `document_id`, absolute source `path`, `title`, presenter `author` and booleans `temporary` and `archived`
- **AND** each `present` has a fresh 26-character `review_id` using `A-Z` and `2-7`, independent of document ID, revision, thread IDs and live server instance

#### Scenario: Distinguish identical presentations

- **WHEN** the host presents the same file twice under the same title without changing it
- **THEN** `doct sessions --json` returns an object whose `sessions` array distinguishes the two review IDs with the same document ID and path, even though the ready events also had identical revisions
- **AND** finishing one presentation does not finish the other or remove their shared discussion

#### Scenario: Resume after interruption

- **GIVEN** a host was killed after a submission but before finish
- **WHEN** a host in another directory runs `doct resume REVIEW_ID --json`
- **THEN** a new foreground listener announces its current URL and a fresh live instance serves the same review ID, document ID, presentation metadata and committed history
- **AND** old instance guards cannot authorize a delayed write even if the address and revision are unchanged

#### Scenario: Archive without deleting

- **WHEN** the owner runs `doct archive REVIEW_ID [--json]` on an inactive session
- **THEN** the session remains listed as archived with the same source and review; `--json` returns the updated session record with `archived: true`; archive neither records finish nor removes data
- **AND** successful resume unarchives it; a previously finished review remains finished and readable with its history intact

### Requirement: Verify the bound pair and exclude conflicting lifecycle operations

On supported local filesystems doct SHALL check the source, adjacent review and private session state through trusted directories without following links. Check actual document identity before disclosure and again under lock for writes. Hold an exclusive session lock throughout serving and serialize lifecycle changes against it without waiting for an active host to exit. A failed operation SHALL report a nonzero exit and diagnostic, not a success result.

#### Scenario: Accept an editor save but not a different review

- **WHEN** an editor replaces the regular Markdown file by rename in its approved directory while the bound sidecar remains valid
- **THEN** the current bytes and revision are available under the same IDs and stale revision guards fail
- **AND** a missing source or sidecar, or a new sidecar with a different document ID even beside identical Markdown, makes the old binding unavailable rather than initializing or adopting another review

#### Scenario: Detect a substitution at use

- **WHEN** a parent directory is redirected, a source or sidecar becomes a symlink, hard link or special file, or the document ID changes after startup but before a snapshot or write
- **THEN** doct refuses access to the substituted data and cannot publish through the replacement
- **AND** resume reports the binding unavailable without discarding the original registration; the failure does not prevent listing or resuming other valid sessions

#### Scenario: Compete with a live host

- **WHEN** another process tries to resume, archive, promote or clean up a running review
- **THEN** it fails promptly without changing the active session, writing a destination or disrupting clients
- **AND** after the host exits even abnormally, its lock no longer prevents an otherwise eligible operation

### Requirement: Promote a temporary review as a complete pair

`doct promote REVIEW_ID NEW_DIR [--json]` SHALL move an inactive temporary presentation to persistent storage by publishing a complete new directory without replacing any destination. Keep the source format: `review.md` and `review.md.doct.json` for Markdown, or `review.html` and `review.html.doct.json` for HTML. Preserve the exact current bytes of both files together, coordinating with local writers. Rebind the same session only to a successfully published pair.

#### Scenario: Keep the answer and its history

- **GIVEN** a temporary review with submitted comments, replies, a suggestion decision, withdrawn and purged content and unsent client drafts
- **WHEN** the owner stops it, promotes it to a new directory and resumes it by ID
- **THEN** promotion reports the saved location and identity; `--json` returns the updated session record with `temporary: false` and the saved source `path`
- **AND** the registry now reports the persistent destination and the same presentation and document IDs; ordinary file review opens the saved source and sidecar
- **AND** the exact source, reviewed passages, submission, thread and message IDs, replies, decisions and finish state survive; recovery data stays private, purged content stays purged and no personal drafts are published

#### Scenario: Preserve HTML through promotion

- **GIVEN** a temporary presentation copied from `.htm` with committed feedback
- **WHEN** the owner stops it, promotes it to a new directory, and resumes the same review ID
- **THEN** ordinary HTML review opens `NEW_DIR/review.html` with the exact previous source and sidecar bytes, and feedback retains its history and thread IDs
- **AND** the original pair is untouched and the promoted pair is ineligible for temporary cleanup

#### Scenario: Refuse a conflicting destination

- **WHEN** the session is already persistent, a destination component is an unsafe link or the final name exists even as an empty directory or appears during publication
- **THEN** promotion fails without merging into or replacing the destination or changing the original session

#### Scenario: Recover from interrupted promotion

- **WHEN** a write fails or the process stops while preparing the pair, publishing the directory or updating the registry
- **THEN** a partial pair is never advertised or published at the requested destination and the original remains recoverable until the complete saved pair and new binding are durable
- **AND** after restart a complete review remains recoverable under the same ID; retries cannot overwrite files left at the destination or silently discard committed history

### Requirement: Remove only explicitly selected scratch data

`doct cleanup REVIEW_ID [--json]` SHALL remove only the selected inactive, archived temporary session's verified managed data and registration. No timer, finish, archive, exit or restart SHALL implicitly expire a session. Never recursively delete untrusted contents or use an arbitrary path as a cleanup target.

#### Scenario: Deliberately discard one scratch review

- **GIVEN** two temporary reviews with the same title, one made from a user file and then archived
- **WHEN** the owner cleans up the archived review by ID
- **THEN** that review no longer appears in sessions or resumes; `--json` returns an object with its `review_id` and `cleaned: true`
- **AND** the other review, original file and its original sidecar are untouched

#### Scenario: Protect saved and unrelated files

- **WHEN** cleanup targets an unarchived temporary review even if finished, a persistent managed answer, an in-place file, a promoted review or an unknown ID
- **THEN** it fails without removing data or registrations
- **AND** unexpected files, substituted paths or links in scratch storage cannot cause deletion of unrelated data or of a link target

### Requirement: Renew image grants on each presentation launch

`present` and `resume` SHALL scope image grants to the current listener and the bound in-place Markdown or HTML file's directory. Never save grants or image payloads in the registration or review, include them in readiness output or inherit them on resume. Reject grants for managed copies. Invalid grants SHALL NOT start a listener or change the presentation's registration.

#### Scenario: Resume from another directory with a different selection

- **GIVEN** `doct present notes/plan.md --asset img/one.png --asset img/two.jpg` displayed both images before the host stopped it
- **WHEN** the host resumes that review without grants
- **THEN** only descriptions appear in place of the images
- **AND** after stopping and running `doct resume REVIEW_ID --asset img/two.jpg` elsewhere, only the current `notes/img/two.jpg` appears under the same review ID, document ID and unchanged Markdown revision

#### Scenario: Keep a failed resume inactive

- **WHEN** a host resumes an archived presentation with a missing image grant or tries to grant an image to a managed presentation
- **THEN** no ready event is printed, the archive status is unchanged and the host can still resume without grants

#### Scenario: Grant a local image to an HTML presentation

- **GIVEN** an HTML report in place that references `img/worker.svg`, a second local image, and a remote image
- **WHEN** the host presents it over protected HTTPS with only `--asset img/worker.svg`
- **THEN** an authorized reader sees that validated image and captions, without any request for the authored URLs or transfer of the ungranted image
- **AND** resuming without grants shows the text descriptions instead of the granted image without changing the review ID or source revision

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

### Requirement: Keep source revisions separate from presentation delivery

An in-place presentation SHALL reflect local source saves and supported Markdown restores as ordinary source changes, retaining its identity, delivery history, finish state and listener-specific grants. No presentation, resume, promotion or feedback operation SHALL expose, transfer or create private source checkpoints or confer authority to edit or restore.

#### Scenario: Revisit a submitted design

- **GIVEN** an in-place presentation with submitted feedback and a finish
- **WHEN** the local owner saves a new revision, restores the submitted Markdown and resumes the presentation
- **THEN** the same presentation remains finished with its original deliveries, current visible discussion and placement based on the resumed source and fresh grants
- **AND** neither feedback nor readiness output includes checkpoint history or a draft

#### Scenario: Reopen a saved HTML report

- **GIVEN** an in-place HTML presentation with committed feedback
- **WHEN** the local owner saves different HTML bytes beside the same bound sidecar and resumes the presentation
- **THEN** the original presentation and document IDs, delivery history, and finish state remain, and the new revision reflects the current HTML bytes
- **AND** changing the source does not give the presentation write authority or create source history

### Requirement: Separate presence from presentation feedback

A live `present` or `resume` listener SHALL offer the same voluntary presence as open loopback review, confined to that running presentation. Neither the presenter nor a feedback author is automatically present. Presence SHALL NOT disclose queued feedback, advance delivery, signal finish, wake a waiting host with feedback or persist in session records.

#### Scenario: Review together before sending

- **GIVEN** a waiting host and a browser reviewer with queued comments and a private cover note
- **WHEN** that reviewer and a terminal reader join, inspect the list and leave
- **THEN** only the joined display names appear during participation, not the presenter by default, unsent text or queue counts
- **AND** the browser retains its queue, the feedback cursor stays unchanged and the host continues waiting

#### Scenario: Resume the same conversation

- **WHEN** a presentation stops with participants and the host resumes it at the same address
- **THEN** committed feedback remains available but the new listener has no participants until reviewers deliberately join again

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

### Requirement: Choose encrypted recovery for one private review draft

The browser and open live terminal SHALL offer keyboard-accessible controls to enable local recovery for one presentation draft, unlock it or deliberately discard it. Start each new draft in memory only. A display name, review link or session command SHALL NOT unlock a draft. Protected browser restoration also requires the same authenticated credential and HTTPS authority.

#### Scenario: Enable recovery while composing

- **WHEN** a reviewer enables recovery partway through writing a reply or before preparing feedback or finish
- **THEN** before saving, the client advises using a trusted page and profile, gives that reviewer a fresh cryptographically random code to keep separately, and explains the need for both the code and local data
- **AND** it saves the current work and subsequent changes with authenticated encryption, a fresh nonce per save and authenticated binding to a random draft identity, the reviewer's identity, `review_id` and `document_id`; open reviews use exact reviewer name, and protected reviews use the authenticated reviewer binding
- **AND** sending and confirming that round does not enable recovery for the next one

#### Scenario: Inspect local storage without the code

- **GIVEN** a reviewer has saved a draft, including an unfinished edit, quote, reply and cover note
- **WHEN** another person inspects the client storage, including names, indexes and temporary files, or opens the same review under the same display name
- **THEN** there is no readable draft index, attribution, target, text or recovery key in the saved records, and the client does not reveal whose work is present or offer a preview
- **AND** doct never puts the code or key in a URL, command line, history, logs, preferences, shared review, host state or network request, or shares it with another tab; unlocking is local, not a server login

#### Scenario: Save only in the chosen client

- **WHEN** the reviewer enables recovery in the browser
- **THEN** the encrypted draft is confined to that browser profile and origin in IndexedDB; the client explains that eviction, clearing storage or changing scheme, host or port can prevent recovery
- **AND** the open live terminal instead uses private storage in the current user's profile outside the project and session registry, with owner-only directories (`0700`) and files (`0600`), rejecting unsafe ownership, permissions, links, substituted paths and special files without following or modifying them

#### Scenario: Unlock or discard one of two drafts

- **GIVEN** two saved drafts for the same reviewer and presentation
- **WHEN** the reviewer returns to the matching review and deliberately supplies one code
- **THEN** the client authenticates and checks the complete record before exposing that draft, without replacing unrelated in-progress work or sending anything
- **AND** explicitly confirming discard of that unsent draft removes only its matching local copy and active work, not the other draft or any shared discussion; reopening cannot recover the discarded copy
- **AND** a wrong code, different display name in an open review, different credential in a protected review, different review or document, corrupt record or swapped ciphertext cannot reveal, clear or overwrite the saved work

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

### Requirement: Deliver a design answer in its original submission

The `present --wait` and `resume --wait` streams, `doct feedback` and local `--review` MCP `feedback` SHALL project a visible submitted answer as a `comments` entry with `answer`, `current_revision` and `location` in addition to the usual opener fields. Use the same `stale` test as `questions`. Keep the reviewed revision on the event. Never copy an opener's answer onto a reply.

#### Scenario: Replay a mixed submission

- **GIVEN** a reviewer sends an answer without explanation, a reply, a passage comment and a cover note together
- **WHEN** the host waits, polls and replays that presentation with equivalent access and unchanged evidence
- **THEN** all identify one submission and cursor with the note, the answer first in `comments` with its readable body, exact fence and opener IDs, the reply at `index: 1` and the passage comment second in `comments`
- **AND** human output distinguishes the typed choice from its editable body, the reply and the passage comment in that order, without interpreting supplied control characters

#### Scenario: Reopen and replay after the discussion changes

- **WHEN** the host promotes or resumes a review with a submitted answer, then polls after a correction and a source change
- **THEN** the same event retains the original choice, range, quote and reviewed revision with only the latest visible body, current placement and `stale: true`
- **WHEN** the opener is withdrawn or the discussion hidden, then restored or purged
- **THEN** replay omits the entire invisible item, recomputes visible reply indices and retains the submission and shared note even if no items remain; a separately visible submitted reply survives opener withdrawal
- **AND** restoration returns only visible items to their relative positions, purge cannot revive an answer, and none of these actions advances delivery or changes finish

### Requirement: Present one passive HTML file without rewriting it

`doct present FILE` SHALL accept a local UTF-8 `.html` or `.htm` file (case-insensitive) with the same limits and lifecycle as Markdown. Keep exact bytes, revision and the in-place path spelling. Managed HTML uses `review.html` with its adjacent sidecar. Stdin remains Markdown. Keep the existing registry, sidecar and wire formats.

#### Scenario: Present existing HTML in place

- **GIVEN** a regular `report.HTM` file in a trusted directory, with non-ASCII text and no final newline
- **WHEN** the host runs `doct present report.HTM --wait --json`
- **THEN** the first line is the existing `review.ready` record, with the original absolute path, an adjacent sidecar binding, the revision of the exact bytes, and usable browser and terminal destinations
- **AND** launching again keeps the existing source, document ID and discussion, with a new presentation ID

#### Scenario: Keep a scratch copy separate

- **GIVEN** an HTML file with an existing discussion
- **WHEN** the host presents it with `--temporary` and later resumes the same review ID
- **THEN** the managed `review.html` retains the exact source bytes and its own review and discussion, not the supplied file's discussion
- **AND** explicit cleanup of the inactive archived copy removes only that verified managed pair and registration, without modifying the original pair

### Requirement: Review passive HTML with exact passage feedback

HTML presentations SHALL use the passive preview and expose exact source to authorized live readers. Do not run authored code or widgets, apply authored CSS, fetch external resources, or permit HTTP source writes. Retain private queue, explicit send, discussion and finish in both open review clients; protected browser actions follow the signed-in role. CLI and bound MCP SHALL preserve the exact range, quote, revision and thread ID without guessing placement.

#### Scenario: Discuss the second occurrence across inline formatting

- **GIVEN** two rendered occurrences of the same passage in an HTML report, the second with inline markup, and a preceding multibyte character
- **WHEN** an authorized browser reviewer selects the second passage across the markup and queues a comment
- **THEN** no other browser, terminal, CLI, or bound MCP reader sees the comment until the reviewer explicitly sends it
- **AND** the waiting host and later feedback reads identify the same submission, exact original HTML quote including the intervening markup, UTF-8 byte range of the second occurrence, reviewed revision, and thread ID, without treating HTML source as Markdown headings
- **AND** a guarded bound MCP reply to that thread appears in the review client without changing the source or generating another delivery

#### Scenario: Inspect an uncertain passage after a source edit

- **GIVEN** submitted HTML feedback on an exact passage
- **WHEN** an edit leaves the selected source absent or its placement ambiguous
- **THEN** feedback keeps the original quote, range, revision, and thread ID with stale evidence, and current thread inspection reports uncertain placement instead of selecting another occurrence

#### Scenario: Open a passive report without borrowing resources

- **GIVEN** HTML containing passive text, source-only material, authored styling, and references to other resources
- **WHEN** an authorized reviewer views the report
- **THEN** the preview shows passive content without applying authored styles or requesting those resources, and the unmodified HTML is available as source without exposing neighboring files or local binding paths

### Requirement: Bind protected presentations to an explicit interface and HTTPS authority

Protected `present` and `resume` SHALL require `--addr` with a literal local unicast IP and port, an independent DNS `--public-host`, and `--access`, `--cert`, and `--key`. Serve direct HTTPS on the one specified address using the supplied certificate for that name. Do not trust proxy headers or infer scope from a peer or IP. Do not provision certificates, DNS, or network access. Do not persist or inherit access or TLS options on resume.

#### Scenario: Reject unsafe or incomplete protected launch options

- **WHEN** a protected launch omits a required option, selects an unspecified, wildcard, multicast, or nonlocal address, or supplies invalid access or TLS material or a certificate that doesn't match the name
- **THEN** startup fails before readiness without falling back to open HTTP or a different address

### Requirement: Authorize protected presentation actions for human reviewers

Protected presentations SHALL bind human access to one presentation. A `reader` can read its source and shared discussion. A `commenter` can also queue and send a batch of comments and replies. Only a `commenter` with explicit `review_finish` can finish. The server SHALL check the bound review and current authenticated credential and permission, and SHALL NOT admit immediate remote discussion mutations, remote agents, source writers, or registry administrators.

#### Scenario: Separate read, send, and finish

- **WHEN** an unauthenticated client reads, a reader attempts to send or finish, or a commenter without finish permission attempts to finish
- **THEN** the server denies the operation without disclosing protected content, changing the discussion, or advancing any feedback cursor
- **AND** a permitted send is attributed to the signed-in human, not HTML, the presenter, network peers, or a caller-supplied name; attempts to mutate an existing thread immediately are denied
- **AND** a designated commenter can finish, which emits the existing finish event

#### Scenario: Advertise authenticated browser actions

- **WHEN** a human opens a protected presentation
- **THEN** rendered `view.actor` identifies the signed-in human, and `view.presentation.can_finish` is a boolean for that human's finish permission
- **AND** `view.presentation.reviewer_id` is opaque and stable for the same presentation, credential, and HTTPS authority across explicit sign-in, independent of the per-login live `instance`; the protected source-only projection omits `presentation`
- **AND** open loopback presentation views omit `can_finish` and retain their existing controls

### Requirement: Reconcile an unacknowledged protected submission under current authority

The protected browser SHALL keep an unacknowledged operation frozen and offer explicit retry only against the same approved presentation and principal, reauthenticating if needed. The server SHALL require current authority and exact operation and credential identity to reconcile a stored receipt. Retrying an exact already committed request SHALL return the existing authorized receipt without reattributing the original feedback or delivering it again.

#### Scenario: Recover a lost receipt after sign-in expires

- **GIVEN** a commenter sent a batch but didn't receive its receipt and leaves the original tab open
- **WHEN** the login expires and the commenter signs in again with the same credential, explicitly restores the pending operation, and retries the exact request on that presentation
- **THEN** the host records only one delivery and the browser can confirm it without authoring a replacement send
- **AND** an unsent draft without encrypted recovery does not survive login expiry, and the unconfirmed in-memory operation is removed on reload, explicit sign-out, or switching accounts

#### Scenario: Deny reconciliation to a different or revoked principal

- **WHEN** a different principal, a different token with the same display name, or a principal whose access was revoked requests reconciliation of a previously stored operation
- **THEN** no receipt or original pending text is disclosed and no additional feedback or finish is delivered

#### Scenario: Restore a draft only for the same authenticated reviewer

- **GIVEN** a protected browser reviewer enabled encrypted local recovery before the browser closed
- **WHEN** the reviewer returns to the same HTTPS origin, signs in with the same credential, opens the same presentation, and unlocks that draft with its recovery code
- **THEN** the browser can recover the draft and any frozen unacknowledged operation, but doesn't send automatically
- **AND** a different credential, including a replacement token for the same display name, can't restore that draft

### Requirement: Navigate passive HTML without changing inline anchors

The live browser SHALL offer Outline for passive HTML and preserve safe section, aside, figure, caption, and native disclosure elements. Author navigation, headings, and disclosure state SHALL NOT identify comment placement or grant access. Doct SHALL render only validated passive SVG images rather than inline authored SVG markup. It SHALL honor only fixed doct layout options for a wide figure, a callout, or columns that stack on narrow screens, without applying authored CSS.

#### Scenario: Prefer the authored outline and fall back to headings

- **GIVEN** an HTML report with headings and a `nav` marked `data-doct-outline`
- **WHEN** a reviewer opens Outline
- **THEN** valid same-document entries retain the authored labels and order without rendering a second copy of the menu
- **AND** off-document links, missing targets, and non-unique target identifiers do not produce destinations; when no entries qualify, use the rendered headings
- **AND** activating an entry focuses its destination and leaves the review unchanged

#### Scenario: Restore a collapsed passage by explicit navigation

- **GIVEN** a reviewer queues feedback on the second occurrence of text across inline markup in a native disclosure and sends it
- **WHEN** the reviewer collapses the disclosure and jumps to that attached passage from a thread or search result
- **THEN** the browser expands its containing disclosures and reveals the exact occurrence
- **AND** same-revision refreshes preserve disclosure choices without changing the exact source quote, revision, or range of the comment
- **AND** ambiguous placement after a source edit remains unplaced rather than falling back to an outline entry or another occurrence

#### Scenario: Read an illustrated report without changing source evidence

- **GIVEN** a report with a supported inline SVG, an unsupported inline SVG, and a caption followed by a commentable paragraph
- **WHEN** a reviewer opens it on a narrow screen
- **THEN** the supported SVG appears as a responsive passive image, the unsupported diagram does not execute or load, and its caption remains readable
- **AND** a comment on the following paragraph keeps the original HTML byte range and revision; SVG glyphs are not selectable passage evidence

### Requirement: Read and comment in a document-first HTML presentation

The browser SHALL show an HTML presentation in a document-first layout. The document SHALL have a concise header exposing Outline, Comments and secondary actions, and SHALL NOT open discussion solely because the presentation loaded. Existing source placement, permission, submission, and draft rules SHALL continue to apply. Markdown presentations and the terminal SHALL retain their existing default experiences.

#### Scenario: Leave exact feedback without leaving the passage

- **WHEN** a commenter selects rendered text or explicitly chooses a reviewable paragraph or heading with the keyboard
- **THEN** the browser offers a passage comment and opens an adjacent composer on a wide viewport or a compact composer at the bottom on a narrow viewport
- **AND** feedback remains private until sent, with the exact source quote, revision, and byte range
- **AND** a reader without comment permission can read the same report without an enabled comment action

#### Scenario: Read live replies without losing the reading position

- **WHEN** a reply arrives while the reviewer is reading an HTML presentation
- **THEN** Comments indicates unread feedback without opening the discussion or moving focus or scroll
- **AND** the reviewer can open the thread and return to the same passage and focus context
- **AND** connection loss is visible and does not silently submit or discard a draft

### Requirement: Discuss whole objects in an HTML presentation

Doct SHALL admit whole visible figures, tables, and preformatted code with a unique valid `data-doct-artifact` ID as revision-bound objects. Authorized commenters SHALL be able to review them by touch and keyboard without affecting passage comments. Drafts SHALL stay private until sent. CLI feedback and bound MCP SHALL preserve kind, ID, quote, UTF-8 range, revision, and thread ID. This contract excludes SVG members, image regions, and authored code execution.

#### Scenario: Send a comment on the worker figure

- **GIVEN** a protected HTML report with a uniquely named figure in a disclosure
- **WHEN** a commenter queues a whole-figure comment using touch or keyboard and sends the review
- **THEN** the host receives the exact figure source, kind, ID, byte range and revision, and the thread is available through browser and agent tools
- **AND** Show target expands the disclosure and returns to the figure

#### Scenario: Move a figure, then duplicate its ID

- **GIVEN** a discussion on a uniquely named figure
- **WHEN** the author moves that compatible figure to another location
- **THEN** the thread points at the new location without rewriting the original evidence
- **AND** an absent, incompatible, or duplicate ID leaves the same thread visible without a current target

#### Scenario: Keep older readers from guessing a whole object

- **WHEN** an older reader opens a review with a visible whole HTML object discussion
- **THEN** it does not interpret or change that discussion as an ordinary text thread
- **AND** creating or reading an ordinary HTML text discussion alone does not require the newer review format

### Requirement: Try the HTML presentation without a source file

`doct demo --html` SHALL present a built-in passive HTML report in managed temporary storage on open loopback, with `--json` retaining the existing ready record. The default Markdown demo SHALL remain unchanged.

#### Scenario: Review the built-in HTML report

- **WHEN** the reviewer starts `doct demo --html` and opens the printed URL
- **THEN** they can use the report's outline and disclosures and send exact inline feedback without a project or agent
- **AND** the usual archive and cleanup commands apply to the managed sample
