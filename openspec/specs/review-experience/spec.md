# review-experience Specification

## Purpose

Help people and agents find a passage or discussion in a single review. Let browser and terminal readers navigate by keyboard, personalize the view and resume unfinished work without exposing personal state or changing the document.

## Requirements

### Requirement: Search the current review without writing it

`doct search TARGET [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--json]` SHALL accept a local path or session URL and offer human and JSON results. Browser, terminal and the local MCP search tool SHALL provide equivalent search over the visible snapshot. Match literal text in source, visible quotes and current messages. Return ordered results with identity and placement. Never search private recovery history.

#### Scenario: Find repeated source text before starting a review

- **WHEN** a reader searches a Markdown file containing two copies of the same phrase after a multibyte character
- **THEN** structured results distinguish the occurrences by exact UTF-8 byte ranges on the current revision in document order
- **AND** a query with no matches returns an empty result without creating a sidecar

### Requirement: Combine discussion filters

All search clients SHALL intersect supplied filters. Author selects threads by creator or current message author, assignee by current assignment and status by open or resolved state. Thread filters exclude standalone source hits.

#### Scenario: Distinguish text matching from name matching

- **WHEN** a reviewer searches for text with different capitalization and filters by author and assignee
- **THEN** the query ignores case without normalizing Unicode or trimming literal whitespace, while names match exactly
- **AND** an author's participation and a matching message by another reviewer can satisfy the filters on the same thread

#### Scenario: Reject invalid machine filters

- **WHEN** a CLI or MCP caller supplies a blank author, invalid assignment handle or status other than `open` or `resolved`
- **THEN** the call fails without mutation rather than broadening the search
- **AND** omitting all filters or supplying only an empty query returns visible threads without source hits

#### Scenario: Find an assigned question by a reply

- **GIVEN** open and resolved threads with similar quotes, different assignments and a reply from Jo
- **WHEN** a reviewer combines a phrase in Jo's reply, author Jo, the matching assignee and open status
- **THEN** only threads satisfying all filters appear with stable thread and matching message identities, not unrelated source occurrences
- **AND** filtering by assignment and status alone works without entering a phrase

#### Scenario: Exclude superseded discussion

- **WHEN** another client edits one message, withdraws a second and deletes a third thread
- **THEN** a fresh search can find the current edit but not the old body, withdrawn body or deleted discussion even when recovery data remains

#### Scenario: Search under existing authority

- **WHEN** a protected viewer searches by URL with valid credentials and a local reader role searches and requests the outline through MCP
- **THEN** each can read results for its authorized document without changing it, including on version 1 and version 2 reviews
- **AND** an invalid protected credential yields no review data, MCP cannot switch files and neither interface exposes a person's unread state, settings or drafts

### Requirement: Navigate matches, headings and unread discussions

Browser and terminal SHALL provide keyboard navigation between search matches, an outline of Markdown headings and a next-unread action, with unread combinable with discussion filters. Track visits independently by client profile and review. Acknowledge only deliberately visited discussion content, not initial rendering or background refresh. Keep active discussion identity through changes and never infer placement by matching a quote alone.

#### Scenario: Reach the second matching heading

- **WHEN** a keyboard reviewer chooses the second of two identically named Markdown headings and steps through search hits
- **THEN** navigation reaches the chosen section and distinguishes repeated matches without changing the file or the review

#### Scenario: Return to a conversation

- **GIVEN** two independent client profiles viewing the same open discussion
- **WHEN** one visits it and reopens the same review with the same profile
- **THEN** that profile can skip the read discussion while the other can still find it as unread
- **WHEN** a new reply arrives even while the thread remains selected
- **THEN** the first reviewer can reach it again with next unread and combine unread with author, status and assignee without changing the shared review

#### Scenario: Refresh around a detached selection

- **WHEN** a selected thread moves in the result list and its passage becomes detached or ambiguous
- **THEN** the same thread remains selected and searchable with its quote and placement warning without jumping to an unrelated occurrence
- **AND** if it disappears the client indicates loss of the target rather than applying pending work to its neighbor

### Requirement: Read and compose in flexible layouts

The browser SHALL align discussion cards with mapped passages where space permits, avoid collisions and let users collapse individual discussions or the whole margin. Both interactive clients SHALL retain access to document, navigation, discussion and composition in compact layouts. Keep the active thread, unfinished input and a usable focus position across layout changes and live updates.

#### Scenario: Read overlapping marks

- **WHEN** a reviewer chooses each of two overlapping marks with long discussions in a wide browser
- **THEN** each discussion can be reached independently, cards start near their passages where possible and neither obscures the other
- **AND** a deliberately removed highlight stays absent while its discussion remains reachable

#### Scenario: Collapse while composing

- **WHEN** a browser reviewer drafts a reply, collapses and expands a card or the sidebar and receives a refresh
- **THEN** the draft and active thread survive, focus is not left inside hidden content and the reviewer can resume typing at the intended target

#### Scenario: Use a phone or narrow terminal

- **WHEN** a reviewer opens a long discussion at phone width or resizes a terminal to a narrow window
- **THEN** they can reach later messages, inspect the active target, compose, cancel or submit and return to the document without clipped essential controls or needing a wider screen

### Requirement: Discover and operate review commands accessibly

The browser and terminal SHALL provide discoverable keyboard shortcuts and a keyboard-operated command palette for finding, navigating and acting on the review. Respect modal focus, text entry and permissions. Browser controls SHALL have accessible names, exposed state, visible focus and readable contrast in light and dark modes. Do not require color or a pointing device to distinguish state or operate commands.

