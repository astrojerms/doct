# workspaces Specification

## Purpose

Review an explicit set of project documents without exposing the rest of a checkout. Find open work across authorized discussions, follow links to exact targets and return to personal bookmarks without transferring access or pending actions between reviews.

## Requirements

### Requirement: Open a workspace only by explicit choice

`doct workspace ROOT` SHALL use only `ROOT/doct.workspace.json`: strict version 1 JSON with `documents` pairing relative `path` and initialized `document_id`, optional `exclude` paths and `storage` of `adjacent` (default) or `project`. Exclude case-folded exact paths and their subtrees before document access. No directory walks, patterns, nested settings or grants from this file. Single-document commands SHALL NOT consult it.

#### Scenario: Create an explicit project

- **GIVEN** initialized `plan/notes.md`, `design/notes.md` and an unrelated file
- **WHEN** the owner runs `doct workspace . init plan/notes.md design/notes.md`
- **THEN** the new configuration lists only the two named paths with their existing IDs and neither source nor review changes
- **AND** an existing configuration, uninitialized document or invalid selection fails without overwriting or partially creating the file

#### Scenario: Exclude before opening

- **GIVEN** the list includes `docs/private.md`, `docs/Drafts/old.md` and `docs/draftsmanship.md` and excludes `docs/private.md` and `docs/drafts`
- **WHEN** a reviewer opens the project even with the first two files missing or unreadable
- **THEN** only the third is eligible and no excluded file or sidecar is inspected
- **AND** a listed directory, wildcard, parent directory or link in document content cannot add files

#### Scenario: Compare names consistently across filesystems

- **WHEN** an exclusion and an included path component differ only by composed versus decomposed accents or case
- **THEN** comparison using canonical decomposition, Unicode simple folding and NFC recomposition excludes the path, and two included paths colliding by the same comparison are invalid
- **AND** this comparison never rewrites labels, review IDs, authorization identities, document text, queries or source coordinates

#### Scenario: Refuse an ambiguous manifest

- **WHEN** configuration contains unknown or duplicate fields, a wrong type or version, duplicate IDs, ambiguous portable names, file/directory collisions, an unsupported ID, a hidden or reserved component, an absolute, noncanonical or traversing path, or exceeds the specified bounds
- **THEN** workspace opening fails without rewriting any data, skipping a bad entry or broadening scope
- **AND** an ordinary `doct read PATH`, `doct serve PATH` or `doct mcp PATH --as sam` still works independently of the invalid project

### Requirement: Contain each file operation within its approved binding

Workspace I/O SHALL use checked non-following operations under a pinned root. Recheck configuration and directory identities at use. Allow bounded regular files only, without link or credential aliases. Validate the loaded review ID against configuration before content, revision diagnostics or events and under write locks. Fail closed on unsupported systems. Detected configuration changes require reopening.

#### Scenario: Substitute a component after opening

- **WHEN** a source, its parent, root, review, staging destination or recovery location is redirected or replaced with a symlink, hard-linked file, device or FIFO before use
- **THEN** the affected operation cannot read through the redirection, hang on the FIFO, publish outside the approved binding or expose target details
- **AND** substituting the access file, certificate or key, including under an allowed name, never makes it a review document

#### Scenario: Distinguish a save from a new review

- **WHEN** an editor atomically replaces a regular source in its approved directory
- **THEN** the next authorized snapshot reflects the new bytes and a write guarded by an older revision fails
- **AND** replacing the sidecar with a different review under the same name, even with a separately authorized ID, cannot retarget the binding

#### Scenario: Replace project settings

- **WHEN** a running project detects changed, removed, unsafe or replaced configuration
- **THEN** current queries, subscriptions and new writes lose access rather than adopting the change
- **AND** restarting or reopening against a reviewed configuration establishes a new scope

### Requirement: Navigate a scoped document tree

The workspace browser and `doct workspace ROOT|ORIGIN tui` SHALL offer a tree of readable documents with relative labels, distinct IDs and visible total and open thread counts. CLI `list` and MCP `tree` SHALL expose the same catalog within their scope. Apply exclusions and grants before opening candidates. Omit unusable reviews and empty branches. Never reveal restricted labels, existence, counts, previews or errors.

#### Scenario: Count only the current discussion

- **GIVEN** one allowed review with two open threads including an unmarked one, one resolved unplaced thread and one deleted thread, and another private directory
- **WHEN** a reader opens the tree, searches and inspects results
- **THEN** that document has three visible discussions, two open, and the private directory contributes no label, total, snippet or result
- **AND** a broken or changed file outside the caller's scope cannot affect the query

#### Scenario: Stay current outside the selected document

- **WHEN** a discussion changes elsewhere, a document becomes unavailable, or the protected login changes while a tree, result or history panel remains open
- **THEN** bounded automatic revalidation updates visible panels, removes unavailable data and preserves access to other eligible documents if the login remains valid
- **AND** returning via focus or browser history and activating a result require a current authorized view rather than trusting a saved list

