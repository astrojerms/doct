# sharing Specification

## Purpose

Let reviewers send an editable document with selected assets or a standalone reading copy. Include current discussion only by explicit choice, without retained recovery payloads. Combine compatible sidecar histories in Git without editing the source, discarding conflicting decisions or reviving withdrawn or purged content.

## Requirements

### Requirement: Pack one document with explicit local assets

`doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]` SHALL create a ZIP with v1 `manifest.json` describing `document` (basename), `assets` (relative paths) and `discussions` (boolean). Preserve UTF-8 document and asset bytes under `files/` without following source links. Resolve assets relative to the document directory. Only `--with-discussions` SHALL include a validated editable sharing copy of `PATH.doct.json`.

#### Scenario: Send a clean document

- **GIVEN** a reviewed `notes/plan.md` referencing `img/map.png`, another file and a remote resource
- **WHEN** the author runs `doct pack notes/plan.md -o plan.doct --asset img/map.png`
- **THEN** the inventory contains `plan.md` and `img/map.png` only, with `discussions` false
- **AND** the archive contains neither sidecar data nor other dependencies and packing makes no network request

#### Scenario: Include a review explicitly

- **GIVEN** a review with resolved and detached threads, replies, assignments and suggestions
- **WHEN** the author packs the document with `--with-discussions` and unpacks it
- **THEN** the restored sidecar retains the review ID, thread IDs, anchors, visible discussion and proposal decisions
- **AND** a missing, invalid or unsupported review or interrupted acceptance prevents packing with that option

#### Scenario: Reject unsafe inputs

- **WHEN** a caller requests a URL, an absolute or traversing asset path, a symlink, a special file, the review or its recovery journal as an asset, or two colliding names
- **THEN** packing fails without publishing an archive or changing the inputs

#### Scenario: Send an editable copy without recovery

- **GIVEN** distinctive text in a superseded edit, a withdrawn message, a deleted thread and an already purged history
- **WHEN** a reviewer packs with discussions, inspects decompressed entries and unpacks into a new directory
- **THEN** none of those payloads is present, even in hidden history, and the recipient cannot undo the sender's withdrawals or recover a deleted thread
- **AND** visible bodies, withdrawn slots, deliberate mark suppression and stable identities survive, new replies are possible and the sender's recoverable actions remain available locally
- **AND** the copy keeps merge evidence but no prior undo capability, preferences or credentials

### Requirement: Unpack a closed and bounded inventory

`doct unpack FILE.doct -o NEW_DIRECTORY` SHALL restore the document, optional review and assets to a new directory. Require a supported manifest and exactly the declared regular files at unique portable relative paths. Bound entry counts and expanded bytes. Pack and unpack SHALL stage output, reject existing targets, reserved review or journal names and input aliases, and print the output path on success. Errors SHALL leave no partial output.

#### Scenario: Restore relative links

- **GIVEN** a packed Markdown file with CRLF endings and a nested binary asset
- **WHEN** a recipient runs `doct unpack plan.doct -o copy`
- **THEN** `copy/plan.md` and `copy/img/map.png` have their original bytes and no link rewriting is needed
- **AND** a package without discussions creates no sidecar

#### Scenario: Refuse an untrusted archive

- **WHEN** the ZIP has an unsupported manifest version, a missing or extra entry, duplicate entries, a file/directory collision, an escaping path, a link, an invalid review, corrupt data or excessive expanded size
- **THEN** unpacking fails with a diagnostic, creates no destination and writes no file outside the staging area

#### Scenario: Protect existing work

- **WHEN** a pack or unpack target already exists, even as an empty directory or symlink
- **THEN** the command exits unsuccessfully and the target and inputs are unchanged

### Requirement: Export an offline reading copy

`doct export PATH --html -o NEW.html [--asset RELATIVE ...] [--with-discussions]` SHALL render one local document into a new standalone, read-only HTML page. The page SHALL need no server or external resources and SHALL NOT execute markup or scripts supplied by the document or discussion. Without `--with-discussions` export SHALL NOT load or embed the review. Neither mode SHALL modify the source, initialize a review or replace an existing file.

#### Scenario: Send only the reading copy

- **GIVEN** the sidecar contains a distinctive private message and a quote removed from the source
- **WHEN** the author exports without `--with-discussions`
- **THEN** neither string nor any review metadata is present in the exported file
- **AND** an unreadable review does not prevent a document-only export

#### Scenario: Read and navigate the discussion offline

