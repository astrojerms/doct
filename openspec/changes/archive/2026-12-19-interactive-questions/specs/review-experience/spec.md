## ADDED Requirements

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
