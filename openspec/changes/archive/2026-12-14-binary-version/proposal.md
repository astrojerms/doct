# Identify the running doct binary

## Why

After an upgrade, a shell or MCP client can still launch an older copy of doct. Reviewers need to check the binary they actually ran, not infer its version from the last install command.

## What Changes

- Add `doct version` and `doct --version` for an offline check without a document.
- Report the same Go main module version in MCP server information. Preserve development build details and use `devel` when the version is unavailable.
- Document how to install doct, find stale copies and restart running processes after upgrading.

## Capabilities

### New Capabilities

- `binary-version`: Identify the running build consistently from the CLI and MCP.

## Impact

The CLI gains two equivalent invocations and MCP clients see the build version instead of a fixed software version. No new build flags, dependencies, protocol changes or review data migrations are required.
