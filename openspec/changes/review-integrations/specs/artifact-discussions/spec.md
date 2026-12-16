## ADDED Requirements

### Requirement: Keep artifact identity through Vim and GitHub review

Vim and local GitHub reference resolution SHALL identify the selected typed discussion, not just its quoted statement, and show its current placement or reason for uncertainty. Only verified attachment permits navigation to the current source. Neither integration grants image access. A reply SHALL preserve the original target and evidence, including for an unplaced selection.

#### Scenario: Choose between edges in one statement

- **GIVEN** discussions of both connections in `A --> B --> C` and of the same statement as text
- **WHEN** a reviewer chooses the second connection in Vim and a teammate follows a reference to that discussion
- **THEN** both can distinguish B to C from A to B and the text thread, even where the source ranges coincide
- **AND** after moving the named diagram and reopening the source, Vim returns to that connection's current statement, not its former line

#### Scenario: Identify a rectangle without opening its image

- **GIVEN** two region discussions on one image reference with the file present next to the Markdown
- **WHEN** a teammate follows one reference and replies to that thread in Vim
- **THEN** the chosen rectangle remains identifiable but unverified, no image is opened and only the chosen thread gains a reply
- **AND** substituting the other rectangle under the same IDs and source invalidates the original reference
