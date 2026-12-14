# sharing Specification

## Purpose

Let reviewers send an editable document with selected assets or a standalone reading copy, including discussions only by explicit choice. Combine compatible sidecar histories in Git without editing the source or silently discarding conflicting decisions.

## Requirements

### Requirement: Pack one document with explicit local assets

`doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]` SHALL create a ZIP with a version 1 `manifest.json` describing `document` (basename), `assets` (relative paths) and `discussions` (boolean). Payload entries SHALL live under `files/`. Preserve the original UTF-8 document and selected asset bytes without following source links. Resolve each asset relative to the document's directory. Only explicit `--with-discussions` SHALL include the existing validated `PATH.doct.json`.

#### Scenario: Send a clean document

- **GIVEN** a reviewed `notes/plan.md` referencing `img/map.png`, another file and a remote resource
- **WHEN** the author runs `doct pack notes/plan.md -o plan.doct --asset img/map.png`
- **THEN** the inventory contains `plan.md` and `img/map.png` only, with `discussions` false
- **AND** the archive contains neither sidecar data nor other dependencies and packing makes no network request

#### Scenario: Include a review explicitly

- **GIVEN** a review with resolved and detached threads, replies, assignments and suggestions
- **WHEN** the author packs the document with `--with-discussions` and unpacks it
- **THEN** the restored sidecar retains the review ID, thread IDs, anchors, history and proposal decisions
- **AND** a missing, invalid or unsupported review or interrupted acceptance prevents packing with that option

#### Scenario: Reject unsafe inputs

- **WHEN** a caller requests a URL, an absolute or traversing asset path, a symlink, a special file, the review or its recovery journal as an asset, or two colliding names
- **THEN** packing fails without publishing an archive or changing the inputs

### Requirement: Unpack a closed and bounded inventory

`doct unpack FILE.doct -o NEW_DIRECTORY` SHALL restore the document, optional review and assets to a new directory. Require a supported manifest and exactly the declared regular files at unique portable relative paths. Bound entry counts and expanded bytes. Pack and unpack SHALL stage output, reject existing targets, reserved review or journal names and input aliases, and print the output path on success. Errors SHALL leave no partial output.

#### Scenario: Restore relative links

- **GIVEN** a packed Markdown file with CRLF endings and a nested binary asset
- **WHEN** a recipient runs `doct unpack plan.doct -o copy`
- **THEN** `copy/plan.md` and `copy/img/map.png` have their original bytes and no link rewriting is needed
- **AND** a package without discussions creates no sidecar

#### Scenario: Refuse an untrusted archive

- **WHEN** the ZIP has an unsupported manifest version, a missing or extra entry, duplicate entries, a file/directory collision, an escaping path, a link, an invalid review, corrupt data or excessive expanded size
- **THEN** unpacking fails with a diagnostic, creates no destination and writes no file outside the staging area

#### Scenario: Protect existing work

- **WHEN** a pack or unpack target already exists, even as an empty directory or symlink
- **THEN** the command exits unsuccessfully and the target and inputs are unchanged

### Requirement: Export an offline reading copy

`doct export PATH --html -o NEW.html [--with-discussions]` SHALL render one local document into a new standalone, read-only HTML page. The page SHALL need no server or external resources and SHALL NOT execute markup or scripts supplied by the document or discussion. Without `--with-discussions` export SHALL NOT load or embed the review. Neither mode SHALL modify the source, initialize a review or replace an existing file.

#### Scenario: Send only the reading copy

- **GIVEN** the sidecar contains a distinctive private message and a quote removed from the source
- **WHEN** the author exports without `--with-discussions`
- **THEN** neither string nor any review metadata is present in the exported file
- **AND** an unreadable review does not prevent a document-only export

#### Scenario: Read and navigate the discussion offline

- **GIVEN** a review with attached, ambiguous and detached threads, including a resolved thread and a proposal
- **WHEN** a recipient opens the opt-in export offline on a narrow screen
- **THEN** they can filter by status or placement, visit threads and read quotes, authors, full messages, assignments and proposals with decisions
- **AND** they can jump to headings and navigate between a highlighted passage and its thread with the keyboard or pointer without a server
- **AND** unplaced threads remain accessible without guessed highlights

#### Scenario: Open hostile content

- **WHEN** a recipient opens an export containing untrusted HTML input, a remote resource reference and a reply containing closing tags and script text
- **THEN** no supplied code executes, no remote resource is fetched and the reply is readable as text

#### Scenario: Export before reviewing

- **WHEN** an author exports with `--with-discussions` and no sidecar exists
- **THEN** the page has no threads and the source directory gains no sidecar

### Requirement: Merge sidecar history by stable identity

`doct merge BASE OURS THEIRS` SHALL accept three valid regular sidecars with one document ID. Combine new threads, messages and suggestions by ID in deterministic history order, deduplicating identical additions. Merge status, assignee, whole anchor and pending suggestion decisions independently against the base. Validate and atomically replace only `OURS` on success. The driver SHALL NOT change the document, apply proposals or configure Git.

#### Scenario: Preserve concurrent contributions

- **GIVEN** two branches of one initialized review each add a thread and a reply to the same existing thread
- **WHEN** Git invokes the configured driver on the three sidecars
- **THEN** the merged review includes each contribution once, preserving the original discussion and each branch's reply order
- **AND** the same inputs produce the same ordering

#### Scenario: Combine compatible decisions

- **GIVEN** one branch reattaches a thread and changes its assignment, while the other resolves it and decides a pending suggestion
- **WHEN** the driver merges the review
- **THEN** the result has the new explicit anchor, assignee, status and decision, with the original quote and the suggestion's own target unchanged

#### Scenario: Do not invent a resolution

- **WHEN** the branches choose different assignees or anchors for one thread, give one suggestion opposite decisions or add different content under one ID
- **THEN** the command reports a conflict and exits nonzero without modifying any input or inserting conflict markers

#### Scenario: Reject unsafe history or files

- **WHEN** an input is corrupt, has duplicate IDs, belongs to a different review, deletes history, rewrites a message or final decision, or the output aliases another input
- **THEN** the command exits nonzero and leaves all three inputs unchanged
