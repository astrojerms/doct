## Context

Single-file review can already display existing HTML through a passive preview. A presentation also manages a bound source and sidecar, a private draft queue, and durable delivery. The change extends those presentation behaviors to HTML without giving authored content new capabilities.

## Decisions

### Identify the format by the source path

For file input, admit `.md`, `.markdown`, `.html`, and `.htm` case-insensitively. Keep the original in-place path. Managed sources and promotion destinations use `review.md` or `review.html` and the corresponding adjacent sidecar. Both HTML extensions map to `review.html` for this purpose. Never normalize the file contents, insert markup, or convert formats. Stdin and the built-in demo use `review.md`.

Reuse the existing session registry, directory and file checks, locks, and binding to the sidecar's document ID. Promotion publishes the complete byte-identical pair before rebinding. Cleanup can remove only the verified inactive, archived temporary pair. Do not add a format field to the sidecar, registry, or wire protocol. Existing Markdown registrations and saved reviews remain valid.

### Reuse passive rendering and byte selections

Load the document with the format belonging to the bound source. In the browser, map selectable rendered text back to the exact HTML source bytes. In the terminal, keep ordinary source passage review available. The bound presentation uses the same queues and submission endpoint as Markdown. Live readers can read the original source, including parts not displayed in the preview. The preview doesn't run scripts or widgets, honor authored CSS, or automatically load resources. Reject asset grants on HTML and leave structured targets, design questions, and source edits out of HTML presentations.

### Deliver feedback and replies through existing routes

For a selected passage, deliver the original UTF-8 range, quote (including intervening tags), event revision, and IDs. Don't run a Markdown outline over HTML. Section metadata can be absent. If current placement cannot be verified, keep the original evidence and report the uncertainty rather than picking a repeated quote. Inspect the exact thread before replying with its revision and guard through bound commenter MCP. A separately authorized guarded local CLI reply can also target an HTML file and its adjacent review, but doesn't bind the presentation ID. A reply doesn't edit the source or submit another round.

## Alternatives considered

- **Convert HTML to Markdown:** changes the reviewed bytes, invalidates offsets, and obscures the original passage.
- **Serve the HTML page as authored:** gives the document control of presentation behavior and resource loads. The passive preview already meets the report use case.
- **Add a new format field or stdin switch:** unnecessary for existing disk formats and incompatible with the goal of leaving Markdown stdin and wire contracts unchanged.
