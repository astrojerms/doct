# Source release design

## Decisions

### Make Go module installation the release path

Publish the module at `github.com/astrojerms/doct` under an immutable `v`-prefixed release tag. Users install the CLI package at that tag and can choose an install directory with `GOBIN`. Use Go's recorded main module version rather than introducing link-time version data. End native archives, the Homebrew formula, the release checksum manifest, and staged bundle artifacts for new releases. GitHub's automatic source archives are not custom assets or alternate install paths. Earlier releases, tags, and download bytes stay intact.

This trades prebuilt installs for one supported installation path. Go and network access are prerequisites for public installation, not for running version commands or opening a local review. Use a fresh local installation for rehearsal rather than a temporary public tag or a packaged binary. Rehearsal verifies the exact candidate with Go VCS metadata; it cannot prove that the eventual public module resolves.

### Separate the cutover from removal

The policy PR keeps all seven previous PR checks and adds **Source install**. No `main` push stages a release bundle under the new policy. Once the policy merges, a separate reviewed PR removes the remaining native packaging and public download verification. That PR is subject to the three new jobs, not an exception to the previous policy. The v0.25.0 release depends on the exact merged cleanup commit, not the policy PR head or a pre-cutover run.

After the policy PR, the required jobs are **Unit tests and static checks**, **End-to-end tests**, and **Source install** on the exact PR head and on `main`. Before tagging, all three must pass on one attempt of one `main` push run at the release commit. CI uses read-only repository access and cannot tag or publish. Review artifacts, such as terminal screenshots, aren't release assets and don't qualify a release.

### Verify the public installation separately

The designated publisher follows `CONTRIBUTING.md`: pin the reviewed merged `main` SHA and successful run attempt, check the remote ref and release state, and create the immutable tag. Stop on mismatches. Once the tag is public, check its commit and install the exact tag through public Go module resolution with a fresh module cache and `GOBIN` outside any checkout. Check that the public module origin matches that tag and commit. No replacement module, private proxy, checkout build, or previously installed binary can stand in for this check. Run both version commands and a local review smoke test without using a service or account. Only then publish notes without custom assets. Record the tag, commit, CI run and attempt, release URL, and verification results on [#135](https://github.com/astrojerms/doct/issues/135). A failed public check leaves the tag unverified; fix published source under a new version rather than moving the tag.

### Preserve upgrade behavior independently of packaging

Put the Go-installed copy first on `PATH`, verify the active path and version, and restart long-running clients. Keep skill maintenance separate from replacing the binary. Read existing supported reviews without rewriting either file; appending a reply preserves Markdown, thread identity, and message order. The format 7 feedback, format 8 structured answer, and format 9 technical-member transitions and compatibility boundaries remain as specified by the application contracts. Unsupported formats still fail without changing either file. This policy removes the old release-specific native upgrade gates, not the application tests or their review data guarantees.
