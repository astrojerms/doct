## MODIFIED Requirements

### Requirement: Adjust terminal reading without changing the review

`doct tui` SHALL default to dark when `theme` is absent, honor explicit `system`, `light` and `dark`, and respect no-color output above any theme. Offer density, theme and view controls in the `:` command palette and explain the keys in `?` help. The optional `density` in personal `settings.json` accepts only `automatic`, `comfortable` or `compact`. In-session choices SHALL NOT rewrite settings or change review data.

#### Scenario: Start without a profile

- **WHEN** a reader opens a Markdown file with no settings or sidecar in a full-color terminal
- **THEN** the terminal starts in rendered Review with automatic width and density on a high-contrast dark surface even if the emulator defaults to light
- **AND** blue and teal accents distinguish structure and navigation, leaving warm marks for discussion, with restrained rules and space around the text
- **AND** automatic density uses comfortable spacing with room and compact spacing in a small window, without creating a review

#### Scenario: Distinguish an omitted theme from a deliberate choice

- **WHEN** a reviewer opens the same document with only a saved reading width, then with explicit `system`, `light` and `dark` in turn
- **THEN** the first opening uses dark, `system` keeps the emulator's foreground and background, and light and dark each set a contrasting foreground and background across both panes, prompts and status bar
- **AND** the saved width applies in every case and the browser's appearance is unaffected

#### Scenario: Compare settings on the same selection

- **GIVEN** saved reading width, theme, resolved visibility and confirmation preferences with no density specified
- **WHEN** the reader selects a passage and uses the palette to cycle density and light, dark and system appearance
- **THEN** the active choices are identifiable, explicit density survives resizing and the same selection remains actionable on return to the document
- **AND** reopening uses the saved settings, defaulting only missing density to automatic; an invalid density is a settings error

#### Scenario: Keep the review legible with fewer colors

- **WHEN** a reviewer selects highlighted code, visits a marked discussion and starts a reply on a terminal with a limited palette
- **THEN** the display uses only supported colors or falls back to monochrome, keeping text readable under the selection and the caret distinct from the active mark

#### Scenario: Suppress color even after a theme change

- **GIVEN** an interactive terminal with a nonempty `NO_COLOR`, `TERM=dumb` or no color support
- **WHEN** a reviewer opens a document with a saved light theme and a granted image, switches to dark and opens the reply composer
- **THEN** doct requests no foreground or background colors and shows the image description and status instead of a color preview
- **AND** spacing, attributes, symbols or labels still distinguish headings, links, code, focus, selection, discussion status and unsent text

## ADDED Requirements

### Requirement: Evaluate the terminal review as readers see it

Visual acceptance SHALL require comparable before and after screenshots of the running `doct tui` in a real terminal emulator, an independent visual review and automated visual regression checks in CI alongside unit and real PTY interaction tests. Capture emulator pixels, not mockups, transcripts or screens reconstructed from text.

#### Scenario: Compare the same design at two sizes

- **GIVEN** disposable copies of `docs/examples/queue.md` and `img/queue.svg` with only synthetic review data
- **WHEN** comparing installed v0.16.0 with the candidate at 80×24 and 128×44 cells
- **THEN** the evidence attached or linked on issue #81 pairs the fresh default, diagram and active discussion at each size under matching terminal settings
- **AND** candidate captures at both sizes cover light, dark and monochrome, all four diagrams, highlighted Go, the table, the granted panel and its ungranted fallback, the active passage and thread, and a reply in progress
- **AND** the evidence identifies the revisions, emulator and version, font, dimensions, color settings, preferences and grants needed to reproduce each view without exposing personal data or credentials

#### Scenario: Catch a regression that leaves the words intact

- **WHEN** a change removes visible focus or shifts content across a pane boundary without changing the underlying text
- **THEN** automated visual comparisons against reviewed narrow and wide views detect the difference even if text and keyboard checks pass
- **AND** an independent reviewer inspects the actual captures for hierarchy, contrast, spacing, clipping and keyboard focus and records the result against the candidate revision
