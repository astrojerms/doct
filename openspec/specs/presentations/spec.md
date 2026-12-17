# presentations Specification

## Purpose

Present Markdown from a file, stdin or a built-in sample for live local review in the browser and terminal. Keep each presentation identifiable across restarts and let the owner save a temporary answer with its discussion, archive it or explicitly remove eligible temporary work.

## Requirements

### Requirement: Present one Markdown source without rewriting it

`doct present [FILE] [--asset RELATIVE ...] [--title TITLE] [--author PRESENTER] [--temporary|--persistent] [--addr HOST:PORT] [--wait] [--json]` SHALL take one local Markdown file or read Markdown to EOF from stdin when `FILE` is absent or `-`. Allow image grants only for a file presented in place. Preserve the exact UTF-8 bytes and derive the revision as for `doct read --json`. Limit the source and its review to 16 MiB each, including after writes.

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

`present` and `doct resume REVIEW_ID [--asset RELATIVE ...] [--addr HOST:PORT] [--json] [--wait]` SHALL run in the foreground. Once the binding is recorded and the listener is ready, immediately flush the review identity, title, presenter, storage kind and location, browser URL and runnable terminal command to stdout. Keep diagnostics on stderr. Do not require a reviewer, feedback or another read from stdin before announcing readiness.

#### Scenario: Connect two clients from the first line of structured output

- **WHEN** a host starts `doct present --wait --json` with a title and author and supplies the input
- **THEN** before any feedback, the host can read one complete newline-terminated JSON object with `event: "review.ready"`, `review_id`, `document_id`, `revision`, `title`, `author`, boolean `temporary`, `archived: false`, `path`, `url` and `tui`
- **AND** `path` is the absolute local source usable by existing file commands, `url` includes the actual listening port and `tui` is a runnable `doct tui URL` command containing no user-supplied labels or paths
- **AND** opening either destination immediately shows the same presentation, document and revision without setup; a published discussion change in one appears in the other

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

Presentations SHALL use open loopback HTTP only, defaulting to `127.0.0.1:0`, with the live review host, origin, request and passive rendering protections. A local program able to reach the port can participate. Presenter and reviewer names SHALL be display attribution, not credentials. The listener SHALL NOT grant source writes, run instructions or expose session administration.

#### Scenario: Decline a wider scope

- **WHEN** a caller supplies a wildcard or non-loopback address to `present` or `resume`
- **THEN** startup fails without advertising a URL or falling back to a different listener
- **AND** ordinary `doct serve`, protected HTTPS, workspace and local file review retain their existing launch, initialization and permission rules

#### Scenario: Treat supplied content as data

- **GIVEN** Markdown, title or presenter text containing markup, commands or terminal controls
- **WHEN** a reviewer opens the presentation and comments as Sam on a document presented by Ada
- **THEN** neither the host output nor either client executes the text, fetches linked resources automatically or lets the text forge a command or ready record
- **AND** both clients distinguish the presenter from the reviewer; the contribution is attributed to Sam, not automatically to Ada

#### Scenario: Recognize a presentation without disclosing the local binding

- **WHEN** a client reads `GET /api/document` at the announced URL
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

`doct promote REVIEW_ID NEW_DIR [--json]` SHALL move an inactive temporary presentation to persistent storage by publishing a complete new directory containing `review.md` and `review.md.doct.json` without replacing any destination. Preserve the exact current bytes of both files together, coordinating with local writers. Rebind the same session only to a successfully published pair.

#### Scenario: Keep the answer and its history

- **GIVEN** a temporary review with submitted comments, replies, a suggestion decision, withdrawn and purged content and unsent client drafts
- **WHEN** the owner stops it, promotes it to a new directory and resumes it by ID
- **THEN** promotion reports the saved location and identity; `--json` returns the updated session record with `temporary: false` and the saved source `path`
- **AND** the registry now reports the persistent destination and the same presentation and document IDs; ordinary file review opens the saved Markdown and sidecar
- **AND** the exact source, reviewed passages, submission, thread and message IDs, replies, decisions and finish state survive; recovery data stays private, purged content stays purged and no personal drafts are published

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

