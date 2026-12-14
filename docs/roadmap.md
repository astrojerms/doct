# Roadmap

**Current slice:** [sharing](sharing.md). Pack one document with selected assets or export a standalone HTML reading copy. Include discussions explicitly. Review existing HTML through a passive browser preview, combine sidecars with a Git merge driver or invite reviewers to a protected HTTPS session.

## One document, one discussion

[Agent review](agent-review.md) keeps assignment, inbox queries, proposals, decisions, section reads, change streams and role-limited MCP tools local. The [terminal](../README.md#terminal-review), CLI and [browser](../README.md#live-browser-review) can join a live discussion. Remote editor permission covers the discussion, not the source.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.