#### Scenario: Navigate without a pointer

- **WHEN** a reviewer discovers the palette, narrows commands, chooses search, visits a result and dismisses an overlay by keyboard
- **THEN** they can continue from the relevant control and type shortcut characters into a compose field as text
- **AND** assistive technology can identify the browser controls, current state and focused dialog

#### Scenario: No shortcut around permissions

- **WHEN** a protected viewer opens the palette or tries a write shortcut
- **THEN** the client allows reading and navigation but cannot offer an enabled unauthorized mutation or submit it

### Requirement: Apply personal defaults without granting authority

Clients SHALL offer and document applicable user settings for identity, theme, size, width, resolved visibility, confirmations and server defaults. Explicit options override saved settings, then built-ins. Protected identity SHALL override display choices; local/open CLI and terminal identity order is `--author`, `DOCT_AUTHOR`, saved author, `local`. The open browser uses its own entered then saved name. Keep settings outside review data.

#### Scenario: Read another review comfortably

- **WHEN** a reader selects light, dark or system appearance, adjusts text size and reading width and hides resolved discussions, then opens another review in the same profile
- **THEN** supported choices persist, system mode follows the available system preference and the reader can show resolved discussions again without reopening them
- **AND** a second profile does not inherit the preferences

#### Scenario: Override a server or author preference

- **WHEN** a user supplies an explicit listen option and display name different from their saved defaults and environment author
- **THEN** explicit values win where applicable without overwriting saved defaults, bypassing loopback or HTTPS restrictions or changing a protected actor

#### Scenario: Keep the device in charge

- **WHEN** a browser reviewer turns off single-key shortcuts and chooses a different reading size
- **THEN** the command palette remains reachable and the change does not alter terminal settings
- **AND** a terminal user can choose a theme and reading width while the terminal emulator controls font size

#### Scenario: Keep server preferences local

- **WHEN** a user saves a non-loopback listener in settings or an unknown key
- **THEN** default server startup fails rather than exposing a review or silently falling back
- **AND** an explicit address bypasses saved settings but not the server's existing access requirements

#### Scenario: Retain required dialogs

- **WHEN** optional confirmations are disabled and a reviewer initiates message deletion, highlight removal, thread deletion or a permitted local purge by shortcut, menu or palette
- **THEN** the client still requires the applicable target-specific destructive confirmation and cancellation changes nothing
- **AND** a refresh cannot silently transfer confirmation to another target or newer target state

### Requirement: Deliberately resume unfinished comments and replies

Browser and terminal SHALL privately persist ordinary local/open immediate drafts across reopening. Bind reviewer, review ID if available, revision and exact text selection, typed target or reply thread. Recheck identity, session, permissions and source before recovery and posting. Require separate, deliberate restore and send. Never auto-retry or transfer between logins. Keep protected drafts in memory only. Exclude presentation feedback from ordinary draft storage and recovery.

#### Scenario: Reopen before posting

- **WHEN** a reviewer reopens the same local path or ordinary open session under the same identity with an unfinished comment on the second occurrence of a phrase or a reply to a specific thread
- **THEN** they can restore that exact work or discard it, with neither choice posting a message
- **AND** successful submission clears the matching draft without clearing unrelated work

#### Scenario: Detect changed evidence

- **WHEN** the source changes but the words still occur, a reply target vanishes or becomes ineligible, or an open server restarts at the same address
- **THEN** stale work cannot be sent to the old coordinates, another thread or a replacement instance by restoring it
- **AND** a still-open editor retaining text requires explicit fresh targeting before posting, never a silent rebase

#### Scenario: Reopen after an open server restarts

- **WHEN** a reviewer returns after restart to the same ordinary open session URL, review ID, author and source bytes
- **THEN** the replacement instance cannot offer the previous instance's persisted immediate draft, even for the same thread

#### Scenario: Isolate identical documents and names

- **WHEN** a different path reuses the same review and thread IDs with identical bytes and basename, a sidecar is replaced with a different review ID or the current reviewer changes
- **THEN** the previous persisted work is not offered to the new context and no draft is posted

#### Scenario: Keep protected work out of storage

- **WHEN** a protected reviewer composes a reply, loses the login and another session starts even with the same display name
- **THEN** no protected draft text, selection or credential is written to personal storage and the replacement session cannot recover the prior work

#### Scenario: Recover from unavailable storage or an uncertain write

- **WHEN** personal storage is unavailable or an immediate post loses its response
- **THEN** the reviewer can still access the unsent text in the current authorized session, sees the limitation and can inspect the review before deciding what to do

#### Scenario: Recover the intended region, not just its source

- **GIVEN** two unfinished immediate comments on different regions of one image
- **WHEN** the reviewer reopens with matching identity and evidence and restores one
- **THEN** the selected rectangle and body belong together and posting it does not discard the other draft
- **AND** replacing the granted image without editing the Markdown blocks posting the old selection on the new image
- **AND** unsent presentation queue items are never offered as ordinary saved drafts

#### Scenario: Keep two replies to the same discussion separate

- **GIVEN** an ordinary immediate reply draft and an unsent presentation reply to the same thread under the same name
- **WHEN** the reviewer enables encrypted recovery for the presentation, then reopens the ordinary review
- **THEN** ordinary recovery offers only the immediate draft; posting or discarding it neither unlocks nor clears the presentation reply
- **AND** unlocking or discarding the presentation draft cannot import, publish or discard the immediate draft

