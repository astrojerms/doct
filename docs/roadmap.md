# Roadmap

**Current slice:** [terminal review](../README.md#terminal-review). Navigate Markdown, select a passage and follow its discussion from the keyboard. Work offline or share a [live browser review](../README.md#live-browser-review) with people and [CLI clients](../README.md#review-commands). Saved edits and discussion changes update both interactive views.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.

## Candidate increments

These are candidates for incremental OpenSpec changes, not a release schedule or guaranteed interfaces.

1. **Agent suggestions.** Propose a revision-bound edit via JSON. Let a reviewer inspect, accept, or reject it; demonstrate that a concurrent human edit survives a stale acceptance.
2. **Sharing.** Export standalone sanitized HTML with explicit control over inclusion of discussions. Explore annotating existing HTML separately: its source mapping and trust boundaries differ from Markdown's.
