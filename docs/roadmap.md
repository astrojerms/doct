# Roadmap

**Current slice:** `doct read [--json] PATH` reads a local Markdown snapshot. It does not create review data. The steps below are candidates for incremental OpenSpec changes, not a release schedule or guaranteed interfaces.

## Next: prove selections and relocation

Before committing to persisted anchors or API coordinates, build a small, labeled set of Markdown examples. Record the intended passage and expected result after each edit **before** comparing algorithms.

1. **Round-trip selections.** Try UTF-8 byte ranges in the source and compare them with offsets in rendered text. Map browser DOM text offsets (UTF-16 code units) and terminal display cells to source and back. Include composed and decomposed accents, joined emoji, wide characters, tabs, CRLF, and multiline selections spanning emphasis, links, and escaped characters. Check both the highlighted text and the exact source boundaries. Record where the mapping is not unique or would split a grapheme; don't silently round to a different selection.
2. **Replay external edits.** Compare position alone with revision-aware diff mapping and exact quotes plus surrounding context. Insert text above a passage, move a section, duplicate a paragraph, rewrite a quote, and delete the original while leaving an identical quote elsewhere. Include cases where the previous revision is unavailable. A surviving match alone is not proof of identity.
3. **Evaluate safety.** Count correct placements, wrong placements, ambiguous matches, and lost targets separately. Require zero silent wrong placements on the fixtures and successful round trips for supported selections. Report coverage too: detaching everything is not success. On uncertainty, preserve the thread and original quote for manual review.

Use the results to choose supported selections, coordinate units, evidence to store, and when to decline relocation. Record the trade-offs in a decision record and carry the examples into regression tests before stabilizing the sidecar schema or client contracts.

## Then: useful increments

1. **Local discussions.** Attach a comment, reopen the file, and find it again without changing Markdown. Add relocation and manual reattachment, then replies, resolution, and reopening through the CLI and JSON.
2. **Live browser review.** Serve a document locally over HTTP. Select rendered text, review threads in the margin, and see another client's reply or an external save via SSE. Exercise reconnects and stale writes.
3. **Terminal review.** Navigate and reply from the keyboard, both offline and connected to the server. Review an actual doct proposal across browser and TUI to check selection agreement.
4. **Agent suggestions.** Propose a revision-bound edit via JSON. Let a reviewer inspect, accept, or reject it; demonstrate that a concurrent human edit survives a stale acceptance.
5. **Sharing.** Export standalone sanitized HTML with explicit control over inclusion of discussions. Explore annotating existing HTML separately: its source mapping and trust boundaries differ from Markdown's.