### Requirement: Read discussion Markdown without executing it

The browser and terminal SHALL display safe Markdown formatting for current comments, replies and edits without changing the saved body. Keep authorship, edit metadata and withdrawal markers distinct. Do not execute supplied HTML, load external resources or emit untrusted terminal controls. CLI and MCP structured results SHALL preserve current Markdown source rather than substitute display markup.

#### Scenario: Follow a formatted answer across clients

- **WHEN** a reviewer posts emphasis and inline code, edits the reply and reads it in browser, terminal and structured output
- **THEN** interactive views distinguish formatting, editing and structured reads retain exact current source and withdrawal replaces the content with a marker

#### Scenario: Display hostile content

- **WHEN** a discussion contains scripts, remote images, unsafe links and terminal escape sequences
- **THEN** reading or searching it cannot execute supplied code, fetch resources, forge active controls or issue terminal commands
- **AND** supplied HTML remains readable as literal inert text in both interactive clients

### Requirement: Adjust terminal reading without changing the review

`doct tui` SHALL default to dark when `theme` is absent, honor explicit `system`, `light` and `dark`, and respect no-color output above any theme. Offer density, theme and view controls in the `:` command palette and explain the keys in `?` help. The optional `density` in personal `settings.json` accepts only `automatic`, `comfortable` or `compact`. In-session choices SHALL NOT rewrite settings or change review data.

#### Scenario: Start without a profile

- **WHEN** a reader opens a Markdown file with no settings or sidecar in a full-color terminal
- **THEN** the terminal starts in rendered Review with automatic width and density on a high-contrast dark surface even if the emulator defaults to light
- **AND** blue and teal accents distinguish structure and navigation, leaving warm marks for discussion, with restrained rules and space around the text
- **AND** automatic density uses comfortable spacing with room and compact spacing in a small window, without creating a review

#### Scenario: Distinguish an omitted theme from a deliberate choice

- **WHEN** a reviewer opens the same document with only a saved reading width, then with explicit `system`, `light` and `dark` in turn
- **THEN** the first opening uses dark, `system` keeps the emulator's foreground and background, and light and dark each set a contrasting foreground and background across both panes, prompts and status bar
- **AND** the saved width applies in every case and the browser's appearance is unaffected

#### Scenario: Compare settings on the same selection

- **GIVEN** saved reading width, theme, resolved visibility and confirmation preferences with no density specified
- **WHEN** the reader selects a passage and uses the palette to cycle density and light, dark and system appearance
- **THEN** the active choices are identifiable, explicit density survives resizing and the same selection remains actionable on return to the document
- **AND** reopening uses the saved settings, defaulting only missing density to automatic; an invalid density is a settings error

#### Scenario: Keep the review legible with fewer colors

- **WHEN** a reviewer selects highlighted code, visits a marked discussion and starts a reply on a terminal with a limited palette
- **THEN** the display uses only supported colors or falls back to monochrome, keeping text readable under the selection and the caret distinct from the active mark

#### Scenario: Suppress color even after a theme change

- **GIVEN** an interactive terminal with a nonempty `NO_COLOR`, `TERM=dumb` or no color support
- **WHEN** a reviewer opens a document with a saved light theme and a granted image, switches to dark and opens the reply composer
- **THEN** doct requests no foreground or background colors and shows the image description and status instead of a color preview
- **AND** spacing, attributes, symbols or labels still distinguish headings, links, code, focus, selection, discussion status and unsent text

### Requirement: Keep the passage and conversation through terminal view changes

`Ctrl+L` SHALL cycle Review, Focus, Reader and back to Review while reading, selecting or composing. `Tab` SHALL switch active panes in Review, including when collapsed, and switch between Reader and Focus otherwise. Indicate the view, visible focus and how to return. Changing layout alone SHALL NOT acknowledge unread messages or move a pending action.

#### Scenario: Leave a selection and come back

- **WHEN** a reviewer selects a repeated phrase in reverse, switches to the discussion, cycles views and returns to the document on the same revision
- **THEN** the cursor and fixed endpoint still identify the same occurrence and the reviewer can extend the selection in the original direction or comment on it

#### Scenario: Reopen a collapsed discussion while typing

- **GIVEN** a multiline reply with the caret in the middle of a line
- **WHEN** the reviewer cycles all views, narrows Review to one pane, uses `Tab` to hide and reopen the discussion, receives another reply and widens the window
- **THEN** the original passage, thread and reading position remain reachable, the incoming reply appears once and the composer keeps its text, insertion point and original target
- **AND** typing continues in the editor, not as commands against the visible pane; no switch sends, queues or cancels work

### Requirement: Read terminal conversations before inspecting IDs

The terminal SHALL distinguish the quote, status, placement and successive messages without requiring color or displaying technical identifiers in the ordinary conversation. Show each message's author and creation time separately from edit attribution, withdrawal and review outcomes. Keep exact identities available for inspection and guarded actions.

#### Scenario: Identify the second reply

- **WHEN** a reader follows a marked passage with two similar replies from different authors at different times and one reply has been edited
- **THEN** the discussion shows who wrote each reply and when, and which was edited, without using IDs as labels
- **AND** `m` opens details, `n` and `p` distinguish the actual messages by full thread and message IDs and timestamps, and `Esc` returns to the same thread and pane

#### Scenario: Inspect a highlight without write permission

