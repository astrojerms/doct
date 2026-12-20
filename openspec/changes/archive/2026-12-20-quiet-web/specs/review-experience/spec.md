## ADDED Requirements

### Requirement: Discover secondary browser tools without hover

The browser SHALL give icon-only toolbar controls accessible names and show descriptive hints on pointer hover and keyboard focus. Hints SHALL be dismissible without moving focus. Compact and no-hover layouts SHALL offer the same secondary tools with visible labels, preserving availability, permissions and existing shortcuts.

#### Scenario: Identify a desktop reader tool before activating it

- **WHEN** a reviewer points at or tabs to an icon-only toolbar control
- **THEN** its hint names the action and shows its existing keyboard shortcut if one is advertised
- **AND** the hint can be dismissed without activation or moving keyboard focus

#### Scenario: Open a reader tool without hover

- **GIVEN** a compact browser window or a device without hover
- **WHEN** the reviewer opens Tools and chooses an available tool by its label
- **THEN** the existing action runs, and closing its dialog returns to an available control without losing the draft or activating a second command
