# Design

## Context

A terminal has rows and columns, not DOM selection offsets. A wide glyph can occupy two columns, a combining mark none, and one tab can fill several. A window resize can move a word without changing the Markdown at all. Conversely, a new server can show identical bytes at the same URL for a different review.

## Decisions

- Use a Bubble Tea event loop for input, resize, editor handoff and asynchronous session results. Keep the document cursor, active thread ID, selection and draft in the client, not in the shared review. Separate document and discussion scrolling so a long reply does not displace the passage under review.
- Reuse the Markdown renderer's source mappings rather than parsing a second dialect or searching for visible words. Lay out grapheme clusters and tabs with display widths separate from their source byte intervals. Raw mode exposes Markdown syntax. Decorations and uncertain transformations cannot establish selection boundaries. Sanitize terminal controls in *both* modes and in all review and diagnostic text.
- Treat selection endpoints as inclusive cells but store the interval from the earlier cell's byte start to the later cell's exclusive byte end. Slice the original snapshot, not the terminal rows. A wrap adds no bytes; crossing a real line ending preserves its original spelling. Only attached locations can drive passage highlighting and navigation.
- Route both paths and URLs through the existing session operations. Watch notifications invalidate a snapshot; they are not new messages to append. Refresh on reconnect, guard every mutation with the displayed revision and, for URLs, the server instance. Keep drafts separate from their targets so a stale draft can be recovered without silently changing its destination. Never replay a mutation after an uncertain response.
- Invoke the user's editor directly for local files only. Supply a line number and an absolute file path as arguments, not shell input. Give the editor the terminal, restore the review on return and read the saved document through the usual session path.

## Risks / Trade-offs

Terminal emulators can disagree about glyph widths. Byte ranges do not depend on reading back screen columns. A rendered selection can include intervening hidden syntax; raw mode lets the reviewer inspect the source. Editors must support the documented argument convention. Reconnecting can skip intermediate updates and a revision cannot guard against concurrent replies; the existing sidecar remains authoritative.
