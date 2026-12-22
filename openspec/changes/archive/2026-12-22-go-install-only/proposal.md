# Distribute doct through Go install

## Why

The four-target native bundle ties each release to multiple hosted runners and a packaging and publication pipeline. Starting with v0.25.0, provide one versioned Go installation path without changing how doct works after installation. This supersedes the native release plan in [#135](https://github.com/astrojerms/doct/issues/135).

## What Changes

- Install releases from v0.25.0 onward with `go install github.com/astrojerms/doct/cmd/doct@<tag>` on Linux and macOS. Preserve earlier tags, releases, and downloads, including v0.24.1.
- Make **Source install** a gate alongside **Unit tests and static checks** and **End-to-end tests**. The policy PR still requires all seven previous PR jobs in addition to **Source install**. End native staging on `main` in the policy PR and remove the remaining legacy machinery in a separately reviewed PR.
- Publish an immutable source tag and release notes without custom assets from the exact verified `main` commit. Verify the public module's tagged installation separately after publication.
- Keep version reporting, review compatibility, and offline operation unchanged. Document how users select the Go-installed binary without removing other installations or review data.

## Capabilities

### New Capabilities

- `source-install`: Install, verify, and upgrade a Go release, and publish only a verified source tag.

### Modified Capabilities

- `binary-version`: Validate the existing version contract through the supported Go installation instead of native packaging.

### Removed Capabilities

- `linux-distribution`: Native Linux binary delivery and the shared bundle release gates no longer apply to new releases.
- `macos-distribution`: Native macOS binary delivery, Homebrew, and native macOS release gates no longer apply to new releases.

## Impact

Users need a supported Go toolchain to install or upgrade. The installed CLI still works offline for local reviews. The contributor and release guides, CI, and live specs change; the CLI, sidecar formats, and previously published releases don't.
