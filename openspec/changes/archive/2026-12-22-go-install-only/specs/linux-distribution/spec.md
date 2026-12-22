## REMOVED Requirements

### Requirement: Install a verified native Linux release

**Reason**: Starting with v0.25.0, releases no longer provide native archives. Earlier tags and downloads remain unchanged.
**Migration**: Install the new tag with `go install github.com/astrojerms/doct/cmd/doct@<tag>` as specified by `source-install`.

### Requirement: Upgrade and remove only the chosen installation

**Reason**: Installation and active binary selection now use the same Go workflow on Linux and macOS. The distribution change does not change review or skill behavior.
**Migration**: Follow `source-install` to switch the active binary and continue a saved review without migrating it on read.

### Requirement: Verify one immutable release across four native targets

**Reason**: Releases no longer stage or publish bundles, native archives, formulae, or release manifests. The previous four-target native gates and public download checks do not qualify new releases.
**Migration**: Apply the exact-head and same-attempt `main` gates and verify the immutable public Go module installation under `source-install`.
