# rich-documents Specification

## Purpose

Let reviewers follow diagrams, tables and code in ordinary Markdown offline, discuss exact source passages and read the same design in a text terminal without running supplied content.

## Requirements

### Requirement: Follow Mermaid diagrams offline

Markdown browser reviews, presentations and standalone HTML exports SHALL draw supported `mermaid` fences offline as flowcharts, sequence, state and entity-relationship diagrams. Preserve direction, connections, labels and distinct identities within each drawing. Provide an accessible description and keyboard access to the original diagram source beside each drawing. Reading SHALL NOT change the Markdown.

#### Scenario: Compare routes with repeated labels

- **GIVEN** a `flowchart LR` with `A[Start] --> B{Ready?}`, `B -->|yes| C[Run] --> D[Done]`, `B -->|no| E[Run]` and `E --> B`
- **WHEN** a reviewer opens the presentation and later reads its export offline
- **THEN** the decision has two labeled exits to distinct Run steps and only the second returns to Ready
- **AND** Start leads into the decision from the left and Done follows the first Run

#### Scenario: Read independent graphs in the same document

- **GIVEN** separate `graph` and `flowchart` examples using the same node names, quoted labels, blank lines and `%%` comments
- **WHEN** the reader compares LR, RL, TD, TB and BT versions in backtick and tilde fences with CRLF endings
- **THEN** each drawing follows its own left, right, down or up progression without mixing labels or connections between examples
- **AND** the reader can identify the diagram and reveal its own source by keyboard, including the comments

#### Scenario: Trace a sequence

- **GIVEN** a `sequenceDiagram` with `participant A as App`, `A->>+B: Read`, `Note right of B: Cached` and `B-->>-A: Result`
- **WHEN** the reader follows the interaction
- **THEN** App and B have separate lifelines, the request and dashed response point in opposite directions in time order and the note is beside B
- **AND** B is active between the two messages

#### Scenario: Follow the retry path

- **GIVEN** a `stateDiagram-v2` with `state "In progress" as Busy`, `[*] --> Busy`, `Busy --> Failed: timeout`, `Failed --> Busy: retry` and `Busy --> [*]: done`
- **WHEN** the reader compares it with the same transitions under `stateDiagram`
- **THEN** both show the named state, entry and exit, and distinguish the timeout, retry and done paths

#### Scenario: Read a data model

- **GIVEN** an `erDiagram` with `CUSTOMER ||--o{ ORDER : places` and entity blocks declaring `int id PK` and `int customer_id FK`
- **WHEN** the reader inspects the relationship
- **THEN** the drawing relates one customer to zero or more orders, labels the relationship and groups each typed attribute and key with its entity

### Requirement: Fall back without executing content

Rich previews SHALL treat the input as untrusted and work without automatic external requests or execution of supplied code. Bound the work and added output for individual blocks and the document as a whole. For invalid, unsupported, potentially active or over-limit diagrams, show readable source by default instead of a partial drawing. Keep HTML reviews and discussions passive without granting them rich document resources.

#### Scenario: Keep the whole example visible

- **GIVEN** three Mermaid blocks, one with an unfinished edge after valid steps, one with an unsupported statement and one valid
- **WHEN** the reader opens the document
- **THEN** the first two show their source including the problem lines, not just the recognized steps, and the third still draws

#### Scenario: Do not run an author's instructions

- **GIVEN** diagram directives and click actions, markup in labels, a hostile fence language, a remote image and a comment imitating a diagram
- **WHEN** the reviewer opens the live page and then the exported discussion
- **THEN** neither view executes supplied code, applies supplied styles or makes an external request
- **AND** active diagrams appear as source and discussion text cannot add a drawing or load a document image

#### Scenario: Keep reading past expensive content

- **WHEN** a document includes exceptionally long labels, a dense graph and many repeated fences beyond the preview limits
- **THEN** over-limit diagrams remain readable as source and the reader can still reach the last paragraph without losing content

### Requirement: Read examples and tables at different widths

Browser reviews, presentations and offline HTML SHALL highlight fenced Go, Python, JavaScript, TypeScript, JSON, shell, SQL and YAML examples. Keep unknown or over-limit code readable as plain text. Preserve indentation, blank lines and table headers and cell relationships. Diagrams, tables, code and source SHALL remain legible and reachable by keyboard in light and dark appearance without forcing the whole page wider than the window.

#### Scenario: Inspect examples without a language service

