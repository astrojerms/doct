# artifact-discussions Specification

## Purpose

Let people and agents discuss whole Markdown artifacts, individual diagram elements and verified image regions across clients. Follow the same target after a layout change, and keep the original selection and conversation available when placement is uncertain.

## Requirements

### Requirement: Discover the same artifacts without a drawing

A Markdown review SHALL expose a bounded, source-ordered `artifacts` inventory with artifact kinds, keys, exact source ranges, readable context and selectable `target` objects. Include whole supported Mermaid drawings, fenced code, pipe tables and local image references. Rendered and source-only views SHALL agree on identities and eligibility given the same evidence. Distinguish unavailable or ambiguous choices from valid ones. Discovery SHALL NOT write either file.

#### Scenario: Inspect a design from either view

- **GIVEN** a document with an accented heading, CRLF, two diagrams reusing `A`, a fenced Go example, a table and a wireframe
- **WHEN** a browser reader and a source-only caller inspect the same authorized revision
- **THEN** they can identify each whole artifact, distinguish the two `A` elements by parent and find their surrounding source in that revision
- **AND** the source-only caller needs neither HTML nor image bytes to identify the choices

#### Scenario: Do not invent diagram elements

- **WHEN** Markdown includes example syntax inside a code fence, an incomplete diagram and a drawing beyond the supported limits
- **THEN** none supplies selectable diagram parts from a recognized prefix or from quoted examples
- **AND** the original text remains reviewable and no discussion body or HTML imitation supplies a target

### Requirement: Distinguish meaning from source evidence

An artifact comment SHALL bind a typed `target` to the selected artifact independently of its exact original UTF-8 `anchor` and `original_quote`. Use zero-based byte ranges with exclusive ends on the reviewed revision. `target.kind` SHALL be `artifact`, `node`, `edge`, `participant` or `region`. Include `artifact` with `kind` and `key`, `element` for a diagram member, or `image` and `rect` for a region. Preserve the original selection when placement changes.

#### Scenario: Separate a drawing, a connection and its text

- **GIVEN** a `mermaid` fence with `A[Run] --> B[Run] --> C`
- **WHEN** reviewers discuss the entire diagram, the second edge, node B and the second `Run` in the source
- **THEN** four separate threads reopen on the drawing, B to C, B and the literal source occurrence respectively
- **AND** even where member selections share a statement, their targets differ and only the text discussion uses passage matching

#### Scenario: Keep the selected bytes

- **WHEN** a reviewer revisits whole code, table and image discussions after moving the blocks past multibyte prose
- **THEN** their original anchors still identify the original block or image syntax without normalizing whitespace or line endings
- **AND** current ranges identify the moved constructs, not matching text elsewhere

### Requirement: Establish a unique parent before following a member

A unique authored name SHALL identify a compatible artifact across edits: `%% id: NAME` inside Mermaid or `<!-- id: NAME -->` immediately before other artifacts. Without a name require a unique matching diagram structure independent of layout and statement order, exact code or table source, or exact local image path. Never break ties by proximity, byte offset, occurrence, display label or a member found elsewhere.

#### Scenario: Follow an unnamed drawing across layout changes

- **GIVEN** a discussion on a flowchart and another on one of its branches
- **WHEN** the author moves the fence, changes LR to TD and reorders the statements without changing the relationships
- **THEN** both discussions attach to the same drawing and branch despite different node positions, arrow paths and source offsets

#### Scenario: Require a unique name

- **GIVEN** separate drawings named `primary` and `backup` with the same nodes
- **WHEN** the author copies `primary` without changing its name
- **THEN** the whole and member discussions on `primary` become ambiguous even if the original is at its old start
- **AND** `backup` remains selectable, and removing both `primary` drawings leaves their discussions detached

#### Scenario: Distinguish repeated whole artifacts deliberately

- **WHEN** two identical unnamed tables or two unnamed references to the same picture are offered for review
- **THEN** neither occurrence is silently selected for a typed discussion
- **AND** giving each a distinct adjacent name permits separate selections that follow those names across a move

### Requirement: Identify diagram members by role within the parent

