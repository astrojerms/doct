## Why

An interview report can use HTML for its document structure, but a reviewer has to leave the presentation workflow to discuss it. Converting the report to Markdown would change the exact source the reviewer and agent need to refer to.

## What changes

- Present one local UTF-8 `.html` or `.htm` file through the same foreground listener, browser and terminal queues, and CLI and bound MCP feedback as Markdown.
- Keep the exact bytes and HTML format for in-place review, managed copies, resume, and promotion. Keep scratch cleanup tied to the verified pair.
- Let reviewers comment on a specific occurrence in an HTML passage. Deliver the exact original quote, UTF-8 range, revision, and thread ID so the agent can inspect and reply without guessing placement.
- Document the interview report workflow, the full source live reviewers can read, and the limits of passive HTML review.

## Impact

See [issue #139](https://github.com/astrojerms/doct/issues/139). The `presentations` and `local-review` contracts change; existing Markdown presentations, sidecar formats, and wire fields do not. Stdin and `demo` remain Markdown. No HTML assets, scripts, authored CSS, widgets, structured targets, stdin format switch, or HTTP source editing are introduced. No release is part of this change.
