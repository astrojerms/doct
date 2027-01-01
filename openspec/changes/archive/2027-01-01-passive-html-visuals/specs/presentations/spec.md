## MODIFIED Requirements

### Requirement: Renew image grants on each presentation launch

`present` and `resume` SHALL scope image grants to the current listener and the bound in-place Markdown or HTML file's directory. Never save grants or image payloads in the registration or review, include them in readiness output or inherit them on resume. Reject grants for managed copies. Invalid grants SHALL NOT start a listener or change the presentation's registration.

#### Scenario: Grant a local image to an HTML presentation

- **GIVEN** an HTML report in place that references `img/worker.svg`, a second local image, and a remote image
- **WHEN** the host presents it over protected HTTPS with only `--asset img/worker.svg`
- **THEN** an authorized reader sees that validated image and captions, without any request for the authored URLs or transfer of the ungranted image
- **AND** resuming without grants shows the text descriptions instead of the granted image without changing the review ID or source revision

### Requirement: Navigate passive HTML without changing inline anchors

The browser SHALL preserve existing passive navigation and disclosures. It SHALL render only validated passive SVG images rather than inline authored SVG markup. It SHALL honor only fixed doct layout options for a wide figure, a callout, or columns that stack on narrow screens, without applying authored CSS.

#### Scenario: Read an illustrated report without changing source evidence

- **GIVEN** a report with a supported inline SVG, an unsupported inline SVG, and a caption followed by a commentable paragraph
- **WHEN** a reviewer opens it on a narrow screen
- **THEN** the supported SVG appears as a responsive passive image, the unsupported diagram does not execute or load, and its caption remains readable
- **AND** a comment on the following paragraph keeps the original HTML byte range and revision; SVG glyphs are not selectable passage evidence
