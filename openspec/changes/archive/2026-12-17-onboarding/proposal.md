# Start a first agent review

## Why

Trying an inline comment shouldn't require a project, a host, or a checkout. A user who does want an agent needs to know which executable ran, where its skill belongs, and what to do if the copies disagree. Linux users also need a verified download without installing Go. See [#90 and the onboarding decisions](https://github.com/astrojerms/doct/issues/90#issuecomment-7811468713).

## What Changes

- Start a disposable presentation with `doct demo`. Target less than a minute from running the command to saving an inline comment in either client.
- Inspect one installation offline with `doct doctor`. Offer Codex and Claude Code shortcuts for diagnosis and all setup actions without assuming a host has activated the skill.
- Ship Linux amd64 and arm64 archives in the same verified release as the Mac downloads. Check each native installation before and after publication.

## Capabilities

### New Capabilities

- `linux-distribution`: Verify, install, upgrade, and remove a native Linux download. Extend the existing release checks to all four targets.

### Modified Capabilities

- `presentations`: Start a temporary sample from the CLI and remove just that sample.
- `agent-handoff`: Choose one host's skills directory and diagnose the running copy without changing files.

## Impact

The new commands and flags are CLI only. No changes to `present`, browser or terminal controls, HTTP, MCP, review formats, or host configuration. Keep manual and project skill installs, tagged Go installs, and both direct and Homebrew macOS distribution. The combined release requires additional native CI and public download checks.
