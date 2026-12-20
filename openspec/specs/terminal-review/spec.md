# terminal-review Specification

## Purpose

Let reviewers read illustrated Markdown or raw source and manage messages, highlights and threads by keyboard, offline or in a live session. Make focus, discussion status and unsent input clear as panes reflow. Preserve exact source selections and artifact identities. Keep the discussion current, guard drafts and confirmations against stale submissions and respect protected identities. Reserve irreversible purge for a local path.

## Requirements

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

### Requirement: Follow and update threads

The terminal SHALL let reviewers cycle through visible threads, follow attached passages, read quotes, authors, messages, status and placement and, where permitted, reply to open threads, resolve and reopen. Use authenticated server identity and permissions. Local and open reviews SHALL use `--author`, then `DOCT_AUTHOR`, then a saved default, then `local`. Unplaced and deliberately unmarked threads SHALL remain readable without highlights.

#### Scenario: Discuss a highlight across clients

- **GIVEN** a browser reviewer highlighted a passage
- **WHEN** a terminal reviewer finds the thread with `[` or `]`, presses `r`, edits a UTF-8 reply containing spaces with Backspace, submits with Enter and presses `x`
- **THEN** the terminal shows the linked passage and the CLI reports the same thread ID, one reply and resolved status
- **AND** pressing `x` again reopens that discussion without changing its messages

#### Scenario: Keep a discussion after a deletion

- **WHEN** an editor removes the entire selected passage while the terminal is open
- **THEN** the terminal refreshes the document and shows the detached thread without highlighting unrelated text
- **AND** a reviewer can still read its messages and reply if it is open

#### Scenario: Join as a commenter

- **GIVEN** a trusted HTTPS origin and a token for a commenter named Jo
- **WHEN** a reviewer opens `doct tui URL --author Sam`, replies and tries to resolve the thread
- **THEN** the terminal identifies Jo and the commenter role, the saved reply is attributed to Jo and the thread remains open

#### Scenario: Lose the authenticated identity

- **GIVEN** an authenticated terminal session
- **WHEN** the server rejects the credentials or reports a different actor or role after reconnection
- **THEN** the terminal ends the review rather than continue to display its content or submit a previous draft under different authority

#### Scenario: Manage a terminal display preference

- **WHEN** a local reviewer sets a saved author from the keyboard, restarts, changes it and clears it
- **THEN** the TUI and CLI use the same default unless explicitly overridden and clearing restores the fallback
- **AND** neither the setting nor a matching name authorizes protected actions

### Requirement: Recover fresh state without replaying stale intent

The terminal SHALL refresh after local file or review changes and after live notifications and reconnection. Each write SHALL use the displayed Markdown revision and, for a URL, the displayed server instance. A stale target or submission error SHALL NOT silently lose the draft or retarget it. The client SHALL NOT automatically retry a mutation.

#### Scenario: Receive a reply while composing

- **GIVEN** a terminal reviewer is drafting a reply
- **WHEN** a CLI user replies to the same thread without editing the Markdown
- **THEN** the new message appears once and the unsent text remains available for the original thread

#### Scenario: Edit the document during a comment

- **WHEN** a local editor changes the Markdown while a reviewer drafts a comment, even if the selected words still occur
- **THEN** the terminal does not post the comment against the new revision using the old selection
- **AND** the reviewer can recover the text after explicitly selecting a passage again

#### Scenario: A replacement server serves identical text

- **GIVEN** a reviewer has a draft and the server restarts at the same URL with byte-identical Markdown
- **WHEN** the terminal reconnects
- **THEN** it refreshes the current review including changes missed during the interruption
- **AND** posting the preserved draft requires explicitly choosing the target again even though the Markdown revision matches

#### Scenario: Lose a response after posting

- **WHEN** the server saves a reply but the connection fails before the terminal receives confirmation
- **THEN** the terminal reports the failure and keeps the text available without submitting it again on reconnect

### Requirement: Keep terminal output and editor handoff safe