- **GIVEN** a review with attached, ambiguous and detached threads, including a resolved thread and a proposal
- **WHEN** a recipient opens the opt-in export offline on a narrow screen
- **THEN** they can filter by status or placement, visit threads and read quotes, authors, full messages, assignments and proposals with decisions
- **AND** they can jump to headings and navigate between a highlighted passage and its thread with the keyboard or pointer without a server
- **AND** unplaced threads remain accessible without guessed highlights

#### Scenario: Open hostile content

- **WHEN** a recipient opens an export containing untrusted HTML input, a remote resource reference and a reply containing closing tags and script text
- **THEN** no supplied code executes, no remote resource is fetched and the reply is readable as text

#### Scenario: Export before reviewing

- **WHEN** an author exports with `--with-discussions` and no sidecar exists
- **THEN** the page has no threads and the source directory gains no sidecar

#### Scenario: Send one file with illustrations

- **GIVEN** a design with a diagram, highlighted code, a table, two local illustrations and an unreadable sidecar
- **WHEN** the author runs `doct export notes/design.md --html --asset img/photo.jpeg --asset img/layout.svg -o design.html` and sends only `design.html`
- **THEN** the recipient can read the rendered design, both illustrations and diagram source offline without access to the original directory or review

### Requirement: Merge sidecar history by stable identity

`doct merge BASE OURS THEIRS` SHALL accept three valid regular sidecars with one document ID. Combine thread, message and suggestion additions once by ID in deterministic history order. Merge compatible status, assignee, whole anchor and pending decisions independently against the base. Require coherent per-target evidence extending the base for managed changes. Validate and atomically replace only `OURS` on success. Never edit source, apply proposals or configure Git.

#### Scenario: Preserve concurrent contributions

- **GIVEN** two branches of one initialized review each add a thread and a reply to the same existing thread
- **WHEN** Git invokes the configured driver on the three sidecars
- **THEN** the merged review includes each contribution once, preserving the original discussion and each branch's reply order
- **AND** the same inputs produce the same ordering

#### Scenario: Combine compatible decisions

- **GIVEN** one branch reattaches a thread and changes its assignment, while the other resolves it and decides a pending suggestion
- **WHEN** the driver merges the review
- **THEN** the result has the new explicit anchor, assignee, status and decision, with the original quote and the suggestion's own target unchanged

#### Scenario: Do not invent a resolution

- **WHEN** the branches choose different assignees or anchors for one thread, give one suggestion opposite decisions or add different content under one ID
- **THEN** the command reports a conflict and exits nonzero without modifying any input or inserting conflict markers

#### Scenario: Reject unsafe history or files

- **WHEN** an input is corrupt, has duplicate IDs, belongs to a different review, drops required evidence, directly rewrites a message or final decision without a valid transition, or the output aliases another input
- **THEN** the command exits nonzero and leaves all three inputs unchanged

#### Scenario: Merge independently by message ID

- **GIVEN** a v1 base with several messages, one branch withdrawing the opener and correcting a reply and the other adding a reply and correcting a different message
- **WHEN** Git invokes the driver in either branch order
- **THEN** both corrections, the withdrawal and the new reply survive once with stable IDs and deterministic order
- **AND** an unchanged old copy cannot restore a body, removed mark or deleted discussion

#### Scenario: Reject competing intentions

- **WHEN** branches edit the same message differently, edit versus withdraw it, delete a thread versus reply or otherwise change that thread, or remove a highlight versus reattach it
- **THEN** the driver conflicts in either direction without choosing by timestamp or writing a partial result
- **AND** a rewritten base transition, missing record, incompatible history or invalid downgrade also fails even if both sides repeat the change

#### Scenario: Refuse resurrection after redaction

- **GIVEN** one branch purged retained content or stripped it for sharing and another carries a compatible pre-deletion v1 review, pre-purge recovery payloads or a competing stale undo
- **WHEN** the driver reconciles each pair with its common base in either direction
- **THEN** compatible merges preserve the redaction and independent replies without reimporting content even into hidden history
- **AND** divergent restores or unprovable ancestry conflict without replacing inputs

### Requirement: Export only current, readable discussion

An opt-in standalone HTML export SHALL show current messages as passive Markdown with edit attribution and time, withdrawn slots and visible threads only. Keep deliberately unmarked threads accessible without painting their highlights. Exclude private history, deleted threads, ownership proofs, recovery controls, credentials, preferences, read state and drafts everywhere including embedded data. Treat edited text as untrusted.

