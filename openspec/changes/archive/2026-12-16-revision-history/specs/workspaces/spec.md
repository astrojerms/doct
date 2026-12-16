## ADDED Requirements

### Requirement: Keep local revisions outside workspace selection

Workspace clients SHALL NOT expose private source history or authorize Markdown editor saves, checkpointing or restores. Picking a workspace document, switching storage or moving a review grants no access to revision storage. Single-file editing requires the initialized adjacent review and SHALL NOT discover a project store or create a competing review.

#### Scenario: Use a project-store review

- **WHEN** the owner moves a review to project storage and attempts `doct edit PATH` or `doct checkpoint PATH`
- **THEN** neither command edits the source, adopts project storage or starts an adjacent review
- **AND** the initialized workspace review still works and workspace search does not return text found only in private checkpoints

#### Scenario: Refresh an adjacent document

- **WHEN** the owner restores one adjacent document during workspace review
- **THEN** its next authorized snapshot sees the restored revision and current discussion, without exposing other versions or changing the selected document in another client