Use diagram-local identifiers for flow nodes, named states, entities and sequence participants. Edges SHALL include flow connections, state transitions, entity relationships and sequence messages. Identify an edge by a unique `%% edge: NAME` on the preceding line of a single relationship or by its unique ordered endpoint IDs, connection semantics and label. Distinguish repeated references from competing declarations. Never resolve through a display alias alone.

#### Scenario: Return to the right Run step

- **GIVEN** a named flowchart with `A[Run]`, `B[Run]` and several connections referring to `B`
- **WHEN** the author moves B, changes its label and adds another reference to B
- **THEN** B's discussion follows B, not A or the first remaining `Run`
- **AND** removing B and all its references leaves the discussion unplaced even if another node takes its old label

#### Scenario: Inspect lifelines, states and entities

- **WHEN** a reviewer discusses participant `W` aliased as Worker, a message to `Q`, named state Busy, a retry transition, entity JOB and its relationship to QUEUE
- **THEN** each thread identifies the appropriate participant, node or edge in its own diagram with the corresponding declaration or statement
- **AND** repeated uses of `W` do not create rival participants, while competing declarations cannot silently transfer its discussion

#### Scenario: Do not count arrows from the top

- **GIVEN** separate discussions on `A -->|yes| B`, `A -->|no| B` and the reverse connection in a named diagram
- **WHEN** another identical yes edge is added
- **THEN** only the yes discussion becomes ambiguous and no choice of the first or last yes edge is offered as a unique match
- **AND** in a separately authored pair of otherwise identical edges with distinct explicit names, each name follows its own edge across reordering

#### Scenario: Decline a lossy edge name

- **WHEN** the same edge name occurs twice in one drawing or precedes a chain with two relationships
- **THEN** that name cannot identify a single edge and no prior discussion using it follows an arbitrary segment

### Requirement: Verify image regions independently of Markdown

A region SHALL require one image reference, its exact admitted relative `image.path`, the SHA-256 of the original admitted bytes in `image.sha256` and a `rect` of integer `x`, `y`, `width`, `height` in 0–10000 basis points of the oriented image from top left. Require positive area entirely inside the image. Whole-image discussions identify the reference, not a verified area. No path, digest or prior selection grants access to a file.

#### Scenario: Keep the same corner through resize

- **GIVEN** a verified selection at `x=5000`, `y=0`, `width=5000`, `height=5000`
- **WHEN** the viewer scrolls, zooms or changes the displayed width of the same image
- **THEN** the upper-right quarter of the oriented image remains selected and a text reader can identify that same rectangle

#### Scenario: Check the evidence again

- **GIVEN** a whole-image thread and a region thread on a wireframe
- **WHEN** the file changes on disk without changing Markdown
- **THEN** an existing immutable viewing snapshot still refers to the original bytes, but a fresh grant of the replacement leaves the region detached and identifies the mismatch
- **AND** without a grant the region is unverified, the reference discussion remains identifiable and neither read silently grants access

#### Scenario: Reject an unsafe selection

- **WHEN** a caller offers stale image evidence, an ambiguous reference, a fractional coordinate, a zero-width or overflowing rectangle or a path without admission
- **THEN** no region discussion is created, no batch item is published and no uninitialized review is created by that action

### Requirement: Keep uncertain discussions available without false placement

Resolve each original target against the current authorized snapshot. Only a unique verified match SHALL give `location.state` of `attached` with current `start`, `end` and readable current context. Report competing matches as `ambiguous`, missing or unverifiable targets as `detached`, with a `reason` and no current range or mark. Keep original context, revision, status and visible conversation available independently of placement.

#### Scenario: Reopen an old question after edits

- **GIVEN** a thread on a renamed participant in a named sequence diagram
- **WHEN** a reviewer follows the thread, then the diagram becomes unsupported and later the unique target returns
- **THEN** the reviewer can compare original and current statements, see uncertainty without a stale mark while unsupported and find the participant again on restoration
- **AND** no read changes the original selection or reinstates a deliberately removed mark

#### Scenario: Answer without retargeting

- **GIVEN** an authorized reviewer opened a thread in a browser and a different reviewer sent a private selection in a presentation
- **WHEN** terminal, CLI and MCP reviewers inspect the published questions after one element moves and the other disappears
- **THEN** they can distinguish the two original targets, reviewed and current revisions, surrounding context and current placement or reason for uncertainty
- **AND** permitted replies by open thread ID reach the original conversations, including the unplaced one, without implying review approval or permission to edit source

