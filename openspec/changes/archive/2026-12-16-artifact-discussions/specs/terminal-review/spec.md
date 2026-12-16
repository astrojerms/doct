## MODIFIED Requirements

### Requirement: Review a path or session from the keyboard

`doct tui PATH|URL [--author NAME] [--asset RELATIVE ...]` SHALL open local Markdown offline or an HTTP(S) review. Identify document, layout, rendered/raw mode and focus; offer keyboard help and quit. **Review** (default) shows document and discussion side by side if they fit, else only the active pane. **Reader** fills the area with the document; **Focus** with discussion. Resize retains layout, place and thread. Opening and navigation SHALL NOT change either file or initialize a review.

#### Scenario: Read locally before commenting

- **GIVEN** a local `plan.md` without a sidecar
- **WHEN** a reader opens `doct tui plan.md`, uses `?` for help, navigates the rendered text, switches to raw source with `t` and quits with `q` in normal mode
- **THEN** the raw view exposes the Markdown syntax and the reader returns to the shell with `plan.md` unchanged and no sidecar

#### Scenario: Reserve interactive output for a terminal

- **WHEN** a user redirects the input or output of `doct tui plan.md` to a pipe
- **THEN** the command reports that a terminal is required and exits unsuccessfully without emitting an interactive display

#### Scenario: Follow a discussion in a smaller window

- **GIVEN** a live review with a document and discussion longer than the screen
- **WHEN** a reviewer opens the session URL in the terminal, changes the window size and uses `Tab` to focus and scroll the discussion
- **THEN** the reviewer can read later messages and return focus to the document without restarting the review

#### Scenario: Collapse and restore Review

- **GIVEN** both panes are visible with a later reply in focus
- **WHEN** a reviewer narrows the window until only one pane fits
- **THEN** the discussion remains readable without a squeezed or stacked document pane
- **WHEN** they return to the document and widen the window
- **THEN** both panes return with the document focused, the same passage in view and the same discussion selected

#### Scenario: Give one pane the available space

- **WHEN** a reviewer chooses Reader or Focus and resizes from narrow to wide
- **THEN** only the chosen pane occupies the reading area until the reviewer changes views
- **AND** returning to Review restores access to both panes without resetting the rendered or raw mode

#### Scenario: Supply local image evidence deliberately

- **WHEN** a reviewer opens `doct tui plan.md --asset panel.png` offline and inspects a region discussion
- **THEN** the terminal verifies it using the same bounded passive image rules as a local preview without requiring graphics
- **AND** a URL uses only the listener's evidence and rejects local asset options

## ADDED Requirements

### Requirement: Discuss artifacts without graphics

For paths and sessions the terminal SHALL offer a discoverable keyboard chooser for whole artifacts, diagram members and numeric regions of verified images, separate from text selection. Show the selected identity, readable description and source context before commenting. Support immediate comments and private presentation queues with the same target choices and permissions as the browser. Keep untrusted labels and values terminal-safe.

#### Scenario: Distinguish a route from its endpoints

- **GIVEN** two nodes labeled Run and a directed connection between them
- **WHEN** a reviewer uses keyboard help and the chooser, comments separately on one node, the connection and the whole drawing, then reopens the path
- **THEN** each thread identifies its own target and the reviewer can inspect the distinct IDs, direction and original source, not just the shared label
- **AND** selecting text with `v` in the same statement still produces a text discussion

#### Scenario: Queue a participant and a region in a narrow terminal

- **WHEN** a reviewer joins a presentation, queues a participant comment and enters a rectangle in basis points on a verified image, resizes and inspects the queue
- **THEN** both selections and messages remain distinguishable, including the participant identity and exact rectangle before sending
- **AND** an out-of-bounds rectangle cannot be queued and neither valid comment appears to another client until sent

#### Scenario: Follow a moved then removed element

- **WHEN** a new snapshot reroutes a discussed edge and later removes it
- **THEN** following the thread first reaches its current statement and later shows the original context and uncertainty without a mark on another edge
- **AND** a permitted keyboard reply reaches the same open thread in either state
