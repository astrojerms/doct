## ADDED Requirements

### Requirement: Reopen the submitted artifact discussion

Presentation admission, resume and promotion SHALL validate v5 reviews and preserve original artifact targets, thread IDs and delivery history. Recompute placement against the bound source and that launch's image grants. A saved image identity SHALL NOT grant access, identify a new listener or change the Markdown revision.

#### Scenario: Resume a review of a replaced wireframe

- **GIVEN** a submitted region on a granted image and unchanged Markdown
- **WHEN** the host stops and resumes first without the grant and then with different bytes at the same granted name
- **THEN** the region is unplaced in both sessions, distinguishing unavailable evidence from a changed image; the old selection and cursor survive
- **AND** resuming with the original bytes explicitly granted verifies the same region again without rewriting the review

#### Scenario: Promote and resume a submitted diagram

- **WHEN** a reviewer submits an edge comment on a temporary answer and the host stops, promotes and resumes it
- **THEN** the same review, document, submission, cursor, thread, opener and edge identity remain available at the new location
- **AND** a reply on the resumed review is visible by ID without another submission or an implicit finish

#### Scenario: Reject damaged target history

- **WHEN** presentation startup, resume or promotion encounters an invalid retained selection or inconsistent delivery binding
- **THEN** it fails without advertising a listener, publishing a destination, changing the registration or repairing the review
