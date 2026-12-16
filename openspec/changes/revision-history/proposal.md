# Edit Markdown and return to an earlier design

## Why

A reviewer can already ask about a diagram, propose a correction or open an external editor. But a content digest can't show yesterday's design or recover the file it described. A writer should be able to correct a paragraph in doct, compare two designs and bring back one without discarding a teammate's newer work or reversing a discussion decision. See [#71](https://github.com/astrojerms/doct/issues/71).

## What Changes

- Edit ordinary Markdown from the keyboard on a trusted local path. Review the change before saving and compare a conflicting external save without losing the draft.
- Keep private, explicit checkpoints of exact Markdown and referenced, deliberately granted images. List, inspect and compare them with each other or with the file on disk.
- Review source changes, passive before/after illustrations and placement of today's visible discussions in the terminal and a standalone browser comparison.
- Preview a Markdown-only restore, stop without writing or confirm that exact choice. Preserve prior versions, external assets and the current review.

## Capabilities

### New Capabilities

- `revision-history`: Local version choices, capture lifecycle, inspection, comparison, restore and conflict resolution.

### Modified Capabilities

- `local-review`: Distinguish message correction from guarded source replacement and protect private storage.
- `terminal-review`, `review-experience`: Keyboard correction, comparison, confirmation and recovery from competing changes.
- `rich-documents`, `artifact-discussions`: Compare drawings and images and distinguish moved targets from unplaced discussions.
- `sharing`, `live-review`, `agent-review`, `presentations`, `workspaces`: Keep private history, file grants and source editing separate from existing sharing and review permissions.

## Impact

Change local commands, terminal interaction, file handling, comparison rendering, documentation and tests. Keep the existing review formats, Markdown revisions, external-editor handoff and suggestion decisions. No automatic recording of browsing or every external save, remote editor, history service, asset rollback, discussion backup, Git dependency, synchronization or simultaneous editing.