`present` and `resume` SHALL scope image grants to the current listener and the bound in-place file's directory. Never save grants or image payloads in the registration or review, include them in readiness output or inherit them on resume. Reject grants for managed copies. Invalid grants SHALL NOT start a listener or change the presentation's registration.

#### Scenario: Resume from another directory with a different selection

- **GIVEN** `doct present notes/plan.md --asset img/one.png --asset img/two.jpg` displayed both images before the host stopped it
- **WHEN** the host resumes that review without grants
- **THEN** only descriptions appear in place of the images
- **AND** after stopping and running `doct resume REVIEW_ID --asset img/two.jpg` elsewhere, only the current `notes/img/two.jpg` appears under the same review ID, document ID and unchanged Markdown revision

#### Scenario: Keep a failed resume inactive

- **WHEN** a host resumes an archived presentation with a missing image grant or tries to grant an image to a managed presentation
- **THEN** no ready event is printed, the archive status is unchanged and the host can still resume without grants

### Requirement: Reopen the submitted artifact discussion

Presentation admission, resume and promotion SHALL validate v5 reviews and preserve original artifact targets, thread IDs and delivery history. Recompute placement against the bound source and that launch's image grants. A saved image identity SHALL NOT grant access, identify a new listener or change the Markdown revision.

#### Scenario: Resume a review of a replaced wireframe

- **GIVEN** a submitted region on a granted image and unchanged Markdown
- **WHEN** the host stops and resumes first without the grant and then with different bytes at the same granted name
- **THEN** the region is unplaced in both sessions, distinguishing unavailable evidence from a changed image; the old selection and cursor survive
- **AND** resuming with the original bytes explicitly granted verifies the same region again without rewriting the review

#### Scenario: Promote and resume a submitted diagram

- **WHEN** a reviewer submits an edge comment on a temporary answer and the host stops, promotes and resumes it
- **THEN** the same review, document, submission, cursor, thread, opener and edge identity remain available at the new location
- **AND** a reply on the resumed review is visible by ID without another submission or an implicit finish

#### Scenario: Reject damaged target history

- **WHEN** presentation startup, resume or promotion encounters an invalid retained selection or inconsistent delivery binding
- **THEN** it fails without advertising a listener, publishing a destination, changing the registration or repairing the review

### Requirement: Keep source revisions separate from presentation delivery

An in-place presentation SHALL reflect local Markdown saves and restores as ordinary source changes, retaining its identity, delivery history, finish state and listener-specific grants. No presentation, resume, promotion or feedback operation SHALL expose, transfer or create private source checkpoints or confer authority to edit or restore.

#### Scenario: Revisit a submitted design

- **GIVEN** an in-place presentation with submitted feedback and a finish
- **WHEN** the local owner saves a new revision, restores the submitted Markdown and resumes the presentation
- **THEN** the same presentation remains finished with its original deliveries, current visible discussion and placement based on the resumed source and fresh grants
- **AND** neither feedback nor readiness output includes checkpoint history or a draft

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

`doct demo [--json]` SHALL start a fresh foreground `present` session with a built-in Markdown sample, private managed temporary storage, and the default open loopback listener. It SHALL require no project, stdin, agent, or network service and grant no asset access. The sample SHALL use the same presentation controls, discussion storage, and lifecycle as any other temporary presentation without changing `doct present`.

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
- **THEN** the comment stays private until the reviewer previews and sends the review
- **AND** each route targets under 60 seconds from launching demo to saving the comment, measured separately and identified as manual or automated
- **AND** after stopping, the CLI can still read the submitted thread with the selected quote, reviewer, and message on the unchanged sample

#### Scenario: Remove only this sample

- **GIVEN** two runs with different review IDs, document IDs, and managed pairs, and an unrelated project review
- **WHEN** the reviewer stops the first run and follows its printed archive and cleanup commands
- **THEN** only the first registration and its verified managed pair disappear; the second sample and the project review remain usable
- **AND** neither stopping alone nor attempting cleanup while active or unarchived deletes a sample

#### Scenario: Refuse other inputs or failed startup

- **WHEN** a user supplies a file, `--asset`, `--addr`, or another unsupported argument, or registration or listener startup fails
- **THEN** demo exits nonzero with a diagnostic on stderr, empty stdout, no working listener, and no false active session
