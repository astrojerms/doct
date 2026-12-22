# rich-documents Specification

## Purpose

Let reviewers follow diagrams, tables, code and explicitly granted images in ordinary Markdown offline, in a browser or a terminal. Keep exact source available for discussion even when a preview is unavailable. Never run supplied content.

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

Local and connected terminal reviews SHALL identify diagrams, expose their exact source in one keyboard action and keep unsupported examples readable. Show image descriptions without requiring graphics, fetching references or interpreting supplied terminal controls. Preserve raw syntax and exact selections in diagram and code text. Generated visuals, labels and display wraps SHALL NOT supply source endpoints or extra bytes.

#### Scenario: Follow a design without image support

- **GIVEN** a sequence diagram, an unsupported Mermaid example and `![Search panel](mock.png)`
- **WHEN** a reviewer reads the file locally and joins a presentation in a text-only terminal
- **THEN** the reader can identify the diagram type, follow both examples as text and read Search panel even without the image file
- **AND** raw mode exposes the fences and literal image reference

#### Scenario: Discuss a wrapped line

- **GIVEN** repeated text in a long diagram statement and a fenced code sample
- **WHEN** the reviewer selects the second occurrence in each across a wrap and saves a comment
- **THEN** the stored starts and quotes match the corresponding UTF-8 bytes with no generated label, padding or wrap newline

#### Scenario: Inspect the drawing's own source

- **GIVEN** two drawings with repeated labels, comments and CRLF line endings
- **WHEN** the reader reaches the second drawing, presses `t` and then returns with `t`
- **THEN** raw mode shows that fence and its statements including comments, and rendered mode returns to that drawing
- **AND** following a source search hit or an attached text mark inside the fence reveals the actual occurrence, never its generated counterpart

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

### Requirement: Trace diagrams in terminal cells

Rendered local and connected Markdown reviews SHALL draw supported Mermaid flowcharts, sequences, states and entity relationships by default using Unicode boxes, lines, arrows and labels. Preserve identities, direction and connection semantics without relying on color. Keep the drawing reachable by keyboard within the pane. When a faithful drawing is unsafe, unsupported, too large or impossible to lay out, explain why and show the complete source instead.

#### Scenario: Decide which result wins

- **WHEN** a reviewer opens the bundled queue example in a Unicode terminal at 80×24 and 128×44
- **THEN** the flowchart runs left to right from Check A through Check B to Current claim?, with yes leading to Save result and no to Discard result
- **AND** both checks are distinguishable in the drawing itself and neither path depends on reading the source, color or a clipped label

#### Scenario: Trace a claim through the other three drawings

- **WHEN** the reviewer continues through the queue example at both sizes without changing modes
- **THEN** Worker and Queue have separate lifelines with ordered messages, distinguishable replies, the activation and Start timer note at Queue
- **AND** the state drawing shows entry into Queued, claim to In progress, timeout back to Queued and finish to the exit
- **AND** the data drawing groups typed fields and keys under QUEUE and JOB and shows that one queue contains zero or more jobs and each job belongs to exactly one queue

#### Scenario: Read a loop and an independent graph

- **WHEN** a reviewer compares a `graph RL` with a return edge and a `flowchart BT` reusing the same IDs
- **THEN** the first progresses right to left and its return arrow leads back to the correct step, while the second progresses upwards with its own labels and connections

#### Scenario: Refuse a misleading partial picture

- **WHEN** a document contains an unfinished edge after valid steps, an active directive, a drawing too wide for the available layout and a small supported diagram
- **THEN** each undrawable example shows a reason and all its statements, without executing instructions, losing the last line or displaying a plausible subset
- **AND** the small diagram still draws and the surrounding prose remains readable

### Requirement: Read highlighted examples in the terminal

Rendered terminal reviews SHALL label fenced code and distinguish syntax offline for the same Go, Python, JavaScript, TypeScript, JSON, shell, SQL and YAML examples as the browser. Keep unknown and over-limit examples as plain code. Preserve tabs, indentation, blank lines and complete long lines. Treat language names and token content as inert text.

#### Scenario: Compare syntax with plain code

- **WHEN** a reviewer opens each supported language, an unknown fence and an over-limit example in a color terminal
- **THEN** the language and syntax such as keywords, strings or numbers are visually distinct in each supported sample and the last two remain readable without highlighting
- **AND** with color disabled, labels, code boundaries and indentation remain clear

#### Scenario: Mark code across styles

- **WHEN** a reader selects the second `return false` in the queue example, resizes and follows the resulting text discussion
- **THEN** only that occurrence is marked, the words remain readable through syntax and review styling, and the quote is exactly `return false`

### Requirement: Preview only admitted local images in terminal cells

For local Markdown, `--asset` SHALL opt matching images into inline thumbnails in light or dark appearance on Unicode terminals with 256 colors or truecolor. Use only the bounded, passive launch snapshot and ordinary colored cells, never graphics commands or a new read of a referenced path. Offer a session-only show/hide choice in `:`. Keep a description or missing-description cue and preview status even without a picture.

#### Scenario: Recognize the granted panel

- **WHEN** a reviewer opens `doct tui docs/examples/queue.md --asset img/queue.svg` on a compatible terminal
- **THEN** a scaled view of the actual panel, including its running badge and partially filled timer bar, appears alongside the description of job 42
- **AND** hiding and showing previews after replacing the file on disk still shows the original panel without changing the grant, document or review

#### Scenario: Fit images within the reading pane

- **WHEN** a document references admitted PNG, JPEG and passive SVG images and repeats one beyond the preview budget
- **THEN** thumbnails preserve orientation and proportions as the pane changes size, without spilling into discussions
- **AND** excess or unrenderable placements retain their descriptions and a fallback reason, with the following paragraph reachable

#### Scenario: Read without thumbnails

- **WHEN** the reviewer disables previews, chooses System, sets nonempty `NO_COLOR`, uses a dumb or otherwise incompatible terminal, omits the grant or joins a URL
- **THEN** the image remains identifiable with a text explanation rather than a colored thumbnail, without probing for a file or downloading a picture
- **AND** a connected reviewer can still use the listener's authorized region evidence without receiving image bytes

#### Scenario: Keep supplied destinations inert

- **WHEN** an ungranted sibling, traversal, URL or embedded image is named in Markdown, or a granted image is mentioned only in a link, HTML, code or a reply
- **THEN** none produces a thumbnail, opens a destination, makes a network request or emits supplied terminal controls
- **AND** an invalid explicit grant still fails admission even when previews would be hidden

### Requirement: Preview technical artifacts without executing them

Recognized technical fences SHALL render offline, with accessible labels, exact source, bounded work and no new file reads. Render the supported whole model or keep readable source. The same preview and source rules SHALL apply in standalone comparisons.

#### Scenario: Read the same technical evidence at different widths

- **WHEN** a review includes flat D2, supported display math, CSV/JSON bar charts and OpenAPI JSON operations with examples
- **THEN** the browser and standalone HTML show the diagram, formatted equations, labeled numerical bars and operation examples without external services
- **AND** a narrow terminal retains understandable labels, exact source, available targets and access to surrounding prose

#### Scenario: Fall back without hiding valid neighboring content

- **GIVEN** unsupported D2, malformed math, excessive charts, an API reference or external example, and an ungranted wireframe beside valid artifacts
- **WHEN** a reviewer opens the browser, terminal or offline comparison
- **THEN** unsupported previews identify why the source or description is shown, and no partial selectable model is manufactured
- **AND** subsequent prose and valid artifacts remain reachable, with no new network requests, local reads or processes
