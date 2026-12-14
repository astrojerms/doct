# Return to a long review

## Why

A reviewer returning to a long document wants to find open questions assigned to them, read the latest reply and finish a response. Scrolling from the beginning, losing a draft on exit or opening a different discussion after a refresh can make that difficult or unsafe.

## What Changes

- **#43:** Search one document and its current discussion, combine filters and navigate results, headings and unread threads. Make search and outline available to agents without exposing anyone's read state.
- **#44:** Keep overlapping discussions reachable, align and collapse browser cards, offer keyboard commands and a palette, and support small screens and narrow terminals. Exercise real reviews in Chromium, Firefox and WebKit; check Safari separately.
- **#45:** Remember reading preferences, preserve unfinished local and open comments and replies for deliberate recovery, keep protected drafts in memory only and display discussion Markdown safely.

## Capabilities

### New Capabilities

- `review-experience`: Shared discovery, interactive reading, user defaults and private continuity across review clients.

### Modified Capabilities

- `agent-review`: Add read-only MCP search; allow author as a search filter without letting tools change the launch identity.
- `live-review`: Clarify inert formatted discussion display and guard interactive posts against a replaced review.
- `sharing`: Render current discussion Markdown passively in an opt-in reading copy without exporting personal state.

## Impact

Adds a CLI command and a read-only MCP tool. Browser and terminal profiles are independent. Neither reading nor saving personal state initializes, changes or upgrades a review. Version 1 and 2, exact source coordinates, protected permissions and existing write guards remain in force. No cross-document search, synchronized receipts, remote source edits, account service or new sharing format.
