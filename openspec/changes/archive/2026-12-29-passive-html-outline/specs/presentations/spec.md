## ADDED Requirements

### Requirement: Navigate passive HTML without changing inline anchors

The live browser SHALL offer Outline for passive HTML and preserve safe section, aside, figure, caption, and native disclosure elements. Author navigation, headings, and disclosure state SHALL NOT identify comment placement or grant access. Doct SHALL continue to render the document without authored code, styles, inline SVG, or external resources.

#### Scenario: Prefer the authored outline and fall back to headings

- **GIVEN** an HTML report with headings and a `nav` marked `data-doct-outline`
- **WHEN** a reviewer opens Outline
- **THEN** valid same-document entries retain the authored labels and order without rendering a second copy of the menu
- **AND** off-document links, missing targets, and non-unique target identifiers do not produce destinations; when no entries qualify, use the rendered headings
- **AND** activating an entry focuses its destination and leaves the review unchanged

#### Scenario: Restore a collapsed passage by explicit navigation

- **GIVEN** a reviewer queues feedback on the second occurrence of text across inline markup in a native disclosure and sends it
- **WHEN** the reviewer collapses the disclosure and jumps to that attached passage from a thread or search result
- **THEN** the browser expands its containing disclosures and reveals the exact occurrence
- **AND** same-revision refreshes preserve disclosure choices without changing the exact source quote, revision, or range of the comment
- **AND** ambiguous placement after a source edit remains unplaced rather than falling back to an outline entry or another occurrence
