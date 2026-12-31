## MODIFIED Requirements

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

## ADDED Requirements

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

### Requirement: Try the HTML presentation without a source file

`doct demo --html` SHALL present a built-in passive HTML report in managed temporary storage on open loopback, with `--json` retaining the existing ready record. The default Markdown demo SHALL remain unchanged.

#### Scenario: Review the built-in HTML report

- **WHEN** the reviewer starts `doct demo --html` and opens the printed URL
- **THEN** they can use the report's outline and disclosures and send exact inline feedback without a project or agent
- **AND** the usual archive and cleanup commands apply to the managed sample
