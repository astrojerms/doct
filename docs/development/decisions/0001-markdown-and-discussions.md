# ADR 0001: Keep Markdown authoritative and discussions in a JSON sidecar

**Status:** Accepted direction. Reading the source alone didn't require or
create a sidecar when this decision was made. It still doesn't.

**Current implementation:** The [review store](../architecture.md#current-boundary)
uses `PATH.doct.json` by default. An explicitly selected [workspace](../architecture.md#workspace-boundary)
can also keep reviews in a project directory. For version and file handling
rules, see [storage and safety](../../reference/storage.md#storage-and-safety).

## Context

A design document should work in an ordinary editor, Git diff, or Markdown renderer before, during, and after review. A thread needs to retain replies and the passage under discussion even when an external edit removes that passage.

## Decision

The original Markdown file is authoritative for document content. Store review
data in a separate, human-readable JSON file alongside it.

- Put comments, replies, and changes of thread status in the sidecar, not in
  the source.
- Keep suggestions as proposals until someone explicitly applies them.
- Treat the stored quote as evidence of what was reviewed, never a replacement
  for current source text.

Prefer stable identifiers and deterministic formatting so a reviewer can inspect changes in Git. Keep transient view state such as the selected thread out of shared files.

## Alternatives

- Inline markers or a Markdown extension would keep everything in one file but change the source merely to comment, complicate rendering, and risk losing history when a passage is deleted.
- A database or hosted service as the primary store would simplify some multi-user updates but make a review harder to inspect, copy, and version alongside the document.

## Consequences

Markdown can travel alone. Sharing a review means carrying both files,
including quotes that may disclose text since removed from the document.

Renames can separate the pair, and concurrent JSON edits can still conflict.
Readable diffs don't solve merging or make a two-file update atomic.

This decision does not fix filenames, document identity across moves, schema versions, merge rules, or anchor encoding. The [selection and relocation experiments](../roadmap.md#selections-and-relocation) inform what evidence the sidecar needs to retain.
