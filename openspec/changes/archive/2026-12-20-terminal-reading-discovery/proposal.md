# Make terminal reading and preferences discoverable

## Why

Long documents, discussions, and reply drafts take many single-line key presses to read in a small terminal. In that same space, secondary hints can displace the command palette and quit, and searching the palette for `settings` doesn't surface the existing reading preferences.

## What changes

- Add Page Up and Page Down to move a screenful in the focused document or discussion and within a multiline draft.
- Prioritize paging, palette, quit, and in-draft navigation hints at 52×16 and 80×24 without hiding prompts or the caret.
- Match `settings` and `preferences` to existing, applicable palette actions without a new settings surface.

Existing keys, draft and thread targeting, session versus saved preferences, and permission checks stay unchanged. See [issue #108](https://github.com/astrojerms/doct/issues/108).