- **WHEN** a protected reader selects a highlight with no messages and opens details with `m` or the palette
- **THEN** the full thread ID is readable even in a narrow window, without a fabricated message, a write action or access to private history

### Requirement: Edit multiline terminal drafts deliberately

The terminal SHALL show the insertion point and distinguish `Ctrl+J` (insert newline) from `Enter` (the indicated send, save, queue or confirmation step) in multiline discussion drafts. Keep existing cancellation, confirmation, recovery and access rules. Text entry and modal prompts SHALL take precedence over ordinary shortcuts. In the separate Markdown editor, `Enter` inserts a line break rather than submitting work.

#### Scenario: Correct an earlier line before sending

- **WHEN** a reviewer types a comment or reply, inserts a newline with `Ctrl+J`, then uses `Ctrl+P` and `Ctrl+N` to move between lines and Left, Right and Backspace to edit around a combined character and a wide glyph
- **THEN** the caret stays visible across wraps, motion and deletion respect whole graphemes, Backspace at the start of a line removes the preceding newline and `Ctrl+U` clears the draft
- **AND** Up, Down, Home and End still scroll the discussion without editing; only deliberate submission posts the resulting Markdown with real newlines, never soft wraps

#### Scenario: Paste text rather than commands

- **WHEN** a reviewer inserts a bracketed paste containing multiple lines, shortcut letters and control characters at the caret
- **THEN** the paste is inert text, never a command, view change, confirmation or submission, and surrounding draft text is preserved
- **AND** `Enter` with optional confirmation enabled on an ordinary reply still requires a separate confirmation; `Esc` at that prompt returns to the draft

#### Scenario: Respect the original action and authority

- **WHEN** a reviewer switches views while composing private presentation feedback or a proposed replacement
- **THEN** presentation feedback, including replies, stays private and in memory unless the reviewer enabled encrypted local recovery for that draft; neither sending a review nor deciding a proposal can bypass its preview and confirmation
- **AND** a stale target or loss of access cannot be undone by switching back, substituting another target or retrying automatically

#### Scenario: Queue a reply from the keyboard

- **WHEN** a reviewer uses `r` on an eligible thread in an open presentation, writes two lines and chooses the indicated queue action with `Enter`
- **THEN** the terminal adds the reply to the private preview, not the shared discussion, even with optional confirmations disabled
- **AND** changing panes or cancelling an edit cannot turn the reply into an immediate post or retarget it to the newly selected thread

#### Scenario: Withdraw a message during a correction

- **WHEN** a reviewer inserts text in the middle of a multiline edit and another client withdraws the message while the discussion is hidden
- **THEN** returning cannot save the stale edit or reveal the withdrawn original through the composer or kept drafts; the reviewer's own unsent input remains recoverable within the same authorized session

### Requirement: Inspect and revisit an artifact discussion

Browser and terminal SHALL distinguish typed threads from text threads, provide the artifact and target identity, original revision, exact quote and range, current revision and placement, and let readers inspect surrounding source when placed. Explain uncertainty without navigating to guessed coordinates. Keep these details and permitted actions accessible by keyboard through refresh, filtering and layout changes.

#### Scenario: Reach an unplaced discussion without a highlight

- **WHEN** a reviewer follows a search result or next unread after an element is duplicated
- **THEN** the same discussion shows its original target, context and ambiguity, with no active mark on either candidate
- **AND** navigating away and back does not relocate it by quote

#### Scenario: Avoid silently reselecting a pending target

- **GIVEN** an immediate composer or queued comment pointing to a diagram member
- **WHEN** the source changes while the reviewer is typing and another member now occupies its place
- **THEN** the authorized reviewer can recover the body but must choose a fresh target on the displayed revision before posting or sending
- **AND** a changed binding never inherits the selection

### Requirement: Read a comparison before choosing what to do

Terminal, standalone HTML and live browser and terminal comparisons SHALL identify both sides in the chosen order and show additions, changes and removals inline in the rendered document from "Describe source changes as inline edits", labeled in text, not color alone. Keep removed text inert, give a source fallback and full view, and separate applied changes from proposals and reports. Comparison is never permission to restore, accept or mark a pass.

#### Scenario: Read the change in either direction

- **WHEN** a reviewer compares two checkpoints in a terminal and opens the corresponding HTML offline in a narrow browser
- **THEN** both show the same paragraph replacement and changed arrow in context, including the end of a long statement, with long changes reachable by keyboard
- **AND** reversing the choices reverses the additions and removals and the reader can identify which version to open next

#### Scenario: See a deletion where it happened

- **WHEN** a reviewer compares a version whose last paragraph was deleted, then one with every line deleted
- **THEN** each client shows the removed text as inert rendered runs or rows of the old side, labeled as removed at its insertion point at the end of the after side, and can open its exact old source
- **AND** selecting, searching or commenting in the current document never selects or targets the removed text, which never enters selectable current source or a terminal selection range

#### Scenario: Move between rendered and source views

- **WHEN** a reviewer reads a prose and diagram change in the rendered comparison
- **THEN** they can see where prose and diagram source changed, jump to the exact source of each side and switch to the full current document and back
- **AND** the current review's placement on each side stays distinct from historical discussion

#### Scenario: Tell applied changes from proposals and reports

- **GIVEN** one accepted proposal applied between the sides, one pending proposal and a reply reporting that feedback was addressed by an external edit
- **WHEN** the reviewer reads the comparison
- **THEN** only the accepted proposal and the external edit appear as source changes; the pending proposal is labeled as a proposal and the report as reported addressed, not verified as applied
- **AND** an earlier accepted result is shown as today's exact range only when the revision and bytes still match

