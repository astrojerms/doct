# Roadmap

**Current slice:** [agent review](agent-review.md). Assign a discussion, query an inbox, propose an exact edit and inspect it before acceptance. Read selected sections, follow changes as JSON or connect a role-limited MCP client to one local file. Continue to discuss the same passages in the [terminal](../README.md#terminal-review) or [browser](../README.md#live-browser-review).

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.

## Candidate increment

**Sharing.** Export standalone sanitized HTML with explicit control over inclusion of discussions. Explore annotating existing HTML separately: its source mapping and trust boundaries differ from Markdown's. This is a candidate for an OpenSpec change, not a release commitment.
