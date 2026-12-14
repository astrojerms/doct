# Share a document and its review

## Why

A reviewer may need a copy to edit offline, a page to read without installing doct, a way to bring two branches of discussion back together or a live invitation for a colleague on another machine. These choices expose different data and grant different powers. Sharing the document alone must not silently disclose the review, and joining a discussion must not grant permission to edit the source.

## What Changes

- **#19:** Pack one local source file, explicitly chosen assets and optionally its discussion in a portable `.doct` archive. Unpack into a new directory. Alternatively, export a self-contained HTML reading copy with optional interactive discussion navigation.
- **#20:** Review existing HTML through a passive browser preview. Anchor selections in the original UTF-8 bytes, not a rewritten page.
- **#21:** Offer an opt-in three-way Git merge driver for discussion sidecars. Keep independent additions and compatible changes; report conflicts without overwriting history.
- **#22:** Keep the unauthenticated loopback default. Require explicit access credentials and direct HTTPS for non-loopback sessions. Enforce reader, commenter and discussion editor permissions for browser, CLI and terminal clients.

## Capabilities

### New Capabilities

- `sharing`: Portable archives, offline reading copies and three-way sidecar merges.

### Modified Capabilities

- `live-review`: HTML selection, listener and origin restrictions, authenticated sessions, guarded writes, authorized event streams and origin-bound client credentials.
- `terminal-review`: Use the authenticated session identity rather than a local display label for protected reviews.

## Impact

The source and version 1 discussion remain separate. Archives and exports are snapshots, not synchronization or access-control mechanisms. The Git driver does not merge the source. There is no hosted account service, upload, remote editor, remote suggestion decision or new remote discussion operation. Clients using authenticated sessions need the new authentication and write guards; existing open loopback reviews need no credentials.