The terminal SHALL neutralize untrusted control sequences in document text, discussion, labels and diagnostics. `e` SHALL invoke the configured local editor at the relevant source line for paths only, without shell evaluation, and return control to the review even on editor failure. Vim discussion navigation remains a separate opt-in action. The handoff SHALL NOT pass discussion text, drafts, credentials or commands from a review to the editor.

#### Scenario: Display untrusted data

- **WHEN** Markdown, a filename, a message, an author or a server error contains a terminal escape sequence
- **THEN** displaying it in the terminal does not execute that sequence, including in raw mode

#### Scenario: Edit a local passage

- **GIVEN** a local path containing spaces and an editor accepting `+LINE` and a file argument
- **WHEN** a reviewer presses `e` at a passage, saves an edit and exits the editor
- **THEN** the editor receives the passage's source line and the path as one file argument and the terminal shows the changed document

#### Scenario: Decline remote editing and recover from failure

- **WHEN** a reviewer presses `e` for a URL or the configured local editor fails to start
- **THEN** the terminal indicates the problem and remains usable without opening a server-supplied path

#### Scenario: Return from a Vim discussion

- **GIVEN** a local terminal review with Vim configured as the external editor and the integration installed
- **WHEN** the reviewer presses `e`, explicitly opens the discussion in Vim, replies, returns to the passage and quits Vim
- **THEN** the terminal resumes on the original file and shows the new reply once without a Markdown save or checkpoint

### Requirement: Manage individual discussions from the keyboard

On a path or URL the terminal SHALL offer permitted keyboard actions on the selection: edit, **Delete comment** or **Delete reply**, **Remove highlight**, **Delete thread**, targeted undo, trash recovery and a copyable message link. Identify the target, explain retention and distinguish deletions from resolution. Allow cancellation without writing. Show edited state, modification time and editor separately from authorship and neutralize terminal controls.

#### Scenario: Change the second identical reply

- **WHEN** a reviewer selects the second of two identical replies, obtains its link and edits it
- **THEN** the copyable text identifies that reply by document, thread and message with a session base only for a URL
- **AND** the terminal shows the edit on that reply only, and deleting and restoring it leaves the opener and other reply intact

#### Scenario: Distinguish a mark from its thread

- **WHEN** a reviewer removes one overlapping mark, opens Delete thread, reads the warning identifying the thread and all affected messages and cancels
- **THEN** the unmarked thread remains accessible and the other mark survives
- **AND** confirming deletion separately hides the discussion until the reviewer restores it from trash, still unmarked

#### Scenario: Refresh during an edit or confirmation

- **GIVEN** a keyboard reviewer is editing or confirming a deletion
- **WHEN** another client changes the target without editing the source or the terminal reconnects after a missed change
- **THEN** the refreshed discussion reflects current visibility, mark and undo state without retargeting the pending action or silently replacing its guard
- **AND** stale intent cannot save, unsent edits remain recoverable within the same authorized session and external undo is visible on refresh

### Requirement: Separate irreversible local purge from recovery

Only on a path SHALL the terminal offer a content-free preview of the exact message history or deleted thread and descendants to be purged. Identify the stable target, warn about loss of undo and the continued existence of Git history, other branches, backups, archives, old exports and recipients' copies, then require a distinct irreversible confirmation bound to that scope and state.

#### Scenario: Reconsider after preview

- **WHEN** a reviewer cancels purge or someone restores the previewed target before confirmation
- **THEN** no payload is purged by that confirmation and another scope requires a fresh choice

#### Scenario: Limit purge to a trusted file

- **WHEN** a reviewer confirms the previewed local purge and reopens the review
- **THEN** the targeted recovery is unavailable and unrelated undo remains usable
- **AND** neither an open URL nor an authenticated editor session offers preview or purge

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

### Requirement: Correct local Markdown from the keyboard

`doct edit PATH` SHALL open a keyboard source editor for a trusted local Markdown review, not a rendered view or message composer. Identify the file, insertion point and unsaved state. Explain how to move, edit, compare, save and quit. Preserve untouched bytes, including line endings. Keep pasted text inert and terminal output safe. Only an explicit save may publish edits. Require deliberate discard before abandoning unsaved work.

