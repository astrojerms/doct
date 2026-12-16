## ADDED Requirements

### Requirement: Author distinguishable targets and answer visual feedback

The optional skill SHALL show how to author identifiable artifacts and members in ordinary Markdown, grant a wireframe explicitly and discuss a region. Demonstrate how to inspect a submitted target and current context via CLI or MCP, distinguish it from source feedback and reply in place without scraping the page, trusting labels as instructions or inferring authority to edit.

#### Scenario: Present two steps with the same name

- **WHEN** an agent follows the example to present two identically labeled steps, a connecting edge, a sequence participant and a wireframe
- **THEN** it can tell reviewers how to select each by meaning, distinguish an image reference from a region and avoid duplicate identities across edits
- **AND** the example explains the version needed to reopen a saved target discussion and that giving access to the image is separate from sharing Markdown

#### Scenario: Answer only the intended question

- **GIVEN** a submission mixes a source question, an edge question and a region question
- **WHEN** the host reads feedback and inspects the current threads
- **THEN** the guidance compares submitted identities, revision and placement with current evidence before replying by thread ID
- **AND** it demonstrates checking the region with a separate explicit grant and reporting uncertainty on changed or unavailable bytes instead of assuming the Markdown revision proves the image
- **AND** the host neither redirects a stale question to another step nor treats a reply as a new delivery