#### Scenario: Inspect the entire reading copy

- **GIVEN** distinctive private text only in withdrawn, superseded, hidden and purged content, and markup in a current edit
- **WHEN** a reviewer exports with discussions and inspects the HTML and offline view
- **THEN** no private string occurs anywhere, the current edit shows passive formatting with its edit metadata and a suppressed mark does not return
- **AND** separately visible source, quotes, proposals and surviving replies remain readable

#### Scenario: Read a formatted reply offline

- **WHEN** the exported reply contains emphasis, code, supplied HTML, links and remote images
- **THEN** the reader sees emphasis and code and literal HTML text without executable markup, active message links or image requests

### Requirement: Preserve review requests without manufacturing decisions

Git merge SHALL preserve valid request and response annotations by message identity, retain the required review version and reject conflicting outcomes or rewrites of immutable evidence. Sharing with discussion SHALL retain current review relationships without reintroducing stripped recovery data or granting access to the original session.

#### Scenario: Extend an older review on two branches

- **GIVEN** an older common review, one branch adding a request and its response and another adding an ordinary reply
- **WHEN** the driver reconciles the branches in either order
- **THEN** the valid version 3 result preserves the original document ID, the request before its response, the outcome and the independent reply exactly once
- **AND** merging a shared response present on both branches does not duplicate it

#### Scenario: Refuse competing answers

- **GIVEN** a base request and two branches each adding a different response to it, even if both report completion
- **WHEN** either side is chosen as the merge destination
- **THEN** the driver reports a conflict without replacing any input or selecting a winner by timestamp
- **AND** rewriting the recipient, reviewed revision, request reference or outcome of an existing message also fails, even if both branches agree on the rewrite

#### Scenario: Share only current evidence

- **GIVEN** a review with a visible request and answer, superseded text, withdrawn messages and a hidden thread
- **WHEN** a reviewer packs it with discussions and another unpacks and inspects it
- **THEN** visible identities, revision and outcome survive, but no retained body, undo payload, access credential or private notification history travels with it
- **AND** the recipient cannot append a second answer to an already answered request or revive stripped text by merging an otherwise compatible earlier copy

#### Scenario: Recognize evidence in a reading copy

- **WHEN** a reviewer exports a standalone HTML copy with discussions including a request, agent answer and proposed replacement
- **THEN** the visible question, outcome and agent attribution remain distinguishable in passive content without live actions, private history or credentials
- **AND** exporting without discussions omits that data

### Requirement: Grant local images for one reading session or export

For Markdown or HTML, `serve`, in-place `present` and `resume`, and `export --html` SHALL accept repeated `--asset RELATIVE` grants for PNG, JPEG, and passive SVG. Resolve only granted portable regular files beneath the document directory without following links. Check all grants before announcing readiness or publishing. Bound file count, total bytes, decoded dimensions, vector complexity, and repeated output. HTML previews SHALL embed validated images, not author URLs.

#### Scenario: Keep an HTML reading copy self-contained

- **GIVEN** a report with captioned images and one explicitly granted passive local image
- **WHEN** the author exports the report with that grant and opens only the export offline
- **THEN** the granted image and captions are visible without network or filesystem requests from the preview
- **AND** an ungranted reference retains only its description and caption

#### Scenario: Take an editable design to another workspace

- **GIVEN** a v1 `.doct` archive packed with `--asset img/plan.png --asset img/site.jpg --asset img/wire.svg` but not the referenced `private.png`
- **WHEN** a recipient unpacks it on another machine and serves the restored Markdown offline
- **THEN** all three selected files retain their original paths and bytes, `private.png` is absent and the inventory grants no display permission
- **AND** repeating those three options on `serve` displays the plan, photo and wireframe without the sender's files or any network dependency

#### Scenario: Reject an unsafe grant as a whole

- **WHEN** one grant is missing, unreadable, nonportable, colliding, absolute, traversing, a URL, a special file, reached through a symlink, hard-linked or an alias of source, review, journal, private storage or session credentials
- **THEN** the command fails without sharing even valid images or disclosing asset paths, contents or credentials in diagnostics

#### Scenario: Check content before trusting a file name

- **WHEN** a grant includes a malformed or unsupported image, an oversized raster, excessive vector detail or too many files or bytes in total
- **THEN** the command fails before sharing anything, even if the name has a supported suffix and the document never references that file

#### Scenario: Admit only passive wireframes

