## Why

After an edit, a reviewer can see that a text thread is unplaced but not which copies of its quote survive. Trying a write to discover byte starts risks moving a discussion to the wrong passage and shows at most eight starts.

## What changes

- Let reviewers inspect exact occurrences of the thread's current anchor quote with surrounding source before choosing whether to reattach. Include overlapping matches and provide a way to continue beyond one page.
- Add `doct reattach-candidates PATH ID [--json]` for local files and supported session URLs. Show the reviewed revision and half-open UTF-8 byte ranges. Use the existing `reattach` command with explicit revision for acceptance.
- Open a preview from the browser's existing **Reattach** action. Preserve manual selection, including selecting a replacement before opening the preview.

## Impact

Use only the visible discussion and source from one authorized snapshot. No changes to automatic placement, artifacts, permissions, storage, search, or existing reattachment diagnostics. A unique occurrence is a candidate, not proof of identity.
