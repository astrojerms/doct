## MODIFIED Requirements

### Requirement: Export only current, readable discussion

An opt-in standalone HTML export SHALL show current messages as passive Markdown with edit attribution and time, withdrawn slots and visible threads only. Keep deliberately unmarked threads accessible without painting their highlights. Exclude private history, deleted threads, ownership proofs, recovery controls, credentials, preferences, read state and drafts everywhere including embedded data. Treat edited text as untrusted.

#### Scenario: Inspect the entire reading copy

- **GIVEN** distinctive private text only in withdrawn, superseded, hidden and purged content, and markup in a current edit
- **WHEN** a reviewer exports with discussions and inspects the HTML and offline view
- **THEN** no private string occurs anywhere, the current edit shows passive formatting with its edit metadata and a suppressed mark does not return
- **AND** separately visible source, quotes, proposals and surviving replies remain readable

#### Scenario: Read a formatted reply offline

- **WHEN** the exported reply contains emphasis, code, supplied HTML, links and remote images
- **THEN** the reader sees emphasis and code and literal HTML text without executable markup, active message links or image requests