- **WHEN** an SVG grant contains scripts, event handlers, animation, stylesheets, foreign content, external entities or resource loads
- **THEN** the command rejects the grant without executing content, reading dependencies or making a request
- **AND** an ordinary wireframe with shapes, lines and text displays as an isolated image, never as supplied page markup

### Requirement: Keep image references separate from permission

Live and exported views SHALL display only granted images referenced as images in the current Markdown document. References SHALL NOT cause file access or network requests. For missing, ungranted, unsafe or over-budget images, show readable alternative text or an unavailable-image indication, not a destination substituted for a description. Keep supplied HTML and discussion content outside this permission.

#### Scenario: Read an untrusted design without probing destinations

- **WHEN** Markdown names an ungranted neighbor, a nonexistent image, a traversal, an absolute path, a remote or protocol-relative URL and a `data:` image
- **THEN** their descriptions remain readable without opening a file or contacting a destination, even if the neighbor exists or a granted file has the same basename
- **AND** a missing description still leaves a visible fallback without revealing whether a file exists

#### Scenario: Omit unused grants even with discussions

- **GIVEN** granted images named only in an ordinary link, raw HTML, fenced example, proposal or reply
- **WHEN** a reader inspects a live snapshot or the entire HTML export with discussions
- **THEN** none of those image payloads or a separate inventory of the grants is present

#### Scenario: Repeat a large image beyond the rendering limit

- **WHEN** a document repeats a permitted image enough times to exceed the output budget if copied for every use
- **THEN** the reading copy stays bounded, each reference has an image or description and text following the references remains readable

### Requirement: Share artifact discussions without transferring authority

Opt-in discussion copies SHALL retain visible artifact identities, original source evidence and current uncertainty without disclosing hidden targets or private histories. Keep the v1 archive inventory and existing image grants independent of discussion. Neither a stored target nor sharing an asset SHALL authorize a read of a referenced file.

#### Scenario: Reopen an editable design without the sender's files

- **GIVEN** discussions on a table, diagram elements and a submitted image region with a reply
- **WHEN** the sender packs with `--with-discussions --asset img/plan.png` and another reviewer unpacks and serves the design
- **THEN** the v5 review retains the original targets, IDs, replies and delivery evidence, but the region remains unverified without an explicit viewing grant
- **AND** granting the unpacked bytes verifies the same region and the recipient can reply in the existing thread
- **AND** omitting the asset from the package never copies the image via the target

#### Scenario: Strip deleted selections in a sharing copy

- **GIVEN** a hidden submitted thread whose distinctive element identity and quote are no longer in the document
- **WHEN** a reviewer packs with discussions and examines all entries after decompression
- **THEN** neither the selection nor its recovery payload survives, even in delivery history; non-content binding evidence remains and the original local recovery is untouched
- **AND** omitting discussions excludes all sidecar evidence; an invalid v5 sidecar cannot be packed with discussions or unpacked into a new directory

#### Scenario: Follow a target in a standalone reading copy

- **WHEN** a reviewer exports with discussions after a diagram rearrangement, with an explicitly granted matching image and a second unverified region
- **THEN** offline readers can distinguish the selected element and verified region, follow their active marks and read the original context of the unplaced region without a guessed mark
- **AND** suppressed marks stay absent, hidden target data is absent even from embedded data and exporting without discussions includes no selections

### Requirement: Merge artifact identities intact

Merge SHALL preserve v5 when required and compare immutable artifact selections by value, including their original anchors. Retain compatible discussion changes and delivery evidence without resolving against current files. Reject changes to a base target, loss of binding evidence or conflicting selections under one ID, even when the same bytes were quoted.

#### Scenario: Combine independent work across versions

- **GIVEN** a v4 base, one branch submitting two different regions of the same image and another replying to an existing text thread
- **WHEN** the driver merges in either direction
- **THEN** the v5 result preserves both distinct selections, their submission order and the reply exactly once without needing the image
- **AND** subsequent independent replies to one shared artifact thread merge without duplicating it or altering its selection

#### Scenario: Refuse to rewrite an artifact discussion

- **WHEN** an input changes an existing element key, rectangle or image digest, converts between artifact and text or changes a submitted target binding
- **THEN** merge conflicts without replacing any input, even when both branches repeat the rewrite
- **AND** merging compatible stripped or purged history with an older copy cannot reintroduce a removed selection or recovery payload

### Requirement: Capture only explicitly granted image evidence

