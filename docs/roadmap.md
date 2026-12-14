# Roadmap

**Current slice:** [live browser review](../README.md#live-browser-review). Discuss rendered Markdown in the margin while a CLI client reads and replies over HTTP. External edits and discussion changes update the page. The [offline CLI](../README.md#try-a-review) still works on the same files without a server.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. Keep testing exact round trips as coverage expands. Terminal cells need their own mapping for wrapping, tabs and glyph widths; decline ambiguous boundaries rather than silently rounding them.

## Candidate increments

These are candidates for incremental OpenSpec changes, not a release schedule or guaranteed interfaces.

1. **Terminal review.** Navigate and reply from the keyboard, both offline and connected to the server. Review an actual doct proposal across browser and TUI to check selection agreement.
2. **Agent suggestions.** Propose a revision-bound edit via JSON. Let a reviewer inspect, accept, or reject it; demonstrate that a concurrent human edit survives a stale acceptance.
3. **Sharing.** Export standalone sanitized HTML with explicit control over inclusion of discussions. Explore annotating existing HTML separately: its source mapping and trust boundaries differ from Markdown's.