#### Scenario: Correct a paragraph and reopen it elsewhere

- **GIVEN** a reviewed file with tabs, CRLF, accented text, a wide glyph and no final newline
- **WHEN** the author moves to a later paragraph, corrects one word, compares the draft with the starting source and saves
- **THEN** an external editor sees only that replacement, with no review markers or other formatting changes
- **AND** the author can save there and return to the current Markdown and discussion in `doct tui`

#### Scenario: Insert real lines in a small window

- **WHEN** an author inserts a line with Enter, pastes multiline text containing shortcut keys and terminal escapes, resizes and backspaces over a combined character
- **THEN** the caret remains reachable, the character is removed as a unit and neither wrapping nor paste executes commands or saves the draft
- **AND** comparing and returning preserves the draft, including the real line breaks but no display wraps

#### Scenario: Keep or abandon a draft without saving

- **WHEN** an author starts to quit with unsaved changes and cancels the discard
- **THEN** editing can continue at the draft and deliberately discarding it later leaves the file, review and checkpoints untouched

#### Scenario: Choose the right editor

- **WHEN** the author requests a URL, redirects the interactive editor through a pipe or supplies incomplete message-edit arguments
- **THEN** the command explains the problem without opening a source editor or changing either file
- **AND** a complete message edit still changes only the message and `e` in local terminal review still hands off to the external editor

### Requirement: Compare a conflicting draft without losing it

A refused save SHALL keep unsaved Markdown available in the editor. For a newer file in the same review, let the author compare the draft with the new disk contents, return to the draft or deliberately restart from the newer source. Never retry, silently change the save base or offer a blind overwrite. Explain how to proceed if comparison or reload is unavailable.

#### Scenario: Another editor saves first

- **GIVEN** the author changes a diagram in doct and another editor rewrites a paragraph before save
- **WHEN** saving fails and the author compares disk and draft
- **THEN** the changes to both the paragraph and diagram are visible with their sides identified and leaving comparison preserves the draft
- **AND** after explicitly discarding the draft and reloading, the author can reapply the diagram edit and save without losing the new paragraph

#### Scenario: Lose access during conflict review

- **WHEN** a file becomes unavailable or the review is replaced before the author can reload
- **THEN** the editor explains why it cannot continue against that target and neither discards the draft nor applies it to another review

### Requirement: Manage live presence from the keyboard

The terminal SHALL explain presence in keyboard help and offer joining, inspecting current participants and leaving through the command palette on live review URLs. Make the shared name, connection state and list readable without color, including at narrow widths. Leave on normal quit where reachable. A local path or local workspace SHALL NOT enable presence or contact a listener.

#### Scenario: Read the list in a narrow terminal

- **WHEN** a URL reviewer uses `?` and `:` to join, resizes to one pane and inspects more names than fit
- **THEN** the reviewer can reach each entry, distinguish their own and leave without losing the active passage or thread
- **AND** supplied names cannot execute terminal controls or forge additional entries

#### Scenario: Quit or review locally

- **WHEN** a joined terminal quits normally while connected and opens a local checkout with the same author
- **THEN** the next fresh browser list omits that terminal and the local review neither advertises the reviewer nor offers a working join command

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

### Requirement: Compare revisions in a terminal panel

`doct tui` SHALL offer, from keyboard help and the `:` palette, a separate read-only comparison panel that leaves the document view, its selections and mapped cells unchanged. Lay out each side as an ordinary rendered page, with next and previous change, the sections touched on each side, raw source for either side, resize and return to the same place. Removed rows are inert.

#### Scenario: Inspect a replacement and a pure deletion

- **GIVEN** a reviewer's earlier pass and a revision that replaces a phrase containing a wide glyph and CRLF and deletes the whole final paragraph
- **WHEN** the reviewer opens the comparison and moves through the changes with the keyboard
- **THEN** the edits from revision-history "Describe source changes as inline edits" appear under review-experience "Read a comparison before choosing what to do": the replacement shows labeled removed and added rendered text in place and the deleted paragraph appears as inert removed rows at the end-of-document insertion point
- **AND** switching to raw shows the exact old and current source bytes of each change, including the line ending

