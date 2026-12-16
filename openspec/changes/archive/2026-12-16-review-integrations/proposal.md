# Follow one discussion from Vim or a GitHub pull request

## Why

A reviewer reading Markdown in an editor should be able to answer a question and get back to the exact passage. A teammate on GitHub needs enough information to find that conversation, not a public copy of the review. Neither should have to build doct to get started on a Mac. See [#73](https://github.com/astrojerms/doct/issues/73).

## What Changes

- From an open Markdown file in Vim, find a discussion, read it, send a guarded reply and return to the verified source position. Distinguish a moved passage from a missing or uncertain one.
- Print one copyable thread reference. The reviewer chooses whether and where to post it. A teammate follows it against a separately obtained local review. No uploads, credentials, remote lookup or authority in the reference.
- Offer checksummed prebuilt releases for Apple silicon and Intel Macs, directly and via Homebrew. Verify the running version, an upgrade with existing discussions and safe refusal of newer formats.

## Capabilities

### New Capabilities

- `review-integrations`: Review from Vim and exchange one discussion reference through a GitHub pull request.
- `macos-distribution`: Obtain, verify, install and upgrade a prebuilt release on macOS.

### Modified Capabilities

- `local-review`, `live-review`: Add local reference lookup and guarded reply input without widening live access or breaking ordinary replies.
- `sharing`, `artifact-discussions`: Share just enough to recognize one selection, including typed targets, without sharing content or file access.
- `agent-review`, `terminal-review`: Inspect a matched discussion as structured data and keep editor participation distinct from terminal handoff.
- `binary-version`: Check that the installed release identifies itself offline.

## Impact

Change local review commands, editor support, packaging, CI, release instructions, examples and tests. Preserve ordinary Markdown, existing sidecar formats, message links, workspace fragments and remote protocols. No background GitHub integration, new account, global plugin installation, new public tap repository, source build for users, cask or notarization. Publication remains separate from CI.
