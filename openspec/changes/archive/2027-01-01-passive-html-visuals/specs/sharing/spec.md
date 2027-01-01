## MODIFIED Requirements

### Requirement: Grant local images for one reading session or export

For Markdown or HTML, `serve`, in-place `present` and `resume`, and `export --html` SHALL accept repeated `--asset RELATIVE` grants for PNG, JPEG, and passive SVG. Resolve only granted portable regular files beneath the document directory without following links. Check all grants before announcing readiness or publishing. Bound file count, total bytes, decoded dimensions, vector complexity, and repeated output. HTML previews SHALL embed validated images, not author URLs.

#### Scenario: Keep an HTML reading copy self-contained

- **GIVEN** an HTML report with captioned images and one explicitly granted passive local image
- **WHEN** the author exports the report with that grant and opens only the export offline
- **THEN** the granted image and captions are visible without network or filesystem requests from the preview
- **AND** an ungranted reference retains only its description and caption