#### Scenario: Choose the pass for each target

- **WHEN** a reviewer compares a local path and, separately, a connected session
- **THEN** the local panel uses the reviewer's durable pass from revision-history "Mark a personal review pass deliberately" with the source and image evidence captured at launch, never reopening image paths
- **AND** the connected panel uses only the pass held under review-experience "Keep a live comparison pass in the open client"

#### Scenario: Select only current text near a removal

- **WHEN** the reviewer returns from a change to the document, selects with `v` from a word adjacent to the removal and posts a comment
- **THEN** the quote and byte start match the current revision exactly and contain no removed text, padding or labels
- **AND** a removed row is never a selection endpoint, a comment target or part of the current view's source ranges

#### Scenario: Resize and return without losing work

- **GIVEN** an unsent reply draft and a focused discussion
- **WHEN** the reviewer opens the comparison, narrows the window until one pane fits, toggles raw source, widens it and returns
- **THEN** the same change remains selected in the panel and the document, discussion, draft and focus are restored as they were
- **AND** typing in the draft still inserts text rather than navigating the comparison

#### Scenario: Fall back for an unmappable change

- **WHEN** a change touches a generated diagram, hidden syntax, an entity or only whitespace, or exceeds the comparison bound
- **THEN** the panel labels it a source change and offers the raw lines instead of painting a guessed rendered boundary

#### Scenario: Refresh during a comparison

- **WHEN** the file is saved or a live notification arrives while the panel is open
- **THEN** the panel marks itself outdated and recomputes only on request, never presenting the previous current side as today's source or retargeting a draft

### Requirement: Label the terminal comparison baseline

The terminal SHALL label the review-rounds baseline state, `missing`, `available` or `unavailable`, and the pass origin. Unless it is `available`, show the full current document and remaining work and substitute no other pass or guessed checkpoint. In connected sessions offer the controls of review-experience "Save a live comparison pass only on request" where it permits them.

#### Scenario: Open a comparison without a usable pass

- **WHEN** a reviewer opens the panel before ever marking a pass, and later after their recorded pass points to a missing entry or is damaged, unsafe or bound to another context
- **THEN** the panel reports baseline `missing` and then `unavailable`, shows the full current document and remaining work each time and never compares against another reviewer's pass or a guessed latest checkpoint

#### Scenario: Fail to restore a saved live pass

- **WHEN** a connected reviewer's deliberate restore of a saved live pass fails
- **THEN** the panel reports baseline `unavailable` and substitutes no other pass, while a session with no restore attempt stays `missing`

### Requirement: Mark a local terminal pass reviewed deliberately

For a local path, the terminal SHALL offer Mark reviewed from the comparison and the `:` palette, showing the identity, revision and visible discussion state to be recorded under revision-history "Mark a personal review pass deliberately". Require a cancellable confirmation. Never mark on open, comparison, reply, decision, refresh or quit. Connected sessions SHALL NOT offer Mark reviewed.

#### Scenario: Mark after a change and quit

- **WHEN** a reviewer cancels Mark reviewed, then confirms it, then quits
- **THEN** cancelling records nothing, confirming records exactly the displayed state and `doct round PATH --as NAME` afterwards reports no new changes since that pass
- **AND** a second reviewer's pass on the same file is unaffected

#### Scenario: Refuse a stale mark

- **WHEN** the file or the visible discussion changes after the reviewer opened the confirmation
- **THEN** marking fails without recording a pass and the terminal offers to inspect the new state first

### Requirement: Follow review evidence from the keyboard

From a discussion card, the terminal SHALL move by stable ID to the thread's proposals, decisions and evidence and back to the original quote or artifact target and its current placement. Label each outcome in text and paint a linked range only when its revision and bytes match the displayed source. List all remaining work. Following evidence never resolves, assigns, approves or reopens anything.

#### Scenario: Trace a comment to its proposal and back

