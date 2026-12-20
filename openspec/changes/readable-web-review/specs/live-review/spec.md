## ADDED Requirements

### Requirement: Inspect review activity from a discussion

The browser SHALL offer one Review activity entrance in Threads. Reviewers SHALL reach For me, Updates, or Remaining work in at most two actions, or directly through Commands. Preserve direct inbox, notification, summary, and remaining-work commands.

#### Scenario: Separate routing, updates, and unfinished work

- **GIVEN** an assignment, a mention, a personal review request, an unread discussion, and an unplaced thread
- **WHEN** a reviewer visits each activity view
- **THEN** For me identifies inbox discussions and personal requests separately, Updates includes notifications and unread threads, and Remaining work includes the placement check and all other work by kind
- **AND** Remaining work provides Summary counts and access to all underlying review and proposal records, even with zero outstanding requests
- **AND** inspecting the views alone changes no visit, decision, or assignment

#### Scenario: Return to an unfinished reply

- **WHEN** a reviewer opens activity with a current thread and an unfinished reply, changes views, receives a live refresh, and presses Escape
- **THEN** focus returns to the caller and the thread, reply target, and draft survive
- **AND** choosing a record instead follows its exact target

#### Scenario: Distinguish no work from a filter with no matches

- **WHEN** no work remains
- **THEN** the reviewer can return to reading or inspect the summary
- **WHEN** an unread filter excludes all updates but notifications remain
- **THEN** the reviewer can clear the filter to see them without leaving activity

#### Scenario: Manage a single object

- **WHEN** a reviewer expands the actions beside a message or thread
- **THEN** only authorized maintenance actions appear for that object, distinct from reply and resolution
- **AND** withdrawing a message, removing a highlight, and deleting a thread keep their separate target-specific confirmations and recovery paths

### Requirement: Keep the browser publication decision reachable

In the presentation preview the browser SHALL keep Send review reachable at 320 × 700 without scrolling past optional controls. Disclose the cover note and recovery setup separately. Keep publication and finish separate and retain the existing validation and retry requirements.

#### Scenario: Inspect a long private queue on a phone

- **WHEN** a reviewer previews a long private queue at 320 × 700
- **THEN** the queue scrolls independently, Send review stays visible, and the reviewer can edit or remove even the last item by keyboard or touch
- **AND** adding a note, closing the preview, and reopening it preserves order, edits, attribution, and the note with its permanent sharing warning without publishing

#### Scenario: Recover without losing the publication state

- **WHEN** local recovery needs a code saved, listener confirmation, or an error corrected, or a submission has an uncertain outcome
- **THEN** the required guidance and recovery or retry action remain available without expanding optional setup
- **AND** a pending submission cannot be edited or replaced with a new send or finish
