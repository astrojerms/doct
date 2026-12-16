# Read a design offline

## Why

A reviewer should be able to trace a request through a design, compare examples and see the proposed screen without installing a diagram tool or giving the document access to local files. The same Markdown should work in a presentation, an ordinary editor and a text terminal. See [#69](https://github.com/astrojerms/doct/issues/69).

## What Changes

- Draw four common families of Mermaid diagrams in browser reviews and standalone HTML. Keep the source beside each drawing and show it instead of an incomplete or unsafe preview.
- Highlight fenced examples, keep tables readable in narrow windows and preserve exact source passages for discussion. Show diagram source and image descriptions in text terminals.
- Let the host name individual local images for a file review, presentation or export. A recipient can unpack selected assets elsewhere and explicitly choose which to display. No directory sharing or automatic grants.
- Teach the optional doct skill and reading guide to present a worked design with these features.

## Capabilities

### New Capabilities

- `rich-documents`: Offline diagrams, code and tables with accessible source, safe fallbacks and text-only reading.

### Modified Capabilities

- `sharing`: Explicit image selection, passive formats and portable offline reading copies.
- `live-review`: Single-document image access and source selection in richer previews.
- `presentations`: Launch and resume a file presentation with freshly selected images.

## Impact

Change the Markdown preview, terminal, browser, HTML export, command options and related examples and tests. Keep Go 1.25, ordinary Markdown, the existing review and archive formats, and current authorization boundaries. No new runtime, network service, diagram editor, visual annotation format, terminal graphics requirement or other diagram language.