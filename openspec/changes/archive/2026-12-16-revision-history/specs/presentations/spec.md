## ADDED Requirements

### Requirement: Keep source revisions separate from presentation delivery

An in-place presentation SHALL reflect local Markdown saves and restores as ordinary source changes, retaining its identity, delivery history, finish state and listener-specific grants. No presentation, resume, promotion or feedback operation SHALL expose, transfer or create private source checkpoints or confer authority to edit or restore.

#### Scenario: Revisit a submitted design

- **GIVEN** an in-place presentation with submitted feedback and a finish
- **WHEN** the local owner saves a new revision, restores the submitted Markdown and resumes the presentation
- **THEN** the same presentation remains finished with its original deliveries, current visible discussion and placement based on the resumed source and fresh grants
- **AND** neither feedback nor readiness output includes checkpoint history or a draft
