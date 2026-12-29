## Why

Long passive HTML reports can already be annotated, but the browser disables their outline and flattens structures such as expandable examples. Reviewers need to navigate the authored structure and return to commented passages without enabling active HTML.

## What Changes

- Derive a browser outline from passive HTML headings or an optional curated, same-document navigation list.
- Preserve passive section, callout, caption, and disclosure structure. Reveal a collapsed passage on explicit review navigation.
- Keep comments anchored to exact source bytes and keep Markdown, the review file, CLI and MCP commands, and access permissions unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `presentations`: Add passive HTML navigation and disclosure behavior to live browser reviews.

## Impact

Browser review, passive HTML projection, author guidance, and bundled skill. No authored code, styles, resource loading, SVG rendering, or structural comment targets. [Issue #145](https://github.com/astrojerms/doct/issues/145).