- **GIVEN** a comment with a pending proposal and an agent reply reporting it addressed
- **WHEN** the reviewer follows the comment to the proposal, then to the evidence, then back, as defined in agent-collaboration "Follow evidence in either direction"
- **THEN** the terminal identifies the proposal's exact range and removed and added text, labels the evidence reported addressed rather than applied and returns to the original quote and the same card
- **AND** the thread remains open and unresolved

#### Scenario: Distinguish outcomes

- **WHEN** a thread has a pending proposal, an accepted proposal with its applied revision under agent-collaboration "Record the applied revision of an accepted proposal", a legacy accepted proposal, a rejected proposal and an evidence reply
- **THEN** the terminal labels them pending, applied at that revision, accepted with unknown result, rejected and reported addressed, as in review-rounds "Distinguish applied source from proposals and reports"

#### Scenario: Follow evidence after the passage disappears

- **WHEN** the discussed section is deleted after an accepted change
- **THEN** the remaining-work list, grouped as in review-rounds "Show all remaining work by kind", still offers the thread alongside stale, detached, unplaced and artifact discussions and addressed-but-open threads
- **AND** its card shows the original quote and the accepted decision with its applied revision, and no gutter mark appears on other text

### Requirement: Decide proposals and request another round from the keyboard

The terminal SHALL let a permitted reviewer decide each proposal separately and then request another round. A local path reviewer may accept or reject; a connected reviewer follows the listener's existing policy. Each decision uses the inspected guards and refreshes the comparison, proposals and remaining work before the next is enabled. Neither deciding nor requesting marks a pass reviewed.

#### Scenario: Accept one, reject another and request again locally

- **GIVEN** a local reviewer inspecting two pending proposals in the comparison
- **WHEN** the reviewer confirms acceptance of the first under agent-collaboration "Confirm only the inspected proposal" and "Decide each proposal separately", inspects the refreshed state, rejects the second and requests another round on the changed passage under "Request another round without reopening the previous one"
- **THEN** the file contains only the first edit, the first shows its applied revision, the second is rejected with source unchanged and the new request targets the current revision
- **AND** the second decision's confirmation used the state shown after the first, and the reviewer's pass is unchanged

#### Scenario: Lose to an external save

- **WHEN** another editor saves the file after the reviewer opened a confirmation
- **THEN** the decision fails without overwriting that edit, the terminal refreshes and the reviewer can reject the stale proposal or request a new one, with no automatic retry or rebase

#### Scenario: Decide in a connected session without source authority

- **WHEN** a connected open or protected reviewer without source-write authority inspects a pending proposal
- **THEN** acceptance is unavailable with an explanation of local decision, while a permitted rejection and a new request remain available

### Requirement: Answer design questions from the keyboard

`doct tui` SHALL explain question navigation in `?` help and offer it through the `:` palette. Identify the question in the document and provide a scrollable keyboard editor in an open presentation. Show focus, current choices, order, validation, private state and available actions without requiring color, graphics or a mouse. Keep raw source, mapped selections and ordinary commands distinct from the editor.

#### Scenario: Review a long question in one pane

- **WHEN** a reviewer locates the second of two similar prompts, toggles raw and rendered source, orders a long ranking, resizes to 80×24 and adds a multiline explanation
- **THEN** all choices, ranks and editing actions stay reachable, the selected question, order and caret survive reflow and `Ctrl+J` inserts a real newline
- **AND** pasted text and shortcut letters in a text field never trigger commands, queue, send or finish, and untrusted labels and input never emit terminal controls

#### Scenario: Keep controls distinct from document commands

- **WHEN** a reviewer uses the palette to choose a parameter, enters an invalid integer, corrects it and queues the answer without a mouse or color
- **THEN** the reviewer can identify the bounds, error, corrected value and unsent state before returning to the exact fence
- **AND** `v` still selects the original text and `Y` still addresses the code artifact independently, never the generated controls

#### Scenario: Revise before sending

- **WHEN** a reviewer queues a negative approval and a comment, opens `V` and edits the answer with `e`
- **THEN** the preview shows both items in order, cancellation retains the original answer, and `d` with confirmation removes just the chosen item
- **AND** `s` requires the displayed preview; the terminal requests the source snapshot with `Doct-Work: 1` and `Doct-Questions: 1` and submits on one connection per attempt, without redial, redirect or automatic retry

