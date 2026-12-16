## ADDED Requirements

### Requirement: Capture only explicitly granted image evidence

Local revision operations using current images SHALL accept repeated `--asset RELATIVE` under the same portable path, passive content, validation and resource limits as local reading copies. Retain only explicitly granted images referenced by the checkpoint's Markdown. Verify historical image identity and bytes before display. Never use a reference, saved selection or checkpoint as permission to open a file.

#### Scenario: Distinguish missing evidence from an unchanged image

- **GIVEN** a Markdown image checkpointed first without a grant and then with its exact file granted
- **WHEN** a reviewer replaces the image, checkpoints again with a fresh grant and compares the three versions offline
- **THEN** the first image remains unavailable and the other two show their own captured bytes even after the external file is removed
- **AND** no comparison fetches a missing image or grants it to another session

#### Scenario: Validate all grants and retain only what was used

- **WHEN** a valid grant is named only by a link, raw HTML, fenced example or discussion
- **THEN** the checkpoint contains neither the granted bytes nor a list of unused grants
- **AND** adding an unsafe, missing, aliased, linked, active or over-limit grant fails the operation without changing source or history or disclosing the grant in diagnostics

### Requirement: Keep source history out of shared reviews

Packing, unpacking, exporting a reading copy and merging sidecars SHALL neither include nor import or alter private revision history. Discussion sharing does not opt into sharing saved Markdown or images. A standalone comparison SHALL contain only the selected comparison, not other revisions, private review data, credentials or local storage details.

#### Scenario: Share the current review independently

- **GIVEN** private checkpoints with removed prose and a previously granted image no longer in the document
- **WHEN** the owner packs or exports the current document with discussions, or merges independent replies
- **THEN** neither old prose unique to the checkpoint nor the saved image appears in the shared result
- **AND** the recipient gets no checkpoint history and the owner's history is unchanged

#### Scenario: Choose just two versions

- **WHEN** the owner makes an HTML comparison from two checkpoints out of three
- **THEN** text and images unique to the third are absent even from embedded data
