## MODIFIED Requirements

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

## ADDED Requirements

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
