## MODIFIED Requirements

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

### Requirement: Review passive HTML with exact passage feedback

HTML presentations SHALL use the passive preview and expose exact source to authorized live readers. Do not run authored code or widgets, apply authored CSS, load authored resources, admit structured HTML targets, or permit HTTP source writes. Retain private queue, explicit send, discussion and finish in both open review clients; protected browser actions follow the signed-in role. CLI and bound MCP SHALL preserve the exact range, quote, revision and thread ID without guessing placement.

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

## ADDED Requirements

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
