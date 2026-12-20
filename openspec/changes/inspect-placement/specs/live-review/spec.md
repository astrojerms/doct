## ADDED Requirements

### Requirement: Review placements before reattaching in the browser

The browser SHALL offer inspection through the existing Reattach action for editable text threads only. It SHALL show exact matches in readable source context, including overlapping occurrences and access to later pages, with no automatic choice or write. An explicit choice SHALL use the existing authorized writer for the inspected thread and revision, preserving thread ID, first quote, messages, and status.

#### Scenario: Choose a later occurrence

- **WHEN** an editor opens Reattach on a resolved discussion and inspects a later page
- **THEN** the thread and its mark remain unchanged until the editor explicitly attaches to one passage
- **AND** the resulting mark covers only that exact source range

#### Scenario: Distinguish source-only matches

- **WHEN** an exact match occurs only in Markdown source, such as a link destination
- **THEN** the preview labels that choice as source-only before confirmation
- **AND** confirming still attaches to the exact source range without painting a highlight in the rendered document

#### Scenario: Choose a rewritten passage

- **WHEN** no exact copy remains
- **THEN** the editor can select a replacement in the document and explicitly attach there
- **AND** a selection made before opening Reattach can also be reviewed and accepted without an automatic save

#### Scenario: Source or review changes during inspection

- **WHEN** the document revision, session, review identity, or reviewed thread changes while the preview is open
- **THEN** the browser invalidates the old choices rather than using new preconditions for an old choice

#### Scenario: A competing write arrives before the inspected choice

- **WHEN** an editor chooses a match or a manual replacement and another editor moves the same thread before the write acquires the lock
- **THEN** the browser submits the inspected whole-thread guard and the writer compares it with the current thread under the write lock
- **AND** the stale choice receives a conflict and leaves the newer placement intact even if the Markdown revision is unchanged
- **AND** existing manual `reattach` clients can still omit the guard