### Requirement: Search and combine open work across reviews

Browser, TUI, CLI and MCP SHALL offer literal search across source, visible quotes and current messages and a combined inbox. Reuse single-review match and mention rules. Identify rows by document ID, path and revision with byte range or discussion identity. Order by path, then source byte order before discussion creation order. Bound matching during enumeration and expose further pages. Never persist an index or change review state by querying.

#### Scenario: Disambiguate matching words and discussions

- **GIVEN** two `notes.md` reviews with the same thread ID, repeated words after multibyte text and replies from different people
- **WHEN** a reviewer searches for a case-insensitive literal phrase
- **THEN** source hits identify distinct half-open UTF-8 byte ranges and thread hits identify the matching discussion and applicable message within the correct review
- **AND** superseded or withdrawn bodies, hidden discussions and retained history cannot supply matches or snippets

#### Scenario: Avoid oversized references in an aggregate

- **WHEN** several visible messages in one discussion match and the first matching message's opaque ID makes its link exceed 4,096 bytes
- **THEN** the single discussion row identifies the thread instead of returning a truncated or different message ID
- **AND** if even the thread reference is too long, the result omits that row and indicates `partial: true` rather than claiming complete results
- **AND** direct link creation and navigation never substitute a different target

#### Scenario: Narrow and page results

- **WHEN** a caller adds author, assignee or open/resolved filters to a search
- **THEN** supplied filters intersect on discussions and exclude standalone source hits; an empty query lists matching discussions without source hits
- **AND** a query with more than 200 matching rows on unchanged data indicates more results and advancing by the returned page size yields the next ordered rows without repetition

#### Scenario: Combine reasons without confusing identities

- **GIVEN** Sam is assigned one open thread, mentioned twice in it and asked a current unanswered question in another review
- **WHEN** Sam opens the workspace inbox
- **THEN** each open discussion appears once by document and thread, identifying its assignment, mention or outstanding request reasons
- **AND** resolving, hiding, answering, changing placement or source, withdrawing a mention or unassigning removes only inapplicable work; answered or stale requests alone do not qualify
- **AND** the single-review inbox still selects only assignment or mention, and protected users and agents cannot change their routing identity

#### Scenario: Keep newly addressed work queryable

- **WHEN** the effective actor after attribution, a new assignee or a review request recipient exceeds 4,096 UTF-8 bytes
- **THEN** the workspace write fails without changing the review or truncating the identity
- **AND** a protected client's display preference cannot substitute for the authenticated actor

### Requirement: Follow exact cross-document references

All four clients SHALL create and resolve portable document, thread, message and passage fragments within the chosen workspace. Require an exact document ID, visible target IDs or a current revision and nonempty half-open UTF-8 byte range. Recheck current permission and identity before showing destination details or navigating. Never guess by path, proximity or matching quote. Keep content passive: no automatic navigation, remote fetch, script or command from a reference.

#### Scenario: Share a reference through a discussion

- **WHEN** a reviewer copies a target in the design review, posts its fragment in the plan discussion and a second reviewer deliberately follows it from there in the browser or terminal
- **THEN** the second reviewer reaches exactly the authorized document and target, including the intended copy of repeated text or the intended message after an edit
- **AND** a selectable fragment is available without clipboard integration, containing no credentials, file path or passage text

#### Scenario: Keep a move separate from a replacement

- **WHEN** the owner moves the source, moves its adjacent review if applicable, updates the path with the original ID and reopens the workspace
- **THEN** a reference follows the same authorized review and a thread remains reachable even if resolved, unmarked or detached
- **AND** a missing, excluded, denied or replaced document, deleted thread, withdrawn message or mismatched parent yields unavailable without selecting a neighbor, disclosing restricted details or opening an external location

#### Scenario: Decline uncertain coordinates

- **WHEN** a link has a stale revision even with unchanged words, a split UTF-8 character, an empty or invalid range, an ambiguous parameter or an unsupported scheme
- **THEN** it cannot select text, post a message or cause navigation to a guessed occurrence
- **AND** an exact source range without a reversible rendered mapping is identified in source or reported as not displayable, never rounded to a nearby highlight

### Requirement: Keep navigation personal and isolate document switches

Browser and terminal SHALL support keyboard navigation, adding, following and removing bookmarks for discussions and exact passages, and revisiting recently opened documents. Bound these collections by workspace and reviewer, storing references only outside review data. Protected state SHALL remain volatile and be cleared on session loss. Never transfer a selection, draft, response, event, confirmation or write to a new binding. Do not expose personal state in CLI, MCP, exports or shared files.

#### Scenario: Return to work privately

- **WHEN** a reviewer bookmarks a passage and a thread, visits a second document, returns through recent documents and removes a bookmark
- **THEN** the chosen targets remain distinct and only that reviewer's list in that workspace changes
- **AND** a stale passage cannot select other text, a restricted destination cannot show its former name or snippet, and another user or replacement login inherits none of the protected state