#### Scenario: Fall back to source honestly

- **WHEN** a change affects only hidden syntax, an entity spelling, a link destination, trailing whitespace, a generated diagram or an unmappable boundary
- **THEN** the rendered view states that the change is visible only in source and links to the exact bytes on both sides, without guessing a rendered position

#### Scenario: Reconsider a restore

- **GIVEN** a reviewer has disabled optional confirmations and previewed an earlier design
- **WHEN** the reviewer stops at the preview or cancels instead of explicitly confirming
- **THEN** the source, discussion and history remain unchanged
- **AND** the preview distinguishes replacing Markdown from recovering an image or undoing review decisions

#### Scenario: Review a stale restore

- **WHEN** an external save prevents a previewed restore
- **THEN** the refusal tells the reviewer how to compare the current file with the intended checkpoint and obtain a fresh preview for that file
- **AND** merely inspecting the differences cannot confirm, accept or mark anything

### Requirement: Inspect presence without interrupting review

The browser SHALL provide discoverable, keyboard- and touch-accessible presence controls and a named current list. Expose joined, disconnected and left states without relying on color. Browser and terminal SHALL keep participation distinct from authors, assignments and unread activity. Changes to presence alone SHALL NOT interrupt typing, move focus, alter selections or acknowledge discussions.

#### Scenario: Choose to appear in a narrow browser

- **WHEN** a reviewer finds presence through the command palette, inspects the proposed name and audience and cancels
- **THEN** focus returns without joining, even with optional confirmations disabled
- **AND** the reviewer can join, inspect all names and leave by touch or keyboard with visible focus and accessible state

#### Scenario: Receive a list change while composing

- **WHEN** a participant joins with a name containing markup while another reviewer types a multiline reply
- **THEN** the name is inert text, the draft, caret and target stay in place and the unread list is unchanged
- **AND** routine refreshes do not repeatedly announce an unchanged list

### Requirement: Evaluate the terminal review as readers see it

Visual acceptance SHALL require comparable before and after screenshots of the running `doct tui` in a real terminal emulator, an independent visual review and automated visual regression checks in CI alongside unit and real PTY interaction tests. Capture emulator pixels, not mockups, transcripts or screens reconstructed from text.

#### Scenario: Compare the same design at two sizes

- **GIVEN** disposable copies of `docs/examples/queue.md` and `img/queue.svg` with only synthetic review data
- **WHEN** comparing installed v0.16.0 with the candidate at 80×24 and 128×44 cells
- **THEN** the evidence attached or linked on issue #81 pairs the fresh default, diagram and active discussion at each size under matching terminal settings
- **AND** candidate captures at both sizes cover light, dark and monochrome, all four diagrams, highlighted Go, the table, the granted panel and its ungranted fallback, the active passage and thread, and a reply in progress
- **AND** the evidence identifies the revisions, emulator and version, font, dimensions, color settings, preferences and grants needed to reproduce each view without exposing personal data or credentials

#### Scenario: Catch a regression that leaves the words intact

- **WHEN** a change removes visible focus or shifts content across a pane boundary without changing the underlying text
- **THEN** automated visual comparisons against reviewed narrow and wide views detect the difference even if text and keyboard checks pass
- **AND** an independent reviewer inspects the actual captures for hierarchy, contrast, spacing, clipping and keyboard focus and records the result against the candidate revision

### Requirement: Keep a live comparison pass in the open client

The browser and connected terminal SHALL let a reviewer deliberately keep a comparison pass for the displayed revision in memory only, scoped to the exact reviewer, listener instance, `document_id` and presentation `review_id` where one applies. Never upload or share it. Clear it on any change of access or scope. Report the baseline as `available` while a pass applies and `missing` otherwise, labeled as kept for this session only.

#### Scenario: Compare after a live save

- **WHEN** a browser reviewer keeps a pass on the open view, the host saves a revision and the reviewer opens the comparison
- **THEN** the browser shows the inline changes since that pass and the outstanding work without sending the earlier source to the server, another tab or another client
- **AND** a connected terminal for the same reviewer keeps its own pass and is unaffected

#### Scenario: Hold only what the comparison needs

- **WHEN** a reviewer keeps a live pass
- **THEN** it holds only the inspected Markdown, its revision, the visible-record fingerprints described in "Keep personal pass records private and bounded" and, in the browser, the bounded heading index of that Markdown
- **AND** with no image evidence in the pass, image changes since it are reported as unavailable, never inferred equal from matching Markdown
- **AND** alignment with the current source uses the same inline edit contract and shared fixtures as the CLI within the existing comparison bounds, falling back to a labeled coarse replacement beyond them

#### Scenario: Lose the context

- **WHEN** access is lost, the listener restarts, the reviewer name changes, a protected login expires or the document or presentation changes
- **THEN** the client discards the pass, reports the baseline as `missing` and never compares against a pass from the previous context

#### Scenario: Reopen without a pass

- **WHEN** a reviewer closes and reopens the browser without saving the pass
- **THEN** the client shows the full current document and all outstanding work with the baseline `missing`, instead of treating everything as new or nothing as left
- **AND** for a local file it points to the local `doct round` report rather than any server route

### Requirement: Save a live comparison pass only on request

