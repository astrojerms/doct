# Tasks

## 1. Interactive review

- [x] 1.1 Add `doct tui` with path and session targets, display authors, keyboard help, pane navigation and local editor handoff.
- [x] 1.2 Render safe Markdown and raw source, mapping visual selection and highlights across wrapping, Unicode, tabs and formatting. Test exact byte ranges and unsupported endpoints.
- [x] 1.3 Support highlights, comments, replies and status changes through the shared session. Test focus, resizing, draft recovery and stale targets.
- [x] 1.4 Refresh on local and live changes and reconnect without replaying writes. Bind URL actions to the displayed server instance.

## 2. Acceptance

- [x] 2.1 Exercise the binary in a pseudo-terminal offline and by URL. Check persistence independently and cover live updates and reconnection.
- [x] 2.2 Document startup, keys, selection limits, editor arguments and recovery after stale or uncertain writes.
- [x] 2.3 Validate the combined change with Go checks, end-to-end tests and strict OpenSpec validation.
