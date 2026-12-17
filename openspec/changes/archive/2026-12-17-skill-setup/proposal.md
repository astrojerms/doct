# Manage the optional doct skill offline

## Why

People with the CLI still need a matching checkout or a manual copy to give an agent the review instructions. They also need to know which files they can safely remove. See the [accepted scenarios for #88](https://github.com/astrojerms/doct/issues/88#issuecomment-7793347711).

## What Changes

- Bundle the exact skill with the executable. Install, inspect, refresh or remove it in one user-selected skills directory on Linux and macOS.
- Report the resulting path, state and whether anything changed. Require an intact managed copy for replacement or removal. Preserve manual copies and edits for inspection and recovery.
- Explain how to enable the skill, switch from a manual copy and uninstall it before removing the binary.

## Capabilities

### Modified Capabilities

- `agent-handoff`: Manage the optional skill independently of host activation and review sessions.

## Impact

No host discovery, configuration changes, network access, review migration or release. Terminal and browser review still need no agent setup. Removing a skill neither uninstalls doct nor cleans up a presentation.