Both interactive clients SHALL offer keyboard-accessible controls to save, restore with its code or discard a live comparison pass, using the existing encrypted presentation recovery primitives in a separate namespace. Offer saving only for ordinary open local or loopback reviews and trusted local presentations. Store only the pass, its binding, listener origin and save time. A failed restore reports the baseline as `unavailable` without substitution.

#### Scenario: Return after closing

- **GIVEN** a reviewer saved a pass in the browser on a loopback review and kept the fresh random code
- **WHEN** they reopen the same review in the same browser profile and origin, enter the code and confirm the displayed origin and save time
- **THEN** the browser authenticates the record bound to the exact reviewer, `document_id` and presentation `review_id` where one applies, and compares that pass with the current revision and outstanding work
- **AND** the restored pass is labeled with its lifetime, origin and save time

#### Scenario: Restore the inspected outline without a preview

- **WHEN** the browser saves or restores a pass
- **THEN** it validates the heading index against the inspected Markdown's byte and line limits, ordered line starts, heading levels and UTF-8 label ranges, rejecting invalid data without replacing a previous save
- **AND** it keeps only offsets and levels or a limit indication in the same encrypted record, with no additional text, rendered markup, grants, storage or lifetime
- **AND** an older pass without an index remains readable and labels the earlier outline unavailable instead of guessing sections or sending earlier bytes to the listener

#### Scenario: Fail to restore without disclosure

- **WHEN** no restore is attempted, or a restore uses a wrong code, another reviewer name even by case, or a damaged, unsafe or mismatched record
- **THEN** the baseline stays `missing` without an attempt and is `unavailable` after a failed one, with nothing substituted
- **AND** the client never reveals whether a saved pass exists or what it contains

#### Scenario: Restore on a new listener

- **WHEN** a terminal reviewer restores a saved pass after the presentation resumes on a new listener
- **THEN** the terminal shows the original origin and asks for deliberate confirmation before use, and labels current images as not verified against the pass

#### Scenario: Store no sensitive extras

- **WHEN** a reviewer saves a pass on a review with granted images, proposals, replies and a mark guard
- **THEN** the saved record contains no image bytes or grants, guards, keys, credentials, message or proposal bodies or drafts

#### Scenario: Keep protected and remote reviews out of storage

- **WHEN** a protected or non-loopback reviewer keeps a live pass
- **THEN** no save control is offered, nothing is written to personal storage and the pass ends with the session

#### Scenario: Keep comparison passes apart from drafts and history

- **GIVEN** an ordinary draft, an encrypted presentation draft and a saved comparison pass for the same reviewer and review
- **WHEN** the reviewer restores, discards or loses one of them
- **THEN** the others are neither offered, unlocked, cleared nor changed, and no code opens more than one kind of record
- **AND** search, settings, the private revision history and the CLI `round` command never read a saved comparison pass
- **AND** the terminal keeps saved passes in their own private profile tree, reserved like other private storage so that it can never be chosen as a review or source location

#### Scenario: Save without side effects

- **WHEN** a reviewer saves, restores or discards a comparison pass
- **THEN** no durable pass is marked and nothing is posted, sent or accepted, and drafts, history and settings are unchanged

#### Scenario: Fail without claiming a save

- **WHEN** encryption is unavailable, storage is denied or full, or a save is interrupted
- **THEN** the client reports that the pass is kept only in memory, never falls back to plaintext and leaves any earlier complete save intact

### Requirement: Find design questions in context

The browser and terminal SHALL offer keyboard navigation between recognized design questions in source order. Let readers visit the exact Markdown and visible discussions for each question and return. Show the prompt, kind, choices or constraints, and any recommendation separately from the reviewer's answer. Keep the original fence readable and selectable. Only a live presentation accepting new feedback may offer to queue a structured answer.

#### Scenario: Distinguish two similar prompts

- **GIVEN** questions with the same prompt below repeated headings, after multibyte text and CRLF
- **WHEN** a reviewer chooses the second question, visits its source and returns to it
- **THEN** the reviewer can distinguish its ID and exact occurrence, with each option ID beside its label even when labels repeat, without acknowledging a discussion or starting an answer
- **AND** an ordinary passage comment or whole-code artifact discussion there is still distinct from an answer

#### Scenario: Read without submitting

- **WHEN** a reader opens a local path, ordinary session, workspace document or finished presentation
- **THEN** the questions and visible answers remain readable, without new answer controls or a change to ordinary discussion permissions
- **AND** examples, unsupported or ambiguous blocks, discussion Markdown, existing HTML, exports and old comparison content never supply answer controls

### Requirement: Queue private answers alongside comments

Both presentation clients SHALL let reviewers answer all seven kinds by keyboard, optionally explain each answer, and explicitly queue, inspect, revise, cancel or remove it. Start unanswered. Use one item per answered question in the existing private review. Require **Send review** from the ordered preview.

#### Scenario: Make explicit choices

- **WHEN** a reviewer chooses one option, selects several in reverse order, ranks all options and declines an approval request
- **THEN** the preview distinguishes the selected IDs and labels, the multiple choices in source order, the complete ranking in the reviewer's order and an explicit No
- **AND** neither a recommendation nor another answer is a default; visiting a question never selects a recommended Yes or accepts the initial ranking

#### Scenario: Approve a design without authorizing work

- **WHEN** a reviewer explicitly sends Yes to an approval question
- **THEN** the approval is feedback only, not a request response, proposal decision, permission to implement, review pass or finish

#### Scenario: Distinguish an empty checklist from an unanswered question

