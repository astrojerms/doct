## ADDED Requirements

### Requirement: Manage live presence from the keyboard

The terminal SHALL explain presence in keyboard help and offer joining, inspecting current participants and leaving through the command palette on live review URLs. Make the shared name, connection state and list readable without color, including at narrow widths. Leave on normal quit where reachable. A local path or local workspace SHALL NOT enable presence or contact a listener.

#### Scenario: Read the list in a narrow terminal

- **WHEN** a URL reviewer uses `?` and `:` to join, resizes to one pane and inspects more names than fit
- **THEN** the reviewer can reach each entry, distinguish their own and leave without losing the active passage or thread
- **AND** supplied names cannot execute terminal controls or forge additional entries

#### Scenario: Quit or review locally

- **WHEN** a joined terminal quits normally while connected and opens a local checkout with the same author
- **THEN** the next fresh browser list omits that terminal and the local review neither advertises the reviewer nor offers a working join command
