## ADDED Requirements

### Requirement: Preview technical artifacts without executing them

Recognized technical fences SHALL render offline, with accessible labels, exact source, bounded work and no new file reads. Render the supported whole model or keep readable source. The same preview and source rules SHALL apply in standalone comparisons.

#### Scenario: Read the same technical evidence at different widths

- **WHEN** a review includes flat D2, supported display math, CSV/JSON bar charts and OpenAPI JSON operations with examples
- **THEN** the browser and standalone HTML show the diagram, formatted equations, labeled numerical bars and operation examples without external services
- **AND** a narrow terminal retains understandable labels, exact source, available targets and access to surrounding prose

#### Scenario: Fall back without hiding valid neighboring content

- **GIVEN** unsupported D2, malformed math, excessive charts, an API reference or external example, and an ungranted wireframe beside valid artifacts
- **WHEN** a reviewer opens the browser, terminal or offline comparison
- **THEN** unsupported previews identify why the source or description is shown, and no partial selectable model is manufactured
- **AND** subsequent prose and valid artifacts remain reachable, with no new network requests, local reads or processes