#### Scenario: Switch while work is pending

- **GIVEN** two reviews with identical bytes, overlapping discussion IDs and an in-flight save, draft or proposal decision in the first
- **WHEN** a reviewer switches to the second, goes back or receives a delayed event or response from the first
- **THEN** only the originally authorized target can receive an already sent change, no late result overwrites the new view and no confirmation or draft silently moves or submits
- **AND** returning to the original requires fresh authorization, identity and target checks without replaying a write

#### Scenario: Reach the same action on a small screen

- **WHEN** a keyboard user in the browser or terminal, or a touch user in a narrow browser, chooses a search or inbox result and replies
- **THEN** they can identify the active document, reach the matching discussion, return to the navigator and verify the reply in only that document
- **AND** hostile labels, snippets, markup and control characters cannot execute, forge interactive controls or fetch resources

### Requirement: Keep artifact targets within the selected document

Workspace browser, terminal, CLI and MCP SHALL support artifact discovery, inspection, comments and replies within each authorized document. Bind them to its ID, revision and existing operation guards. Workspace scope SHALL NOT authorize image reads, image grants or region creation. Keep saved regions inspectable as unverified in the absence of image evidence.

#### Scenario: Distinguish identical drawings across reviews

- **GIVEN** two documents with identical drawings, only one within a reader's scope
- **WHEN** the reader lists artifacts via `doc ID artifacts` or the workspace MCP `artifacts` tool and tries the other ID directly
- **THEN** only the allowed document's inventory is accessible and neither call allows commenting
- **AND** a permitted comment on that drawing cannot be sent to a different binding by switching documents

#### Scenario: Follow an existing region from the inbox

- **GIVEN** an assigned region discussion created outside the workspace and an image stored beside the Markdown
- **WHEN** a commenter opens the result and replies
- **THEN** the document, original rectangle and uncertainty are visible, no image is read and the reply stays on that thread

### Requirement: Keep local revisions outside workspace selection

Workspace clients SHALL NOT expose private source history or authorize Markdown editor saves, checkpointing or restores. Picking a workspace document, switching storage or moving a review grants no access to revision storage. Single-file editing requires the initialized adjacent review and SHALL NOT discover a project store or create a competing review.

#### Scenario: Use a project-store review

- **WHEN** the owner moves a review to project storage and attempts `doct edit PATH` or `doct checkpoint PATH`
- **THEN** neither command edits the source, adopts project storage or starts an adjacent review
- **AND** the initialized workspace review still works and workspace search does not return text found only in private checkpoints

#### Scenario: Refresh an adjacent document

- **WHEN** the owner restores one adjacent document during workspace review
- **THEN** its next authorized snapshot sees the restored revision and current discussion, without exposing other versions or changing the selected document in another client

### Requirement: Limit presence to the active live document

Workspace browser and terminal clients SHALL offer presence only within a selected, authorized live document. Never disclose names, counts or participation through the tree, search, inbox, links or inaccessible documents. On switching away, leave the old document's presence, clear its list and ignore late results. Neither opening nor returning to a document joins it.

#### Scenario: Switch between matching documents

- **GIVEN** A and B with identical source and different joined participants
- **WHEN** a reviewer joined to A follows a link to B while A's list is in flight
- **THEN** A's reply cannot populate B, A stops renewing and the reviewer must join B explicitly to see only B's participants
- **AND** returning through recent documents does not rejoin A

#### Scenario: Lose one binding

- **WHEN** a joined document becomes inaccessible or its review ID no longer matches the workspace
- **THEN** its list disappears and access to presence fails without revealing a replacement or affecting other authorized documents
- **AND** a request outside the caller's document grants reveals no more about participants than a nonexistent document would

### Requirement: Inspect the exact target of an ordinary browser workspace result

The browser workspace tree, search, and inbox SHALL lead with path and readable context. Keyboard-accessible inspection SHALL expose the authorized row's exact path, document ID, revision, and applicable thread ID, message ID, or zero-based, end-exclusive UTF-8 byte range. Displayed paths and IDs SHALL be reversible. Inspection SHALL NOT open or change the target, update a link or bookmark, or request additional evidence.

#### Scenario: Distinguish repeated source and discussion matches

- **GIVEN** two documents with the same filename and repeated matching text after a multibyte character
- **WHEN** a reviewer searches the workspace
- **THEN** each result leads with the relative path, target kind and available snippet without showing raw IDs, revision or offsets
- **AND** the reviewer can use the keyboard to open and close target details without changing the URL, then activate the original result to reach the exact occurrence or discussion
- **AND** paths or IDs that look alike can be distinguished in the exact details

#### Scenario: Inspect only current authorized evidence

- **GIVEN** a protected reviewer who can see only some workspace documents
- **WHEN** the reviewer opens target details on a visible document or result, or the workspace revalidates the row
- **THEN** the details show only the evidence already returned for that authorized row and are removed when that row is no longer authorized
- **AND** existing links, bookmarks and machine-readable results are unchanged