### Requirement: Compare today's discussions across designs

Terminal and standalone HTML comparisons SHALL identify each currently visible discussion and show its placement independently on both sides. Distinguish moved and unchanged placements, lost and regained targets, ambiguity and detachment. Show a source range only where attached and explain uncertain placement. Use the current selection, not a guessed correspondence between revisions. Never restore marks or infer past discussion state.

#### Scenario: Separate a move from a missing target

- **GIVEN** discussions of a paragraph, a node and an edge in a named drawing
- **WHEN** a reviewer compares a design with one that moves the intact paragraph, reorders the node statement and removes the edge
- **THEN** both views distinguish the two moves from the detached edge and reversing the comparison shows the edge regaining placement
- **AND** duplicating the named drawing instead shows ambiguity, not a move to the first copy

#### Scenario: Compare one reference and two kinds of evidence

- **GIVEN** a discussion on an image reference and one on a verified region of that image
- **WHEN** the same Markdown is compared with different image bytes on the second side
- **THEN** the reference stays attached while the region loses placement with an image mismatch, distinct from missing evidence
- **AND** a restore preview checks the proposed Markdown against the available current images, not the checkpoint's historical pixels

#### Scenario: Use only the review visible today

- **WHEN** a reviewer compares two older designs after a discussion is resolved and unmarked, another is deleted and a new question is posted
- **THEN** the resolved and new discussions are identifiable on both sides even where unplaced, no removed mark returns and the deleted discussion is absent
- **AND** the report does not suggest that the new question existed when either design was saved

### Requirement: Revisit the selected artifact after reconnect

Sync SHALL preserve visible artifact targets, original source evidence and discussion identities independently of placement. Reopen against the reconciled Markdown using only the evidence available to that reader. Do not fetch, transfer or grant images, substitute a similar target or turn an unplaced artifact discussion into a text selection.

#### Scenario: Follow a moved drawing

- **GIVEN** a reviewer comments offline on one edge of a named diagram and another moves the drawing on the hub
- **WHEN** they synchronize and reopen both files
- **THEN** the same edge discussion points into the moved diagram with its original statement and reviewed revision intact
- **AND** duplicating the named diagram instead leaves the discussion ambiguous without choosing either drawing

#### Scenario: Reply without the pixels

- **GIVEN** a hub has two region discussions on the same image reference
- **WHEN** a reviewer takes the design offline without the image, replies to one region by thread ID and reconnects
- **THEN** the reply follows only that rectangle and both selections retain their original image evidence without reading an image file
- **AND** both remain unverified without a separate matching grant, even if a file of the same name exists beside the checkout

### Requirement: Keep artifact identity through Vim and GitHub review

Vim and local GitHub reference resolution SHALL identify the selected typed discussion, not just its quoted statement, and show its current placement or reason for uncertainty. Only verified attachment permits navigation to the current source. Neither integration grants image access. A reply SHALL preserve the original target and evidence, including for an unplaced selection.

#### Scenario: Choose between edges in one statement

- **GIVEN** discussions of both connections in `A --> B --> C` and of the same statement as text
- **WHEN** a reviewer chooses the second connection in Vim and a teammate follows a reference to that discussion
- **THEN** both can distinguish B to C from A to B and the text thread, even where the source ranges coincide
- **AND** after moving the named diagram and reopening the source, Vim returns to that connection's current statement, not its former line

#### Scenario: Identify a rectangle without opening its image

- **GIVEN** two region discussions on one image reference with the file present next to the Markdown
- **WHEN** a teammate follows one reference and replies to that thread in Vim
- **THEN** the chosen rectangle remains identifiable but unverified, no image is opened and only the chosen thread gains a reply
- **AND** substituting the other rectangle under the same IDs and source invalidates the original reference

### Requirement: Keep terminal previews independent of discussion targets

A terminal drawing, thumbnail or fallback SHALL NOT change artifact discovery, placement or the selection sent with a comment. Identify the chosen object or member by its typed target and show its own source evidence. Neither visual position nor generated text supplies a source endpoint. A preview is neither necessary nor sufficient to verify a region.