- **WHEN** a reviewer explicitly queues a reviewed checklist with no items checked, leaves another unanswered and enters zero for an integer parameter that allows it
- **THEN** the preview identifies the empty checklist and zero as answers and contains no item for the untouched question
- **AND** neither removing an answer nor cancelling an unfinished one converts it into a negative answer

#### Scenario: Correct a value without losing an explanation

- **WHEN** a reviewer enters a parameter outside its bounds, invalid text or a blank clarification, leaves a multiple choice empty or a ranking incomplete, or supplies a whitespace-only explanation
- **THEN** the client explains the error at the field and keeps the editable input without rounding, truncating, substituting a recommendation or queuing invalid work
- **AND** after correction a reviewer can queue text, integer and clarification values, with a nonblank explanation or none; clearing the explanation omits the answer's `body` on submission

#### Scenario: Revise the middle item

- **GIVEN** a private preview containing a comment, an answer, a reply and a second answer, plus a cover note
- **WHEN** the reviewer revisits the first question, changes its answer and explanation, cancels and then makes a deliberate revision
- **THEN** cancellation restores the original item and saving replaces just that item in place, never appending a second answer to that question
- **AND** before sending the reviewer can inspect the complete ordered items, exact reviewed targets and revision, values, explanations or the readable summary used without one, attribution and note disclosure
- **AND** an unfinished edit blocks send and finish; backing out of preview posts nothing

### Requirement: Preserve private choices across refresh and recovery

Both clients SHALL apply the existing presentation draft, encrypted recovery and uncertain submission rules to every answer, including unfinished input. Keep drafts in memory unless the reviewer enables encrypted recovery for this draft. Recheck each answer against the current complete inventory on refresh, unlock and before a new send. Never rebase, convert to an ordinary comment or silently omit an answer.

#### Scenario: Inspect an answer after an edit elsewhere

- **WHEN** the Markdown changes outside the question, even if the block remains identical, or its identity, range, quote, digest, kind or eligibility no longer matches
- **THEN** the editor and preview identify affected work as stale, preserve the private input and block a new send of the whole batch
- **AND** an unchanged unique question requires individual inspection and explicit reselection on the current revision; a changed question requires a fresh choice, not a carried value based on a matching ID or label
- **AND** a missing or ambiguous question cannot be renewed; editing an explanation, a later refresh or renewing another item does not clear the warning

#### Scenario: Keep answers private until send

- **WHEN** a reviewer selects, types, edits, previews, changes panes, reconnects or keeps a comparison pass
- **THEN** no private answer, explanation, selection or typing status reaches the listener, presence, another tab, another reviewer, host, CLI, MCP, ordinary draft storage or saved pass
- **AND** without recovery the client warns before voluntary loss where possible and reopening cannot restore the input; changing reviewer, document, presentation or listener cannot transfer it

#### Scenario: Recover an unfinished revision

- **GIVEN** encrypted recovery is enabled with a queued ranking and a mixed preview
- **WHEN** the reviewer changes the order and explanation, closes after a local save but before accepting the edit and deliberately unlocks the same draft
- **THEN** the reviewer can resume the new order and explanation or cancel back to the old item at the same position, with all original evidence and stale flags intact
- **AND** recovery also distinguishes unfinished input from queued answers, including invalid input being corrected, false, zero, an explicitly empty checklist and an omitted explanation
- **AND** the code and plaintext are absent from saved records, wrong bindings disclose nothing and a competing save or failed checkpoint cannot overwrite the last complete draft or allow transmission from an obsolete copy

#### Scenario: Reconcile a lost receipt after the document changes

- **GIVEN** a reviewer enabled encrypted recovery and lost the receipt for a committed submission of answers and comments
- **WHEN** another client changes the document, withdraws one answer and finishes, and the original reviewer unlocks the pending operation
- **THEN** the client offers inspection and deliberate exact retry, not editing, a fresh submission or automatic resend, even when the original question is no longer recognized
- **AND** retry preserves the original typed values, omitted or supplied bodies, selections, ordering, guards, revision, submission ID and cursor floor under conversational-reviews "Reconcile double actions and lost acknowledgements"
- **AND** only a matching receipt confirms publication and clears the corresponding work; only a checked rejection excluding publication can release uncertain work for editing, subject to fresh checks

#### Scenario: Reopen an earlier draft

- **WHEN** a reviewer deliberately unlocks an encrypted presentation draft from before question support
- **THEN** the original comments, replies, note and any pending operation remain usable under their original recovery rules; no answer is inferred from a fence or message

### Requirement: Revisit the answer actually submitted

Both clients SHALL distinguish each visible answer's original question, reviewed revision and typed value from its editable message, the current question and the discussion's current placement. Show attribution, stale state and linked replies. Make open answer threads reachable from remaining work and keep resolved discussions available through ordinary thread navigation. Do not infer a winner or a reviewer's identity from a display name.

#### Scenario: Follow conflicting answers and a reply

- **WHEN** two reviewers with the same display name send opposite choices and an agent replies to the first answer
- **THEN** each choice is separately reachable with its own message and thread, and following the reply reaches only the first discussion
- **AND** changing its body does not change the displayed choice; withdrawal or hiding removes the answer from lists, details and counts on refresh without substituting a reply

#### Scenario: Revisit a changed question

- **WHEN** a writer changes an option's label while keeping its ID, or a reviewer reattaches the discussion elsewhere
- **THEN** the visible answer is stale and still shows the original choice in its original context, not the new label or target
- **AND** a detached or ambiguous discussion remains reachable without a guessed mark; a stale answer does not count as answering the current question

