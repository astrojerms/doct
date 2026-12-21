## Why

A user can point their host's skills directory at a dotfiles directory with a symlink. Setup currently refuses the link without showing the destination or giving the user a way to approve it.

## What changes

- Show the symlink and exact physical package destination before an interactive `doct setup install` writes. Default to no.
- Limit approval to this invocation and abort if the selected destination changes before installation. Keep existing ownership, permission, and package checks.
- Keep scripts, JSON output, status, uninstall, and doctor noninteractive. Direct those callers to `--skills-dir` with a physical path.

## Impact

Only skill setup changes. Host settings, skill contents, and review storage are unchanged.
