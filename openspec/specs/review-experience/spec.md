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

Browser and terminal SHALL privately persist local/open comments and replies in progress across reopening. Bind recovery to the reviewer, target, review identity when available, source revision and exact selection or thread. Check current identity, session, permissions and source before restoration and submission. Require a deliberate recovery choice and a separate send. Never auto-send, auto-retry or transfer drafts between logins. Protected drafts SHALL remain in volatile memory only.

#### Scenario: Reopen before posting

- **WHEN** a reviewer reopens the same local path or open session under the same identity with an unfinished comment on the second occurrence of a phrase or a reply to a specific thread
- **THEN** they can restore that exact work or discard it, with neither choice posting a message
- **AND** successful submission clears the matching draft without clearing unrelated work

#### Scenario: Detect changed evidence

- **WHEN** the source changes but the words still occur, a reply target vanishes or becomes ineligible, or an open server restarts at the same address
- **THEN** stale work cannot be sent to the old coordinates, another thread or a replacement instance by restoring it
- **AND** a still-open editor retaining text requires explicit fresh targeting before posting, never a silent rebase

#### Scenario: Reopen after an open server restarts

- **WHEN** a reviewer returns after restart to the same URL, review ID, author and source bytes
- **THEN** the replacement instance cannot offer the previous instance's persisted draft, even for the same thread

#### Scenario: Isolate identical documents and names

- **WHEN** a different path reuses the same review and thread IDs with identical bytes and basename, a sidecar is replaced with a different review ID or the current reviewer changes
- **THEN** the previous persisted work is not offered to the new context and no draft is posted

#### Scenario: Keep protected work out of storage

- **WHEN** a protected reviewer composes a reply, loses the login and another session starts even with the same display name
- **THEN** no protected draft text, selection or credential is written to personal storage and the replacement session cannot recover the prior work

#### Scenario: Recover from unavailable storage or an uncertain write

- **WHEN** personal storage is unavailable or a submission loses its response
- **THEN** the reviewer can still access the unsent text in the current authorized session, sees the limitation and can inspect the review before deciding what to do

### Requirement: Read discussion Markdown without executing it

The browser and terminal SHALL display safe Markdown formatting for current comments, replies and edits without changing the saved body. Keep authorship, edit metadata and withdrawal markers distinct. Do not execute supplied HTML, load external resources or emit untrusted terminal controls. CLI and MCP structured results SHALL preserve current Markdown source rather than substitute display markup.

#### Scenario: Follow a formatted answer across clients

- **WHEN** a reviewer posts emphasis and inline code, edits the reply and reads it in browser, terminal and structured output
- **THEN** interactive views distinguish formatting, editing and structured reads retain exact current source and withdrawal replaces the content with a marker

#### Scenario: Display hostile content

- **WHEN** a discussion contains scripts, remote images, unsafe links and terminal escape sequences
- **THEN** reading or searching it cannot execute supplied code, fetch resources, forge active controls or issue terminal commands
- **AND** supplied HTML remains readable as literal inert text in both interactive clients
