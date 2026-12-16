## MODIFIED Requirements

### Requirement: Keep both sides of a deliberate source change

Before replacing Markdown on editor save, confirmed restore or sync, doct SHALL preserve the outgoing version unless the latest entry already has the same source and captured images. Record the successful result as a new entry, even when returning to earlier content. An unchanged save or restore SHALL report no source change without replacing the file or recording history. Reading, drafting, comparing, ordinary review activity and cancellation SHALL NOT create checkpoints.

#### Scenario: Round-trip a first edit

- **GIVEN** an initialized review with no checkpoints
- **WHEN** the writer corrects one paragraph in `doct edit plan.md`, saves and reopens the file externally
- **THEN** the file contains just the corrected Markdown, and both the previous and saved sources are available by ID
- **AND** reopening the editor and leaving without changes adds nothing

#### Scenario: Preserve unrecorded external work

- **WHEN** an external editor saves twice after a checkpoint and a writer then changes that file in doct
- **THEN** history includes the last external version before the doct save and the new result, without claiming to capture the unseen intermediate version

#### Scenario: Restore a design whose Markdown already matches

- **WHEN** only an external image differs from a chosen entry
- **THEN** preview explains that restoring Markdown will not recover the old image and completing the operation changes neither file nor history

#### Scenario: Keep each writer's last save

- **GIVEN** a hub and a checkout with different unrecorded Markdown edits
- **WHEN** synchronization replaces both sources with a combined design
- **THEN** each writer can compare their exact outgoing Markdown with the new entry using that file's own history
- **AND** neither binding inherits the other's checkpoints, images or discussion recovery

#### Scenario: Replace only the changed file

- **WHEN** sync updates just the checkout's Markdown and both discussions
- **THEN** only the checkout gains source history and the hub source is not replaced
- **AND** checkout creation, preview, deferral, discussion-only sync and reconnecting unchanged add no entries

#### Scenario: Require room at both ends

- **WHEN** either history cannot safely retain the required versions before sync
- **THEN** neither pair changes and no saved choice is discarded to make room

#### Scenario: Distinguish a pending result

- **WHEN** sync stops after a source replacement but before completion
- **THEN** the previous Markdown is recoverable and matching bytes alone do not establish a successful sync
- **AND** finishing recovery records the result once, without duplicate versions on retry
