# review-integrations Specification

## Purpose

Let reviewers follow and answer a discussion from Vim or Neovim and share one reference in a GitHub pull request without publishing the review or granting access.

## Requirements

### Requirement: Reach a discussion from the open file in Vim

An opt-in Vim integration SHALL let a reviewer discover and select visible threads from the open, saved local Markdown file and its adjacent review, without leaving Vim or starting a server. Identify the file, review, revision and selected thread. Show status, original selection, current placement and readable conversation with attribution. Explain how to select, reply and return. Opening a file alone SHALL NOT invoke doct.

#### Scenario: Choose between overlapping discussions

- **GIVEN** two open questions on the same words and a resolved thread without a highlight
- **WHEN** the reviewer invokes the integration, chooses the second question and then looks up the resolved thread by ID
- **THEN** each view shows the intended conversation and status, not just the first match at the cursor
- **AND** inspecting either changes neither file and restores no mark

#### Scenario: Start without a review

- **WHEN** a reviewer asks for discussions in an unsaved buffer or a file without its adjacent review
- **THEN** Vim explains what is missing without saving, initializing, searching other directories or contacting a session

### Requirement: Return to the current passage, not an old cursor position

Returning from a discussion SHALL check the original buffer, current saved bytes, review identity and selected thread again. For an attached target, go to its exact current line and UTF-8 byte column. Distinguish a moved passage from its original position. Explain uncertain or unavailable positions without guessing. A changed selection or revision since inspection SHALL require fresh inspection before jumping.

#### Scenario: Distinguish bytes from columns

- **GIVEN** a thread on the second `worker` after accented text and a tab in a CRLF file
- **WHEN** the reviewer reads it in Vim, replies and returns
- **THEN** the source cursor lands on the first byte of the second `worker`, not the first occurrence or a display column

#### Scenario: Revisit a moved paragraph

- **WHEN** an author moves a uniquely anchored paragraph with its context and the reviewer reopens the saved source and discussion
- **THEN** Vim identifies the changed placement and returns to the paragraph on its new line
- **AND** duplicating the quote instead shows `ambiguous` and removing it shows `detached`, both with readable discussion and no jump

#### Scenario: Refuse a stale destination

- **WHEN** the buffer has unsaved changes, disk and buffer disagree, a thread is hidden or reattached, or another review replaces this one with the same bytes and thread ID
- **THEN** returning explains the mismatch without moving to a substitute, discarding edits, reloading over the buffer or revealing a replacement discussion
- **AND** a source boundary Vim cannot represent exactly is reported rather than rounded

### Requirement: Reply to the inspected thread from Vim

Vim SHALL let the reviewer compose, cancel or explicitly send an attributed local reply to a visible open thread, even if unplaced. Bind submission to the inspected file, review, source revision, thread and whole-thread guard. Require the saved buffer to match. Report success or failure. Preserve unconfirmed text for the reviewer without automatically retrying, refreshing guards or moving a draft to another target.

#### Scenario: Continue one conversation

- **WHEN** the reviewer cancels a draft, then writes a different reply and deliberately sends it
- **THEN** Vim and `doct thread` show only the sent reply under the intended author, once on the selected thread
- **AND** the source, placement, other discussions and proposal decisions are unchanged

#### Scenario: Another reviewer acts first

- **GIVEN** a reviewer composing in Vim
- **WHEN** someone replies, resolves, changes the anchor or replaces the review before submission, even without changing Markdown
- **THEN** the stale submission adds nothing and the author can recover the text and inspect the situation before deciding what to do
- **AND** editing the source or switching to an identical file cannot transfer the pending reply

#### Scenario: Lose confirmation

- **WHEN** Vim cannot tell whether the reply was recorded
- **THEN** the reviewer is directed to inspect the thread and neither returning to the buffer nor reopening the discussion sends the draft again

### Requirement: Keep editor data passive

The integration SHALL use a reviewer-trusted doct executable and treat paths, identifiers, document and discussion text, diagnostics and replies as data, never commands or editor settings. Keep drafts out of command arguments and command history. Do not send file contents, credentials or discussions to another service. Explain local trust, installation, invocation and supported editor versions without requiring a global install.

#### Scenario: Open a difficult filename and answer literally

- **GIVEN** a path with spaces and shell punctuation and a message containing editor directives, terminal controls and a remote image
- **WHEN** a reviewer opens the discussion and sends a reply containing quotes, pipes and command-like text
- **THEN** the reply arrives literally, no supplied command executes, no settings change and no linked resource opens

### Requirement: Share a single reference in a GitHub pull request

A reviewer SHALL be able to inspect one copyable `doct:v1:` reference for a chosen visible thread before deciding whether and where to publish it. Document posting that text alone in a chosen GitHub PR by hand or with an explicit GitHub CLI action. Generating, following or viewing a reference SHALL NOT post, query GitHub, select a repository or PR, or require GitHub credentials.

#### Scenario: Take a discussion through a PR and back

- **GIVEN** two teammates with independent access to the same example Markdown and review under different local names
- **WHEN** one selects a thread, inspects the reference and posts it as a GitHub PR comment, and the other copies it from that comment and follows it against their own pair
- **THEN** the recipient identifies the same document, exact source revision and discussion, even among threads with identical wording
- **AND** no local content beyond the selected reference was needed in the PR

#### Scenario: Stop before posting

- **WHEN** a reviewer generates a reference offline and decides not to share it
- **THEN** neither file changes, no service is contacted and there is no pending publication when connectivity returns

### Requirement: Follow only the referenced local selection

`doct follow PATH REF` SHALL require a reviewer-chosen trusted local pair matching the referenced document, exact Markdown revision and visible thread selection. Return today's discussion, not a historical snapshot. Explain failure without disclosing an alternative. Treat the reference as untrusted data, never as a path, command, URL, authorization or proof of authorship.

#### Scenario: Keep replies but reject retargeting

- **WHEN** the chosen thread gains replies or is resolved without changing the source or selection
- **THEN** following the original reference shows that thread's current conversation and status
- **AND** reattaching it to another occurrence on unchanged source, hiding it or substituting a different review makes the reference unavailable

#### Scenario: Require the referenced version

- **WHEN** a recipient has only a newer revision with the same passage, an unrelated copy of the Markdown or no readable review
- **THEN** following fails without a best match, searching for other files, retrieving a historical version or fetching the sender's review

#### Scenario: Reject instructions disguised as a reference

- **WHEN** the recipient supplies a URL, a whole PR comment with extra commands, a malformed reference or an unsupported version
- **THEN** nothing is executed, opened as a destination, posted or changed and no thread is returned
