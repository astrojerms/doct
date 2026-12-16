## MODIFIED Requirements

### Requirement: Target a session from the CLI

`doct read`, `artifacts`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen`, `reattach`, message `edit`, `delete`, `unhighlight`, `delete-thread`, `undo`, `link` and `trash` SHALL accept HTTP or HTTPS session base URLs, preserving output and error contracts with the URL as JSON `path`. Never infer or replace target guards or undo IDs or replay mutations automatically. Reject URLs for `purge`, Markdown editing and revision history, even for preview.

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

#### Scenario: Keep the source editor off the network

- **WHEN** the user supplies a session URL to `doct edit URL` without a message ID or to a checkpoint, history, show, compare or restore command
- **THEN** the CLI rejects it without contacting the listener or opening a local file
- **AND** a permitted guarded `doct edit URL MESSAGE_ID --body TEXT --guard TOKEN` still changes only the message

## ADDED Requirements

### Requirement: Keep private revisions outside live authority

Open and protected sessions SHALL expose only the authorized current view, never private checkpoints, their assets, pending Markdown edits, history operations or general source editing. An opted-in HTTPS human editor's `source_write` still permits only exact proposal acceptance. Local source saves and restores SHALL refresh clients like external saves.

#### Scenario: Try to use review privileges for history

- **WHEN** an open participant, protected reader, commenter, editor with `source_write` or bearer agent asks for private history or attempts to save or restore arbitrary Markdown
- **THEN** no session grants access or changes source, discussion or history, even with a valid review guard

#### Scenario: Observe only published changes

- **WHEN** the local owner drafts, checkpoints, saves and later restores while an authorized client watches
- **THEN** refreshed views show the published Markdown and current visible discussion, without pending text or checkpoint data in snapshots or events
- **AND** reconnecting after access is revoked cannot retrieve either version
