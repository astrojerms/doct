## ADDED Requirements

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
