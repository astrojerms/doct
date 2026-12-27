## ADDED Requirements

### Requirement: Present one passive HTML file without rewriting it

`doct present FILE` SHALL accept a local UTF-8 `.html` or `.htm` file (case-insensitive) with the same limits and lifecycle as Markdown. Keep exact bytes, revision and the in-place path spelling. Managed HTML uses `review.html` with its adjacent sidecar. Stdin and the demo stay Markdown. Keep the existing registry, sidecar and wire formats.

#### Scenario: Present existing HTML in place

- **GIVEN** a regular `report.HTM` file in a trusted directory, with non-ASCII text and no final newline
- **WHEN** the host runs `doct present report.HTM --wait --json`
- **THEN** the first line is the existing `review.ready` record, with the original absolute path, an adjacent sidecar binding, the revision of the exact bytes, and usable browser and terminal destinations
- **AND** launching again keeps the existing source, document ID and discussion, with a new presentation ID

#### Scenario: Keep a scratch copy separate

- **GIVEN** an HTML file with an existing discussion
- **WHEN** the host presents it with `--temporary` and later resumes the same review ID
- **THEN** the managed `review.html` retains the exact source bytes and its own review and discussion, not the supplied file's discussion
- **AND** explicit cleanup of the inactive archived copy removes only that verified managed pair and registration, without modifying the original pair

### Requirement: Review passive HTML with exact passage feedback

HTML presentations SHALL use the passive preview and expose exact source to authorized live readers. Do not run authored code or widgets, apply authored CSS, load authored resources, admit structured HTML targets, or permit HTTP source writes. Retain private queue, explicit send, discussion and finish in both review clients. CLI and bound MCP SHALL preserve the exact range, quote, revision and thread ID without inferring Markdown sections or guessing ambiguous placement.

#### Scenario: Discuss the second occurrence across inline formatting

- **GIVEN** two rendered occurrences of the same passage in an HTML report, the second with inline markup, and a preceding multibyte character
- **WHEN** a browser reviewer selects the second passage across the markup and queues a comment
- **THEN** the terminal, CLI, and bound MCP do not see the comment until the reviewer explicitly sends it
- **AND** the waiting host and later feedback reads identify the same submission, exact original HTML quote including the intervening markup, UTF-8 byte range of the second occurrence, reviewed revision, and thread ID, without treating HTML source as Markdown headings
- **AND** a guarded bound MCP reply to that thread appears in both review clients without changing the source or generating another delivery

#### Scenario: Inspect an uncertain passage after a source edit

- **GIVEN** submitted HTML feedback on an exact passage
- **WHEN** an edit leaves the selected source absent or its placement ambiguous
- **THEN** feedback keeps the original quote, range, revision, and thread ID with stale evidence, and current thread inspection reports uncertain placement instead of selecting another occurrence

#### Scenario: Open a passive report without borrowing resources

- **GIVEN** HTML containing passive text, source-only material, authored styling, and references to other resources
- **WHEN** a reviewer views the report
- **THEN** the preview shows passive content without applying authored styles or requesting those resources, and the unmodified HTML is available as source without exposing neighboring files or local binding paths

## MODIFIED Requirements

### Requirement: Promote a temporary review as a complete pair

`doct promote REVIEW_ID NEW_DIR [--json]` SHALL move an inactive temporary presentation to persistent storage by publishing a complete new directory without replacing any destination. Keep the source format: `review.md` and `review.md.doct.json` for Markdown, or `review.html` and `review.html.doct.json` for HTML. Preserve the exact current bytes of both files together, coordinating with local writers. Rebind the same session only to a successfully published pair.

#### Scenario: Keep the answer and its history