Local revision operations using current images SHALL accept repeated `--asset RELATIVE` under the same portable path, passive content, validation and resource limits as local reading copies. Retain only explicitly granted images referenced by the checkpoint's Markdown. Verify historical image identity and bytes before display. Never use a reference, saved selection or checkpoint as permission to open a file.

#### Scenario: Distinguish missing evidence from an unchanged image

- **GIVEN** a Markdown image checkpointed first without a grant and then with its exact file granted
- **WHEN** a reviewer replaces the image, checkpoints again with a fresh grant and compares the three versions offline
- **THEN** the first image remains unavailable and the other two show their own captured bytes even after the external file is removed
- **AND** no comparison fetches a missing image or grants it to another session

#### Scenario: Validate all grants and retain only what was used

- **WHEN** a valid grant is named only by a link, raw HTML, fenced example or discussion
- **THEN** the checkpoint contains neither the granted bytes nor a list of unused grants
- **AND** adding an unsafe, missing, aliased, linked, active or over-limit grant fails the operation without changing source or history or disclosing the grant in diagnostics

### Requirement: Keep source history out of shared reviews

Packing, unpacking, exporting a reading copy and merging sidecars SHALL neither include nor import or alter private revision history. Discussion sharing does not opt into sharing saved Markdown or images. A standalone comparison SHALL contain only the selected comparison, not other revisions, private review data, credentials or local storage details.

#### Scenario: Share the current review independently

- **GIVEN** private checkpoints with removed prose and a previously granted image no longer in the document
- **WHEN** the owner packs or exports the current document with discussions, or merges independent replies
- **THEN** neither old prose unique to the checkpoint nor the saved image appears in the shared result
- **AND** the recipient gets no checkpoint history and the owner's history is unchanged

#### Scenario: Choose just two versions

- **WHEN** the owner makes an HTML comparison from two checkpoints out of three
- **THEN** text and images unique to the third are absent even from embedded data

### Requirement: Take only an authorized working copy

Checkout and reconnect SHALL exchange only the selected Markdown and current shareable review with the evidence needed to reconcile it. Keep private recovery, source history, assets, credentials, drafts and personal state out of the exchange. Keep checkout evidence private and separate from ordinary sharing. Explain the trust required for plaintext copies, including earlier visible content that later withdrawal, purge or revocation cannot recall.

#### Scenario: Leave private data behind

- **GIVEN** a review with edited messages, withdrawals, a hidden thread, protected contributions, a private draft and illustrated checkpoints
- **WHEN** the owner inspects a new checkout including its private starting state
- **THEN** the visible review retains stable identities, attribution and current bodies but no superseded or hidden payloads, undo access to the originals, drafts, credentials, saved versions or image files
- **AND** the hub still has its own undo choices and the reviewer knows to protect the entire working directory

#### Scenario: Keep sync separate from ordinary sharing

- **WHEN** the reviewer packs a checkout with discussions or exports a reading copy
- **THEN** neither output includes the hub binding, comparison base, deferred choice or pending recovery data
- **AND** an unpacked review is not a checkout and a matching document ID alone cannot authorize reconnect

#### Scenario: Keep file trust distinct from session roles

- **WHEN** a reviewer offers a session URL, a remote review file or an account credential instead of the original local hub and trusted checkout
- **THEN** sync refuses without contacting the session, granting file access or submitting any work
- **AND** neither matching a protected display name offline nor synchronizing a local reply grants authenticated ownership, agent status or online editing rights

### Requirement: Respect current moderation on reconnect

Sync SHALL respect current hub visibility and purge evidence before showing alternatives or publishing. Never restore withdrawn, hidden or purged material from an older copy, even into undo history. Keep unrelated hub recovery intact. A checkout is not authority to undo moderation, purge the hub or decide proposals. Block unsafe or unprovable changes with guidance that does not reveal removed content.

#### Scenario: Bring back a stale discussion

- **GIVEN** an offline reviewer replies while the hub corrects one message and withdraws another in the same open thread
- **WHEN** the reviewer reconnects twice
- **THEN** the current correction, empty withdrawn slot and independent reply survive together exactly once
- **AND** neither preview nor refreshed checkout offers the earlier bodies, and only the hub retains its local undo choices

#### Scenario: Leave a forgotten thread forgotten