### Requirement: Demonstrate structured feedback across real clients

Acceptance SHALL exercise the running binary and listener, a real browser, `doct tui URL` in a PTY, CLI and bound stdio MCP on the same presentation. Exercise all seven kinds in each editor through keyboard-only controls. Check disclosure, stored results and delivery independently of client banners. Record executed results separately from planned checks.

#### Scenario: Discuss a design without rewriting it

- **WHEN** a browser reviewer revises a storage choice, explains it and sends it with an inline migration comment, a bound MCP agent reads the delivery and replies in place, and a terminal reviewer sends a rejection, an empty checklist and a queued reply
- **THEN** both clients show the correct answers and replies and independent CLI and MCP reads agree on the original ranges, typed values, attribution, item order, thread and message IDs and one cursor per submission
- **AND** explicit rejection, a reviewed empty checklist and an unanswered question remain distinct, and the document is byte-identical

#### Scenario: Interrupt the reviewers

- **WHEN** the clients encounter an invalid value, a changed question before send, an interrupted encrypted edit and a dropped acknowledgement of a real publication
- **THEN** observed traffic, local storage, a second client and independent reads distinguish private input, rejected work with no partial delivery and the single committed submission after deliberate recovery and retry
- **AND** neither client grants permission, executes supplied content or finishes a presentation implicitly

### Requirement: Comment on an exact browser search match by keyboard

An authorized reviewer SHALL be able to compose on a mapped source match
in both an ordinary browser review and a presentation accepting feedback.
The action SHALL preserve the exact selected occurrence and existing write
checks. Canceling SHALL leave usable focus at the reviewed context.

#### Scenario: Start a comment on a repeated passage

- **WHEN** a reviewer navigates by keyboard to a mapped match and chooses Comment on match
- **THEN** the composer opens on the exact reviewed occurrence
- **AND** Post writes the ordinary comment once, while Queue in a presentation shares nothing until an explicit send

#### Scenario: Cancel after the source match is redrawn

- **WHEN** the reviewer opens a match composer and switches from comparison to full view without editing the source
- **THEN** canceling restores the exact match's reading context even if the browser showed it in a source excerpt before the switch

### Requirement: Recover from a first browser read failure in context

A failed first document read SHALL replace the loading indication in the
reading area with a visible failure and an accessible retry action. Manual
and automatic retry SHALL share the existing read path. Access failures that
require sign-in or leaving an unavailable workspace retain those paths.

#### Scenario: Retry a temporary read failure

- **WHEN** the first document read returns a temporary failure
- **THEN** the reading area explains that the document could not load and offers retry
- **AND** manual retry or automatic recovery replaces the failure with the document without reloading the page

### Requirement: Explain active identity and personal settings where they apply

The browser and terminal SHALL distinguish an unauthenticated display name from a signed-in account and explain the scope of personal settings and optional confirmations in context. Guidance SHALL NOT change effective identity, precedence, persistence, required confirmations, or what a protected session discloses.

#### Scenario: Tell a display name from a signed-in account

- **WHEN** a reviewer checks their identity in an open or protected review
- **THEN** open review identifies the display name as unauthenticated and explains where a saved name applies
- **AND** protected review identifies the signed-in account without exposing an editable local identity or changing any permissions

#### Scenario: Know what an optional prompt covers

- **WHEN** a browser reviewer opens Settings or a terminal reviewer consults settings guidance at a compact width
- **THEN** the browser explains that its local preferences save automatically for this address and status confirmation applies to resolve and reopen
- **AND** the terminal distinguishes in-session appearance from saved user defaults and identifies the enabled or disabled send-confirmation setting for ordinary comments and replies
- **AND** required destructive confirmations still apply

#### Scenario: Determine the effective CLI identity without a write

- **WHEN** a reviewer needs to inspect identity or select a live target in a script
- **THEN** the guidance distinguishes a supplied flag, the environment, the saved name returned by `doct author --json`, the local fallback, and the protected actor
- **AND** it distinguishes a live command target from workspace fragments and message links without changing accepted arguments or output

### Requirement: Keep reading primary in the browser and terminal

The browser and terminal reader SHALL distinguish document, active discussion, and surrounding controls. The current thread and draft safety SHALL remain understandable without color. Changing viewport, theme, or pane SHALL NOT change the source target or private draft.

#### Scenario: Follow a passage in a compact review

- **WHEN** a reviewer follows a marked passage, opens its discussion, and changes viewport or pane
- **THEN** the same thread and its draft remain available and existing keyboard paths still work
- **AND** document content, thread status, and draft state remain distinct with or without color

### Requirement: Discover secondary browser tools without hover

The browser SHALL give icon-only toolbar controls accessible names and show descriptive hints on pointer hover and keyboard focus. Hints SHALL be dismissible without moving focus. Compact and no-hover layouts SHALL offer the same secondary tools with visible labels, preserving availability, permissions and existing shortcuts.

#### Scenario: Identify a desktop reader tool before activating it

- **WHEN** a reviewer points at or tabs to an icon-only toolbar control
- **THEN** its hint names the action and shows its existing keyboard shortcut if one is advertised
- **AND** the hint can be dismissed without activation or moving keyboard focus

#### Scenario: Open a reader tool without hover

- **GIVEN** a compact browser window or a device without hover
- **WHEN** the reviewer opens Tools and chooses an available tool by its label
- **THEN** the existing action runs, and closing its dialog returns to an available control without losing the draft or activating a second command
