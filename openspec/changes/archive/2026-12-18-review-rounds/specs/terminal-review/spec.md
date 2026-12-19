## ADDED Requirements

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
