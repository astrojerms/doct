# Make core review actions recoverable and discoverable

## Why

[Issue #106](https://github.com/astrojerms/doct/issues/106) tracks work
package 1 of the product UX audit. Reviewers can lose an unsaved terminal
draft, cannot consistently start an exact keyboard comment in the browser,
and lack clear first-read recovery and focused CLI help.

## What changes

- Warn before a terminal exit would discard a nonempty comment or reply
  that cannot be recovered. Keep saved draft exit and recovery unchanged.
- Offer the existing exact search-result comment action in ordinary browser
  reviews when authorized. Keep immediate posting and private queuing distinct.
- Show failure and retry in the reading area after the first failed browser
  read. Keep automatic recovery, existing access boundaries, and single-flight reads.
- Add `doct help COMMAND` without changing existing command forms or outputs.

## Capabilities

- Modified: `terminal-review` and `review-experience`.
- Added: `command-help`.

## Impact

Terminal, Web, CLI, focused tests, and user guidance. No storage, permission,
protocol, default, distribution, or package 2 or 3 changes.