- **GIVEN** a thread visible at checkout was later hidden and purged with all its replies on the hub
- **WHEN** the reviewer synchronizes independent work elsewhere in that review
- **THEN** neither refreshed review nor the new common state contains the removed discussion or its recovery payloads
- **AND** ordinary inspection, retry and undo cannot restore it from the stale checkout

#### Scenario: Do not offer a removed target as a choice

- **WHEN** a reviewer returns with a reply to a now hidden thread, a stale undo after purge or an offline moderation or proposal decision
- **THEN** sync refuses unsafe publication without displaying removed alternatives or changing either pair
- **AND** the reviewer can identify the blocked operation and learn how to keep the old copy private and carry permitted work to a fresh checkout without editing review metadata

#### Scenario: Purge after a preview

- **WHEN** a moderator purges retained text on the hub after preview but before the reviewer applies the plan
- **THEN** the stale plan cannot restore the text or expose it in an error, renewed preview or conflict choice
- **AND** later compatible synchronization cannot return it even as hidden undo data

### Requirement: Share contributions without sharing attendance

Editable archives, standalone reading copies, comparisons and merged or synchronized reviews SHALL carry no live participant lists, attendance history or means to resume presence. Preserve attribution of included contributions independently of whether their authors joined or left.

#### Scenario: Share while a reader is present

- **GIVEN** a joined reader with a distinctive name who has never contributed and an absent author of a visible reply
- **WHEN** the owner packs and exports with discussions and another reviewer opens the copies offline
- **THEN** the reply retains its author and the reader's name is absent even from embedded data and decompressed archive entries
- **AND** serving the unpacked review does not reconnect anyone to the original listener

### Requirement: Share a discussion reference without sharing the review

The copyable GitHub reference SHALL contain only a version and digests identifying the document, current source revision and chosen thread with its selection. No raw identifiers, paths, URLs, content, authors, other threads, guards, credentials, drafts, recovery or personal state. Explain that digests can link copies and confirm guesses, not conceal predictable data. Posting grants no access and removing local data cannot recall a posted reference.

#### Scenario: Inspect everything intended for the PR

- **GIVEN** a review with sensitive labels and opaque IDs, a private draft, hidden history and a selected region naming a local image
- **WHEN** a reviewer generates a reference to that region thread
- **THEN** the entire shareable result is one `doct:v1:` line with three lowercase 64-digit hexadecimal digests and none of the underlying fields in plaintext or reversible encoding
- **AND** changing an unrelated thread, author preference or draft does not change that line

#### Scenario: Separate access from identification

- **WHEN** someone who can read the PR but lacks the review tries to follow the posted reference
- **THEN** the reference supplies no way to download the pair, join a session, obtain a token or write a reply
- **AND** a teammate with an independently obtained matching review needs neither the sender's credentials nor a GitHub login to follow the copied reference offline

### Requirement: Carry address evidence and applied results without verifying them

Git merge SHALL preserve address messages by message identity as immutable typed evidence. Treat each suggestion's `status` and `applied_revision` as one decision, separate from its immutable proposal. Retain v7 when either input requires it and never downgrade a result that adds new evidence. Sharing with discussions and reading copies SHALL keep visible address and decision evidence as passive, unverified claims. Never include guards, private review passes or other revisions.

#### Scenario: Merge independent reports and decisions

- **GIVEN** a v6 base with a pending suggestion, one branch adding an address linked to it and another accepting it with its applied revision
- **WHEN** the driver merges in either order
- **THEN** the v7 result contains the address once and the acceptance with its applied revision, the proposal's own target unchanged and no source edit
- **AND** the same inputs produce the same ordering

#### Scenario: Refuse to rewrite or upgrade a decision

- **WHEN** branches decide one suggestion differently, record different applied revisions, add an applied revision to a base acceptance that lacked one, or rewrite an existing address's target, digest, revision or link, even identically on both sides
- **THEN** the driver conflicts without replacing any input or choosing by timestamp
- **AND** a pre-v7 copy that lacks the address or applied revision cannot remove them, and a stripped or purged copy cannot reintroduce removed bodies

#### Scenario: Share and read a report as a report

- **WHEN** a reviewer packs with discussions or exports a reading copy of a review with a current address, a stale address and a legacy acceptance
- **THEN** the recipient sees the visible addresses, their targets' messages and decisions labeled as reported addressed, stale, applied at a revision or accepted with result unknown, without live actions
- **AND** neither the package nor the HTML contains guards, withdrawn or hidden bodies, pass records, comparison history or credentials, the HTML omits feedback digests, and exporting or packing without discussions omits all of it
