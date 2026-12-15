# Read and discuss a long design in the terminal

## Why

A long design is hard to follow when headings look alike, prose breaks mid-word and a narrow discussion crowds out the document. A reviewer should be able to give either pane more room, return to the exact passage and finish a multiline reply without losing their place. See [#68](https://github.com/astrojerms/doct/issues/68).

## What Changes

- Give rendered Markdown a readable line length, distinct heading levels, space between blocks, aligned tables and indented code. Offer automatic, comfortable and compact density with readable light, dark and system appearance.
- Offer Reader for the document, Review for both panes where they fit and Focus for the discussion. Follow gutter marks to quotes and read messages by author and time, with technical IDs available on demand.
- Switch views and edit multiline messages by keyboard without submitting by accident. Preserve raw source, exact selections and draft targets across reflow.

## Capabilities

### Modified Capabilities

- `terminal-review`: Responsive panes, typography, gutter navigation and byte-exact selection across layout changes.
- `review-experience`: Terminal preferences, discussion details, keyboard navigation and multiline composition.

## Impact

Change the interactive terminal, personal reading options, help, examples and tests. Keep the existing local, live, workspace and presentation review paths. No new document format, rendering service, browser behavior, shared storage, network operation or permission. Syntax highlighting, diagrams and embedded assets are separate work.
