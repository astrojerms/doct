# Rich document design

## One document, several reading surfaces

A drawing is a view of ordinary Markdown, not a replacement document. Build on the Goldmark block boundaries and mapped source runs already used by the browser and terminal. Recognize Mermaid and code languages from fenced blocks, not by scanning arbitrary text for opening backticks. Support tilde fences, indentation and CRLF. Don't change document bytes, revision, anchors, discussion storage or what `doct read` returns.

Use the same passive Markdown preview for live reading (including workspace documents), presentations and standalone HTML. Only a single-file host can grant images. Do not add visual rendering to source-only responses, search, command output or the terminal. Keep HTML input and discussion Markdown on their existing restricted paths. No feature is enabled by a field supplied in a sidecar.

## Draw a known subset, or show the source

Parse one fenced example into typed elements and relationships before layout. Keep diagram-local identifiers separate from displayed labels; resolve a repeated identifier in its own diagram, not by label, order on screen or coordinates. Keep source evidence for the statements and references, including repeated relationships. This makes it possible to reason about the drawn objects later without introducing visual targets or a new anchor contract now.

- For `flowchart` and `graph`, recognize direction, shaped and quoted nodes, directed chains, branches, edge labels and cycles. Lay out connected steps along the declared axis and route returns so branches and direction remain visible.
- For `sequenceDiagram`, retain declaration and first-use order, aliases, arrow variants, notes and activations. Allow vertical room for each event and its label.
- For `stateDiagram` and `stateDiagram-v2`, distinguish entry from exit and retain named states, transitions, labels and cycles.
- For `erDiagram`, keep entity fields, types and keys together. Show relationship text and the cardinality at each end, not just a line between boxes.

Accept ordinary whitespace and comments, not configuration directives disguised as comments. Parse the entire block. A recognized prefix is insufficient: malformed or unsupported statements, unsafe features and ambiguous constructs must not disappear from an apparently complete diagram. Document the supported syntax with runnable examples. Do not attempt full Mermaid compatibility, D2, data charts, OpenAPI or math.

Use bounded deterministic Go layout and emit only trusted shapes, lines and escaped text. Never copy user markup, event attributes, links, CSS, external references or arbitrary identifiers into the page. Keep drawings independent even when several reuse the same names. A JavaScript diagram runtime would add execution and isolation problems to every reading copy. An opaque picture alone loses semantic identity. The [alternatives considered for #69](https://github.com/astrojerms/doct/issues/69#issuecomment-7749748924) also need a newer toolchain. Keep Go 1.25 and no runtime downloads.

Check input and complexity before expensive work, including statement and element counts, label lengths, layout dimensions and repeated output. Avoid unbounded recursion or expanding all paths through a cycle. Budget added markup across the document as well as per block, including token spans and repeated images. Fail back to mapped text or image descriptions before publishing any partial result. Limits on enhancement must not truncate the underlying document. Test boundaries, not just successful examples.

## Follow the source

Give a drawing an accessible name and description and provide a keyboard-operable source view adjacent to it. Keep the source visible by default when no drawing can be trusted. Keep graphics and generated UI outside mapped runs. Syntax coloring splits exact runs using a bounded lexer and a fixed set of language aliases and styles, never the author's class names. Unknown languages and exhausted budgets need only escaped plain code.

Preserve the original byte start of each mapped text segment. Browser newline handling, UTF-16 positions, tabs, hidden Markdown, escaping and combining characters must not shift later offsets. Use the existing selection endpoints and source slice, not concatenated token text or a search for a label. Preserve source mapping in tables too. Update live and exported mark projection together: retain token styling, expose the relevant source before focusing or scrolling to a match, and preserve the distinction between an unavailable endpoint and a collapsed passage. Keep draft, reattachment, search, deep-link and refresh behavior tied to the displayed snapshot.

Keep headers associated with their columns and give large blocks their own reachable overflow rather than widening the page. Test long labels, empty cells, light and dark backgrounds, focus, marks and narrow layouts. The terminal uses the existing preformatted text and cell layout with diagram kind and image descriptions. Neutralize terminal controls, leave generated labels unmapped and keep the original reference available in raw mode. Neither terminal graphics nor a file read is needed.

## Grant bytes, not a directory

Use repeatable `--asset RELATIVE` for `serve PATH`, `present FILE`, `resume REVIEW_ID` on in-place files and `export PATH --html`. Resolve from the verified document directory, never the working directory for stdin. Reject grants for workspaces, stdin, temporary copies and managed presentations. No grant is stored in presentation metadata, Markdown, a sidecar or the v1 archive inventory. `pack` selects files for transport; `unpack` restores files, not permission to view them. Regrant at the destination or on a later launch.

Reuse portable path rules and checked directory and file identities. Reject links, escapes, reserved storage, source, review and credential aliases and unsafe or excessive explicit inputs before publishing a listener or output. Document-only export must not load discussion data. Bound individual and total reads, decoded dimensions and complexity. Verify PNG and JPEG content and allow only a positive subset of passive SVG suitable for wireframes. Reject resource references, scripts, animation, foreign content and arbitrary styling. Never insert supplied SVG markup into the document tree, even after validation. Treat supplied images as isolated encoded image data, unlike geometry generated by doct.

Snapshot the accepted bytes at admission. An image destination can select a matching grant but cannot trigger filesystem or network access. Match only supported local references, never URLs, raw HTML, comments or ordinary links. Include only referenced permitted images. If unavailable, use the description or a neutral unavailable cue, not an inferred path. Replacing the original image cannot replace the snapshot. No file-serving route, path discovery or implicit rescan on source refresh. Keep access checks ahead of disclosure and restrict any content policy change to the required image source, not scripts, frames or network destinations. Avoid exposing paths, credentials or image content in diagnostics.

## Evidence

Use a real authored design and compare the live browser, file export and a resized text terminal. Inspect the resulting source bytes and saved review with another client. Move the archive away from its origin, check with and without explicit grants and count actual external requests on hostile input. Verify protected, workspace and source-only isolation separately from visual inspection.