- **GIVEN** a temporary review with submitted comments, replies, a suggestion decision, withdrawn and purged content and unsent client drafts
- **WHEN** the owner stops it, promotes it to a new directory and resumes it by ID
- **THEN** promotion reports the saved location and identity; `--json` returns the updated session record with `temporary: false` and the saved source `path`
- **AND** the registry now reports the persistent destination and the same presentation and document IDs; ordinary file review opens the saved source and sidecar
- **AND** the exact source, reviewed passages, submission, thread and message IDs, replies, decisions and finish state survive; recovery data stays private, purged content stays purged and no personal drafts are published

#### Scenario: Preserve HTML through promotion

- **GIVEN** a temporary presentation copied from `.htm` with committed feedback
- **WHEN** the owner stops it, promotes it to a new directory, and resumes the same review ID
- **THEN** ordinary HTML review opens `NEW_DIR/review.html` with the exact previous source and sidecar bytes, and feedback retains its history and thread IDs
- **AND** the original pair is untouched and the promoted pair is ineligible for temporary cleanup

#### Scenario: Refuse a conflicting destination

- **WHEN** the session is already persistent, a destination component is an unsafe link or the final name exists even as an empty directory or appears during publication
- **THEN** promotion fails without merging into or replacing the destination or changing the original session

#### Scenario: Recover from interrupted promotion

- **WHEN** a write fails or the process stops while preparing the pair, publishing the directory or updating the registry
- **THEN** a partial pair is never advertised or published at the requested destination and the original remains recoverable until the complete saved pair and new binding are durable
- **AND** after restart a complete review remains recoverable under the same ID; retries cannot overwrite files left at the destination or silently discard committed history

### Requirement: Renew image grants on each presentation launch

`present` and `resume` SHALL scope image grants to the current listener and the bound in-place Markdown file's directory. Never save grants or image payloads in the registration or review, include them in readiness output or inherit them on resume. Reject grants for managed copies and HTML. Invalid grants SHALL NOT start a listener or change the presentation's registration.

#### Scenario: Resume from another directory with a different selection

- **GIVEN** `doct present notes/plan.md --asset img/one.png --asset img/two.jpg` displayed both images before the host stopped it
- **WHEN** the host resumes that review without grants
- **THEN** only descriptions appear in place of the images
- **AND** after stopping and running `doct resume REVIEW_ID --asset img/two.jpg` elsewhere, only the current `notes/img/two.jpg` appears under the same review ID, document ID and unchanged Markdown revision

#### Scenario: Keep a failed resume inactive

- **WHEN** a host resumes an archived presentation with a missing image grant or tries to grant an image to a managed presentation
- **THEN** no ready event is printed, the archive status is unchanged and the host can still resume without grants

#### Scenario: Refuse an otherwise valid image grant for HTML

- **WHEN** a host supplies `--asset` on HTML presentation startup or resume, even for an otherwise valid relative image path
- **THEN** the command exits nonzero without printing readiness, serving the asset, or creating or changing the presentation registration

### Requirement: Keep source revisions separate from presentation delivery

An in-place presentation SHALL reflect local source saves and supported Markdown restores as ordinary source changes, retaining its identity, delivery history, finish state and listener-specific grants. No presentation, resume, promotion or feedback operation SHALL expose, transfer or create private source checkpoints or confer authority to edit or restore.

#### Scenario: Revisit a submitted design

- **GIVEN** an in-place presentation with submitted feedback and a finish
- **WHEN** the local owner saves a new revision, restores the submitted Markdown and resumes the presentation
- **THEN** the same presentation remains finished with its original deliveries, current visible discussion and placement based on the resumed source and fresh grants
- **AND** neither feedback nor readiness output includes checkpoint history or a draft

#### Scenario: Reopen a saved HTML report

- **GIVEN** an in-place HTML presentation with committed feedback
- **WHEN** the local owner saves different HTML bytes beside the same bound sidecar and resumes the presentation
- **THEN** the original presentation and document IDs, delivery history, and finish state remain, and the new revision reflects the current HTML bytes
- **AND** changing the source does not give the presentation write authority or create source history
