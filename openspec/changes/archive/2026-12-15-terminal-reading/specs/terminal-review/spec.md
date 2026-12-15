## MODIFIED Requirements

### Requirement: Review a path or session from the keyboard

`doct tui PATH|URL [--author NAME]` SHALL open local Markdown offline or an HTTP(S) review. Identify document, layout, rendered/raw mode and focus; offer keyboard help and quit. **Review** (default) shows document and discussion side by side if they fit, else only the active pane. **Reader** fills the area with the document; **Focus** with discussion. Resize retains layout, place and thread. Opening and navigation SHALL NOT change either file or initialize a review.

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

### Requirement: Select exact Markdown through terminal cells

In rendered and raw modes `v` SHALL select exact bytes of the displayed revision including both endpoint cells in either direction, with a zero-based byte start. Grapheme clusters and tabs are single stops regardless of width. Reject uncertain endpoints, generated spacing and decorations rather than rounding or searching for similar text. Resize, layout and density changes SHALL preserve mapped endpoints and direction on unchanged source.

#### Scenario: Pick the second occurrence in reverse

- **GIVEN** the source `é go *go*`
- **WHEN** the reader selects from the last rendered `o` back to its `g`, presses `c`, types a question and presses Enter
- **THEN** the new thread quotes `go` at byte 7, not the first occurrence or the surrounding emphasis markers
- **AND** the question appears on the selected occurrence under the configured display author

#### Scenario: Cross a wrap and a real line ending

- **GIVEN** a passage with a wide glyph, a combining sequence, a tab, emphasis and a CRLF line ending
- **WHEN** a reviewer selects across those elements and a soft wrap and presses `H`
- **THEN** the open highlight has no messages and its exact quote includes the tab, intervening syntax and CRLF but no extra newline at the wrap
- **AND** movement over a wide glyph or combining sequence does not select a partial grapheme

#### Scenario: Reject a decoration as a boundary

- **WHEN** a selection endpoint has no reliable source mapping, such as a generated list marker
- **THEN** the terminal does not create a thread at a guessed location
- **AND** the reader can switch to raw mode to select source syntax directly

#### Scenario: Reflow a selected phrase before commenting

- **GIVEN** `Café one database per worker; one database per worker.` with the second phrase wrapping onto another screen row
- **WHEN** a reader selects that second `one database per worker`, resizes, changes density, switches between Reader and Review and posts a comment
- **THEN** the thread quotes exactly `one database per worker` at UTF-8 byte 31 on that revision, with no gutter, padding or display newline
- **AND** following it returns to the second occurrence after reflow

#### Scenario: Select across aligned cells and inspect raw source

- **GIVEN** a table row `| A | longer |` displayed with extra alignment padding
- **WHEN** a reader selects from `A` through the final `r`
- **THEN** the exact quote is `A | longer`, not the painted cell separators or padding
- **AND** raw mode still exposes the literal pipes, spaces and source lines for direct selection

## ADDED Requirements

### Requirement: Read structured Markdown at a comfortable width

The rendered terminal SHALL distinguish heading levels, paragraphs, lists, quotations, tables and code. Use whitespace between blocks and padding around the text where space permits. Limit automatic prose width even in wide panes and respect a configured reading width within the available columns. Wrap prose between words when possible, keeping grapheme clusters intact. Do not apply prose formatting to raw source.

#### Scenario: Scan a design before reading a section

- **WHEN** a reviewer opens a long design with nested headings, paragraphs, a quotation and a list at automatic width in a wide terminal
- **THEN** the title and successive heading levels are distinguishable from each other and body text without color alone
- **AND** sections and paragraphs have visible separation, the column has side padding and prose wraps before the far edge of the pane

#### Scenario: Read short words and long tokens in a narrow pane

- **WHEN** the remaining columns cannot fit the next word but a fresh row can
- **THEN** the whole word starts on the next row, including when part of the word is emphasized
- **AND** an identifier longer than a row continues between whole graphemes without losing text or overrunning the adjacent pane

#### Scenario: Compare table values and trace a code block

- **GIVEN** a table with unequal cell widths and an empty middle cell, followed by fenced code with indentation and a blank line
- **WHEN** the reviewer reads it in a wide pane and then narrows the pane
- **THEN** columns line up under their headers where they fit and each value remains identifiable by row and column when they do not
- **AND** code remains distinct from prose, with indentation, blank lines and the content of long lines still readable

### Requirement: Follow marked passages in the terminal margin

The terminal SHALL indicate projectable highlights in a document gutter where space permits, distinguish the active mark and let the reviewer follow the corresponding quote by keyboard. Text, focus, selection and discussion state SHALL remain legible with contrasting foreground and background in light, dark and system appearance. Distinguish states without relying on color alone.

#### Scenario: Visit overlapping marks after wrapping

- **GIVEN** two visible discussions marked on overlapping passages
- **WHEN** the reviewer visits each in turn and changes the pane width
- **THEN** the active indicator follows the correct rendered passage and each discussion remains independently reachable with its own quote
- **AND** the gutter neither replaces document text nor becomes a selection endpoint

#### Scenario: Avoid a misleading marker

- **WHEN** a highlight is removed, its placement is detached or ambiguous, or its range splits a displayed grapheme
- **THEN** the discussion remains readable with its quote and an explanation but no false gutter mark or highlight appears

#### Scenario: Recognize state in each appearance

- **WHEN** a reader focuses each pane, selects styled text over a marked passage and visits open and resolved threads in light, dark and system appearance
- **THEN** the words remain readable and the reader can identify focus, the selection, the active discussion and its status using attributes, symbols or labels in addition to color