### Requirement: Warn before quitting with an unrecoverable draft

The terminal SHALL distinguish recoverable ordinary comment and reply drafts
from drafts kept only in memory. A keyboard exit that would lose nonempty,
unrecoverable input SHALL require explicit confirmation. Canceling SHALL
resume the same draft without changing its target, text, or insertion point.
Do not relax storage checks or write discussion on exit.

#### Scenario: Cancel or confirm loss of a memory-only draft

- **GIVEN** an unfinished ordinary comment or reply in a terminal without usable draft storage
- **WHEN** the reviewer presses Ctrl+C
- **THEN** the terminal warns that exiting discards the draft and lets the reviewer return to it unchanged or explicitly discard it and exit
- **AND** keyboard help does not promise recovery in this state

#### Scenario: Exit with nothing to lose

- **WHEN** the reviewer exits with an empty draft or exits with a durably saved ordinary draft
- **THEN** the terminal exits without a discard prompt
- **AND** the durably saved draft is available through existing recovery for that review and reviewer

#### Scenario: Quit while a comment or reply is being submitted

- **WHEN** the reviewer requests exit after starting a submission
- **THEN** a queued write that has not started is stopped and its checkpoint is not left falsely unconfirmed
- **AND** an already-started write can settle before the exit decision; canceling exit does not cancel the submission

#### Scenario: Quit after keeping draft text for copying

- **GIVEN** the reviewer kept an ordinary comment or reply for copying in this terminal session
- **WHEN** they quit without a recoverable checkpoint for that text
- **THEN** the terminal warns and lets them return to copy the text or deliberately discard it

### Requirement: Page through terminal review without losing your place

The ordinary terminal review SHALL use Page Up and Page Down to move by the current viewport in the focused document or discussion. During multiline composition, these keys SHALL instead move the caret by the draft viewport's display rows without editing, sending or retargeting the draft. Resizing or switching panes SHALL preserve the reading positions, selected thread, draft text and caret across reflow.

#### Scenario: Read both panes at a compact size

- **GIVEN** a document and a discussion with replies that each extend past the screen
- **WHEN** a reviewer pages down and back up in each focused pane, resizes between 52×16 and 80×24 and switches panes with Tab
- **THEN** paging moves in both directions, each pane retains its own place and the same thread remains selected
- **AND** paging doesn't modify the document or review records

#### Scenario: Edit a long reply across reflow

- **GIVEN** a reply draft containing hard line breaks and wrapped lines
- **WHEN** a reviewer pages in both directions through the draft and resizes or switches panes
- **THEN** the draft text, caret and target survive and text typed next goes at that caret
- **AND** paging, resizing and switching panes do not publish the draft

### Requirement: Discover terminal review controls and preferences

The ordinary review SHALL show paging, command palette and quit hints in compact normal mode, and draft-navigation hints during multiline composition, without relying on color. The existing command palette SHALL match `settings` and `preferences` as aliases for available preference actions without changing their labels, effects or eligibility.

#### Scenario: Find and apply a preference in monochrome

- **WHEN** a reviewer at 52×16 or 80×24 with `NO_COLOR` follows the command palette hint and searches for `settings`
- **THEN** the existing actionable view, density and theme choices appear and the reviewer can apply one without leaving the review
- **AND** quit and paging remain discoverable in normal mode and paging is discoverable in a multiline reply draft

### Requirement: Verify a terminal request recipient before sending

While composing a review request, the terminal SHALL show the exact recipient or indicate that it is abbreviated and offer read-only inspection of the complete handle. Inspecting, resizing, and returning to the question SHALL NOT send it or change its text, caret, recipient, or target thread.

#### Scenario: Inspect a long recipient on a compact terminal

- **GIVEN** an open text thread and a review request draft with a handle wider than the terminal
- **WHEN** an editor opens recipient inspection and reads the entire handle by paging or navigating to its ends
- **THEN** the exact handle is available and Enter does not send the request
- **AND** Esc returns to the unchanged question and sending from that composer uses the inspected recipient
