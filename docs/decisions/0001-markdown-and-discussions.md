# ADR 0001: Keep Markdown authoritative and discussions in a JSON sidecar

**Status:** Accepted direction. The current reader does not create or require a sidecar.

## Context

A design document should work in an ordinary editor, Git diff, or Markdown renderer before, during, and after review. A thread needs to retain replies and the passage under discussion even when an external edit removes that passage.

## Decision

The original Markdown file is authoritative for document content. Store review data in a separate, human-readable JSON file alongside it. Comments, replies, and changes of thread status belong there, not in the source. Suggestions remain proposals until explicitly applied. A stored quote is evidence of what was reviewed, never a replacement for current source text.

Prefer stable identifiers and deterministic formatting so a reviewer can inspect changes in Git. Keep transient view state such as the selected thread out of shared files.

## Alternatives

- Inline markers or a Markdown extension would keep everything in one file but change the source merely to comment, complicate rendering, and risk losing history when a passage is deleted.
- A database or hosted service as the primary store would simplify some multi-user updates but make a review harder to inspect, copy, and version alongside the document.

## Consequences

Markdown can travel alone. Sharing a review means carrying both files, including quotes that may disclose text since removed from the document. Renames can separate the pair, and concurrent JSON edits can still conflict. Readable diffs do not solve merging or make a two-file update atomic.

This decision does not fix filenames, document identity across moves, schema versions, merge rules, or anchor encoding. The [selection and relocation experiments](../roadmap.md#next-prove-selections-and-relocation) inform what evidence the sidecar needs to retain.
