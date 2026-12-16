# Read and review an illustrated design in the terminal

## Why

In the [stalled-job design](https://github.com/astrojerms/doct/blob/41da415b6f409d9e03ce5dc257f54160e1b21631/docs/examples/queue.md), two steps say “Check” and two branches lead to opposite outcomes. Reviewers should be able to follow the decision, compare the Go guard and discuss the right step without interpreting Mermaid source or changing clients. See [#81](https://github.com/astrojerms/doct/issues/81).

## What Changes

- Start `doct tui` with a dark reading surface, clear section hierarchy, a compact focus and connection bar and distinct discussion cards. Honor explicit preferences and keep reduced-color and monochrome paths usable.
- Set off quotations, links, tables and syntax-highlighted code. Draw the four supported Mermaid families with Unicode cells. Keep exact Markdown one key away and explain when a preview cannot be drawn.
- Offer optional inline thumbnails from explicitly granted local image snapshots. Keep descriptions and discussion actions available without a thumbnail.
- Compare real terminal screenshots with the installed v0.16.0 baseline and add visual regression checks alongside keyboard and live-client tests.

## Capabilities

### Modified Capabilities

- `terminal-review`: Reading hierarchy, pane focus, contextual keyboard controls and the active passage, conversation and draft.
- `rich-documents`: Terminal code, diagrams, image previews, source access and fallbacks.
- `artifact-discussions`: Keep typed selections and image evidence independent of terminal previews.
- `review-experience`: Terminal appearance preferences and visual acceptance evidence.

## Impact

Change terminal presentation, help, examples and test coverage. Reuse existing Markdown, artifact and image admission rules. No new diagram language, remote image delivery, graphics protocol, permission, review format, client API or compatibility guarantee. The browser, CLI and MCP continue to see the same review.
