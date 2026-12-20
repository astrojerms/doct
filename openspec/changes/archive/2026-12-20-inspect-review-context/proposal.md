## Why

Reviewers should be able to scan workspace documents and results without decoding IDs, verify a precise target when needed, and tell whether an active name or setting follows them to another review or client.

## What changes

- Lead browser workspace documents and results with paths and readable context; let reviewers inspect exact target evidence without opening the result.
- Explain local display names, signed-in accounts, settings scope, and optional confirmations where reviewers use them in the browser and terminal.
- Document how to identify local and live CLI identity and distinguish a command target from a shared link.

## Capabilities

- `workspaces`: Readable result rows and deliberate target inspection.
- `review-experience`: Point-of-use identity and settings guidance.

## Impact

No changes to matching, links, bookmarks, access checks, identity precedence, persistence, defaults, or CLI contracts. Browser inspection uses evidence already returned for the authorized row.