- **WHEN** a reader opens examples of each supported language, followed by an unknown language, while offline
- **THEN** syntax such as keywords, strings or numbers is visually distinct in each supported example and the unknown example remains plain code
- **AND** text, tabs, indentation and blank lines survive either treatment

#### Scenario: Compare columns in a narrow review

- **GIVEN** a Markdown pipe table with a blank middle cell, a long unbroken value, a wide diagram and an indented code sample
- **WHEN** the reader narrows the window and changes appearance
- **THEN** each value remains identifiable under the right header and all columns, diagram labels and code lines are reachable without clipping or shrinking the text to fit
- **AND** the reader can continue through the surrounding prose without scrolling it sideways

### Requirement: Find the discussed source again

Browser and exported discussion views SHALL project attached text marks on the corresponding original source text across syntax highlighting and diagram source controls. Following a text discussion SHALL bring its projectable passage into view even when its source was collapsed. Generated graphics and captions SHALL NOT stand in for a source passage.

#### Scenario: Return to a diagram statement

- **GIVEN** a discussion on the second occurrence of a label in Mermaid source, also shown in the drawing
- **WHEN** the reader follows the thread after reload and again in a standalone export with discussions
- **THEN** the corresponding source occurrence is visible and marked, not the first occurrence or a generated label

#### Scenario: Reattach across syntax colors

- **GIVEN** two identical multiline code fragments containing accented text, indentation and CRLF
- **WHEN** a reviewer reattaches a thread across highlighted tokens in the second fragment and reopens the review
- **THEN** only that range in the second fragment is marked, including in a subsequent discussion export

#### Scenario: Separate a diagram from its source

- **GIVEN** a typed discussion of an edge and a text discussion of its statement
- **WHEN** a reader follows the text thread and then the edge thread
- **THEN** the text mark still identifies only the mapped passage and the edge discussion identifies the relationship, not a second text highlight
- **AND** a missing relationship cannot borrow the text mark as evidence of placement

### Requirement: Read the same design in a text terminal

Local and connected terminal reviews SHALL identify diagram examples and show their source, including unsupported examples, and show image descriptions without requiring graphics, fetching references or interpreting supplied terminal controls. Keep raw syntax available and allow exact selections in diagram and code text without including generated labels or display wrapping.

#### Scenario: Follow a design without image support

- **GIVEN** a sequence diagram, an unsupported Mermaid example and `![Search panel](mock.png)`
- **WHEN** a reviewer reads the file locally and joins a presentation in a text-only terminal
- **THEN** the reader can identify the diagram type, follow both examples as text and read Search panel even without the image file
- **AND** raw mode exposes the fences and literal image reference

#### Scenario: Discuss a wrapped line

- **GIVEN** repeated text in a long diagram statement and a fenced code sample
- **WHEN** the reviewer selects the second occurrence in each across a wrap and saves a comment
- **THEN** the stored starts and quotes match the corresponding UTF-8 bytes with no generated label, padding or wrap newline

### Requirement: Compare visual designs offline

A standalone HTML comparison SHALL show the two selected designs with their own supported drawings, source and captured images. Identify additions, removals, changes and unavailable evidence without guessing a match. Keep descriptions and source accessible when graphics fail. Apply the same passive, bounded preview rules on each side. Terminal comparisons SHALL identify visual changes through source and image evidence without requiring graphics.

#### Scenario: Review a rerouted diagram

- **GIVEN** a named flowchart with two steps labeled Run
- **WHEN** the author redirects a branch from one step to the other and a reviewer opens the comparison offline
- **THEN** the two drawings show the distinct destinations, and the reader can inspect the corresponding old and new statements by keyboard
- **AND** the terminal identifies the changed connection even though the displayed labels match

#### Scenario: Compare different images under the same name

- **GIVEN** two checkpoints of identical Markdown captured different versions of the referenced panel image
- **WHEN** the reviewer removes the working image and compares those checkpoints
- **THEN** the browser still shows the two distinct panels and the terminal identifies which image changed despite no source difference
- **AND** a third checkpoint without that image shows it as unavailable rather than borrowing either panel or treating missing evidence as unchanged bytes

#### Scenario: Read a broken revision safely

- **WHEN** one side replaces a valid drawing with unsupported directives, hostile markup and a remote image reference
- **THEN** the good drawing remains readable, the unsupported diagram appears as source and opening the report runs no supplied code or external requests
