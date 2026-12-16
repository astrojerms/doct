## MODIFIED Requirements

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

## ADDED Requirements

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
