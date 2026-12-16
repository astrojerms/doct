## MODIFIED Requirements

### Requirement: Read structured Markdown at a comfortable width

The rendered terminal SHALL distinguish heading levels by their labels and styling, not Markdown markers. Separate paragraphs, lists, quotations, links, tables and code. Use whitespace between blocks and side padding where space permits. Limit automatic prose width even in wide panes and respect a configured reading width within available columns. Wrap prose between words when possible, keeping graphemes intact. Do not apply prose formatting to raw source.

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

#### Scenario: Separate heading syntax from the author's label

- **GIVEN** a title, `## Claim #42`, a nested list, a wrapped blockquote and a link in prose
- **WHEN** a reader jumps to that section with `o` and reads without color
- **THEN** the heading reads `Claim #42`, list depth is visible, the quote remains set apart across wraps and the link label stands out from surrounding text
- **AND** selecting the heading label with `v` quotes exactly `Claim #42`; `t` in normal mode reveals the original heading markers and link destination

#### Scenario: Scan the operator table and the guard

- **WHEN** a reviewer reads the stalled-job example at 128×44 and 80×24
- **THEN** a distinct header separates column names from values and the reader can tell who discards a previous worker's result even when the table must reflow
- **AND** a separate Go panel identifies the language, sets off the code from both prose and inline code and keeps both `return false` lines individually selectable
- **AND** table rules, repeated column labels, panel edges and language badges cannot become selection endpoints

## ADDED Requirements

### Requirement: Identify the active pane and next keyboard action

The terminal SHALL visually separate navigation, document and discussion and show focus without relying on color. A compact status bar SHALL identify focus, local or live connection state and keys relevant to the current interaction. Give prompts, errors, draft input and essential controls priority over decorative rules, long titles and secondary hints. Preserve keyboard help, the command palette and access to raw source.

#### Scenario: Change panes with a long document name

- **WHEN** a reader opens a local review at 128×44, narrows to 80×24, uses `Tab`, then cycles Review, Focus and Reader with `Ctrl+L`
- **THEN** the reader can identify the current view, focused pane, local state and how to switch back, without a long filename displacing them or bleeding into content
- **AND** `?` explains the keys, `:` offers view choices and `t` in normal mode switches between raw and rendered views without choosing another layout

#### Scenario: Reduce chrome before losing the active action

- **WHEN** a connected reviewer selects text, starts a comment and loses the connection while typing in a narrow window
- **THEN** the selection hints give way to draft controls, the interruption is visible and neither the caret nor the way to leave the draft is obscured by normal shortcuts
- **AND** typing `q`, `t` or `:` in the draft inserts text rather than quitting, switching mode or opening commands; reconnection does not submit it

### Requirement: Read a conversation beside its target

The terminal SHALL pair distinct active and other margin marks with a discussion card that separates the target and status, author and time, opener and replies. Distinguish unsent input from published messages and show where typing goes even when inspecting another pane. Preserve the selected bytes or typed target, discussion and draft through layout changes on the same snapshot. Do not paint a false mark to fill an empty or unplaced state.

#### Scenario: Follow the second guard and inspect a reply

- **GIVEN** marked discussions on each `return false` in the stalled-job example, with a reply on the second
- **WHEN** a reviewer follows them with `[` and `]`, then presses `r` on the second open thread
- **THEN** the active margin cue moves between the two occurrences, the card distinguishes the quote, open status and authors of the opener and reply, and the draft has its own visible insertion point
- **AND** after `Tab`, `Ctrl+L` and resize the reviewer can return to that exact occurrence and continue typing at the same point without sending anything

#### Scenario: Compare a browser reply with an unsent terminal reply

- **GIVEN** a live discussion of the connection between the two Check nodes and a separate text discussion of its statement
- **WHEN** a terminal reviewer drafts a reply on the connection, switches views and a browser reviewer replies there
- **THEN** the new reply appears once on that card, separate from the unsent text, and the same connection remains the draft target rather than either node or the text thread
- **AND** after deliberate submission the browser shows the terminal reply once on that connection

#### Scenario: Open the discussion without a selected message

- **WHEN** the reviewer switches from a document with no discussions to its discussion pane, then receives and visits a highlight without messages
- **THEN** the empty pane identifies how to return to the document and the highlight shows the selected passage and status without inventing an author or reply
