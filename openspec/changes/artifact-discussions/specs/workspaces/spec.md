## ADDED Requirements

### Requirement: Keep artifact targets within the selected document

Workspace browser, terminal, CLI and MCP SHALL support artifact discovery, inspection, comments and replies within each authorized document. Bind them to its ID, revision and existing operation guards. Workspace scope SHALL NOT authorize image reads, image grants or region creation. Keep saved regions inspectable as unverified in the absence of image evidence.

#### Scenario: Distinguish identical drawings across reviews

- **GIVEN** two documents with identical drawings, only one within a reader's scope
- **WHEN** the reader lists artifacts via `doc ID artifacts` or the workspace MCP `artifacts` tool and tries the other ID directly
- **THEN** only the allowed document's inventory is accessible and neither call allows commenting
- **AND** a permitted comment on that drawing cannot be sent to a different binding by switching documents

#### Scenario: Follow an existing region from the inbox

- **GIVEN** an assigned region discussion created outside the workspace and an image stored beside the Markdown
- **WHEN** a commenter opens the result and replies
- **THEN** the document, original rectangle and uncertainty are visible, no image is read and the reply stays on that thread
