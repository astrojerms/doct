## REMOVED Requirements

### Requirement: Install a verified native macOS release

**Reason**: Starting with v0.25.0, releases no longer provide native archives or a Homebrew formula. Earlier tags and downloads remain unchanged.
**Migration**: Install the new tag with `go install github.com/astrojerms/doct/cmd/doct@<tag>` as specified by `source-install`.

### Requirement: Upgrade without losing discussion

**Reason**: Direct archive and Homebrew upgrades no longer deliver new releases. Review compatibility remains unchanged.
**Migration**: Follow `source-install` to switch the active binary and continue a saved review without migrating it on read.

### Requirement: Publish only the tested release bytes

**Reason**: Source tags replace staged native bundles. Native staging, Homebrew verification, and public download checks no longer qualify new releases.
**Migration**: Apply the exact-head and same-attempt `main` gates and verify the immutable public Go module installation under `source-install`.