#### Scenario: Discuss the second check and its incoming arrow

- **GIVEN** the queue example with two steps labeled Check in `verify`
- **WHEN** a reviewer uses `Y` to discuss `B` and the `compare` edge, then opens the source with `t` and selects the second `Check` as text
- **THEN** the browser, terminal and source-only clients distinguish node `B`, the arrow from `A` to `B` and the exact second source occurrence even though all three refer to one line
- **AND** neither a generated Check label nor the drawn arrow can be selected as a text boundary

#### Scenario: Change the view without changing the choice

- **GIVEN** a presentation with two messages between Worker and Queue and a private comment on the second message
- **WHEN** the terminal switches between drawing and source and resizes until the drawing no longer fits
- **THEN** the same participant and message choices remain available even in a layout fallback, with no new targets from repeated labels or lifelines
- **AND** sending the queue delivers the selected second message and its original statement, not the first message or the whole diagram

#### Scenario: Verify the panel rather than the thumbnail

- **GIVEN** the queue panel admitted with `--asset img/queue.svg` and a region discussion at `7000,3000,3000,3000`
- **WHEN** a reviewer resizes the thumbnail, disables previews and inspects the region again
- **THEN** the same original image digest and rectangle in basis points remain verified and available for discussion, independent of cell dimensions
- **AND** reopening without evidence leaves the region unverified and unavailable for new selection, but the reviewer can still discuss the reference and reply to the open region thread where permitted

### Requirement: Discuss bounded technical evidence across clients

Technical artifact members SHALL use a unique compatible parent, typed identity, and exact original source bytes. Browser and TUI choices SHALL agree with CLI and MCP discovery. Whole-fence code targets SHALL retain their prior meaning. Versions before format 9 SHALL NOT contain a new technical member.

#### Scenario: Compare designs and pinpoint a detail

- **GIVEN** two checkpointed designs containing a flat D2 diagram with repeated display labels and a wireframe image admitted by an explicit grant
- **WHEN** a reviewer compares the designs side by side, zooms a browser diagram, selects one node or edge, and annotates a wireframe rectangle
- **THEN** they can choose the same diagram item before and after zooming and identify the rectangle independently of its size on screen
- **AND** a narrow terminal exposes the same choices and their source evidence without needing graphics

#### Scenario: Discuss a specific expression, value and example

- **GIVEN** a Markdown review containing formatted math, charts from inline CSV and JSON, and inline OpenAPI 3 JSON with request and response examples
- **WHEN** a reviewer creates a discussion about an equation, chart record, operation or example and a CLI or MCP reader opens it
- **THEN** the reader can identify exactly the same expression, data record, method and path, or request or response example and original bytes without interpreting pixels
- **AND** source-only access discloses no additional local resources and requires no network

#### Scenario: Refuse false placement after edits

- **GIVEN** a rich member discussion in a uniquely named fence
- **WHEN** the author moves and reorders the fence or its valid members
- **THEN** the discussion attaches only while its parent and identifiable member remain unique and supported
- **AND** duplication, deletion, or unverifiable content is unplaced with a reason across browser, TUI, CLI and MCP; original quote and revision do not change

#### Scenario: Keep prior whole-fence discussions

- **GIVEN** a supported technical fence that already has a whole-fence code discussion from an older client
- **WHEN** a new client displays its rich preview or a text-only fallback
- **THEN** the original whole-fence target, quote and discussion ID still resolve under the existing code rules
- **AND** a newly selected member does not replace that whole-fence target

#### Scenario: Connect clients across the preview upgrade

- **GIVEN** a document with technical fences and discussions compatible with an earlier client
- **WHEN** a newer source client connects to an earlier listener, or an earlier source client connects to a newer listener
- **THEN** they can inspect the same whole-fence code targets without silently inventing technical member choices
- **AND** a client that cannot faithfully read a published member receives a compatibility diagnostic rather than a misleading partial review

#### Scenario: Upgrade only on a committed member

- **WHEN** a user reads, compares, drafts, rejects a stale write, or publishes a previously supported whole-fence target
- **THEN** the review format remains unchanged by technical preview support
- **AND** the first committed technical member, immediate or batched, writes version 9 and preserves prior discussions and answers; older clients decline this newer format without changing the review
