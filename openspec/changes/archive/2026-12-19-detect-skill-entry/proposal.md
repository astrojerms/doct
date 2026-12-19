# Detect the skill file instead of its directory

## Why

A user can create `doct/` before installing anything. Treating that directory as a manual skill blocks installation and gives misleading advice in `doct doctor`. See [#102](https://github.com/astrojerms/doct/issues/102).

## What Changes

- Report an absent skill when both `SKILL.md` and the receipt are missing. Leave the directory alone during inspection and uninstall.
- Install privately over an empty, safely owned directory. Explain conflicts without taking over other entries.
- Keep the protections for manual skills, receipts, edited packages, and unsafe paths.

## Capabilities

### Modified Capabilities

- `agent-handoff`: Distinguish an absent skill from a package that setup must preserve.

## Impact

Only local skill setup and diagnosis change. Host selection, account settings, the bundled skill, and JSON fields stay the same.
