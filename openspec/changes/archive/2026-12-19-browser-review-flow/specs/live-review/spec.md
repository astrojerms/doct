## ADDED Requirements

### Requirement: Keep comparison controls separate from discussions

The browser SHALL place comparison-pass status and controls outside the thread list. Keep comparison and permitted pass actions discoverable by keyboard without covering discussions.

#### Scenario: Reach discussions and compare at either width

- **WHEN** a reviewer opens a discussion at desktop or phone width and uses the keyboard to inspect or change the comparison pass
- **THEN** the reviewer can reach the thread and the permitted comparison, keep, save, restore and discard actions without a pass panel occupying the list or obscuring the discussion
- **AND** the browser still identifies the baseline, lifetime and origin under “Label the browser comparison baseline”, including a failed restore without substitution or disclosure

### Requirement: Answer directly and continue in document order

In a presentation accepting feedback, the browser SHALL expose the answer form in one action from either a listed question or its in-document control. Distinguish visiting a question from editing a private answer. Retain review-experience “Queue private answers alongside comments” and “Preserve private choices across refresh and recovery”.

#### Scenario: Browse without beginning an edit

- **WHEN** a reviewer opens a question from either entry point, navigates by keyboard between questions, visits source or follows a visible discussion
- **THEN** the reviewer can reach answer controls for an eligible question without a second action to start answering, and can still navigate without entering input
- **AND** browsing does not select a recommendation, create an unfinished edit, change queued work or prevent otherwise permitted preview, send or finish
- **AND** ordinary sessions, finished presentations and other ineligible views offer no new answer controls

#### Scenario: Queue through the final question

- **WHEN** a reviewer successfully queues an answer
- **THEN** the browser opens the immediately following question in document order ready for input, without starting an edit or accepting a default
- **AND** at the last question it stops without wrapping and leaves the private review available for inspection; neither step sends or finishes

#### Scenario: Correct or abandon an edit

- **WHEN** a reviewer enters invalid input, cancels a change to a queued answer or recovers an unfinished edit
- **THEN** none of these actions advances to another question; invalid input remains editable with its error and cancellation retains the previous queued value and position
- **AND** real unfinished input still requires attention before sending or finishing, including after recovery

### Requirement: Read decisions before technical evidence

The browser SHALL use human-readable descriptions rather than thread or message IDs, hashes or byte offsets by default in discussions, responses, questions, private review preview and comparison. Keep precise authorized evidence available on demand by keyboard, separately from the default description.

#### Scenario: Distinguish similar discussions

- **WHEN** a reviewer inspects responses to similar prompts or repeated passages, previews a reply and compares revisions
- **THEN** the visible labels convey the relevant prompt or passage, choices, authors, status and location or uncertain placement without requiring raw coordinates
- **AND** the reviewer can distinguish repeated labels, inspect exact identities and source evidence and follow each link to the intended thread or message, not a match by label

#### Scenario: Read an earlier decision

- **WHEN** an option changes, a discussion moves or an explanation is corrected
- **THEN** the visible answer retains the original choice and shows any stale or uncertain state without opening technical details
- **AND** details respect the same access, withdrawal and deletion rules as the visible discussion
