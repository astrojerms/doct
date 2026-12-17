# linux-distribution Specification

## Purpose

Let Linux users verify, install, upgrade, and remove a native doct release without Go or a package manager. Verify Linux and macOS downloads together so users receive the same bytes tested before publication.

## Requirements

### Requirement: Install a verified native Linux release

Starting with v0.18.0, releases SHALL provide pure Go Linux amd64 and arm64 executables as versioned tar.gz downloads. A user SHALL be able to verify and install the matching executable in a user directory without Go, a checkout, a package manager, or an account and review locally without an external service. Retain tagged Go installation as an alternative.

#### Scenario: Install just the matching download

- **GIVEN** a published tag and the SHA-256 of `SHA256SUMS` from its release notes
- **WHEN** a user on Linux x86-64 or AArch64 verifies the manifest against that pin and the matching `doct-<tag>-linux-amd64.tar.gz` or `doct-<tag>-linux-arm64.tar.gz` against the manifest before extraction
- **THEN** the archive supplies one executable `doct`, both version commands report `doct <tag>`, and the installed copy opens a local review offline

#### Scenario: Stop before using an unverified download

- **WHEN** the platform is unsupported, the expected pin is absent or wrong, the manifest lacks a unique matching entry, or the archive fails verification
- **THEN** the installation procedure stops before extracting or executing an unverified payload or replacing a working copy

### Requirement: Upgrade and remove only the chosen installation

The documented Linux procedure SHALL let users verify the active copy, upgrade without migrating discussions on read, manage an optional skill separately, and remove only the intended installation. Native checks SHALL exercise these outcomes on Linux and macOS.

#### Scenario: Find a stale executable after upgrading

- **GIVEN** an older executable earlier on `PATH` than the verified installation
- **WHEN** the user checks `command -v doct` and `doct version`, puts the intended installation first, and refreshes shell lookup
- **THEN** the path and version change to the selected copy and tag, and `doct doctor` identifies that running copy

#### Scenario: Continue an existing discussion

- **GIVEN** a saved comment and reply from the previous version, using pinned v0.17.0 source to simulate the first Linux predecessor
- **WHEN** the user upgrades and reads the discussion
- **THEN** the Markdown and sidecar remain byte-identical with the same document, thread, quote, authors, and messages
- **AND** a new reply survives reopening exactly once in order without changing Markdown
- **AND** reading or replying to an unsupported future review format fails without rewriting either file

#### Scenario: Install a skill and remove the intended copy

- **WHEN** the user installs and checks the bundled skill for each supported host, uninstalls the selected managed skill, then removes the intended executable and checks the active path again
- **THEN** the selected package and executable are gone, remaining copies can still be identified, and other skills, documents, discussions, and private review data remain intact

### Requirement: Verify one immutable release across four native targets

Starting with v0.18.0, the existing macOS release process SHALL stage and publish exactly six files together: `doct-<tag>-darwin-arm64.tar.gz`, `doct-<tag>-darwin-amd64.tar.gz`, `doct-<tag>-linux-arm64.tar.gz`, `doct-<tag>-linux-amd64.tar.gz`, `doct.rb`, and `SHA256SUMS`. The manifest SHALL cover each of the other five files exactly once. The formula SHALL pin only the two Mac downloads. CI SHALL have no repository write authority.

#### Scenario: Rehearse the reviewed head without publishing

- **WHEN** a pull request runs `CI`
- **THEN** require `Unit tests and static checks`, `End-to-end tests`, `Package macOS`, `Verify macOS (arm64)`, `Verify macOS (amd64)`, `Verify Linux (amd64)`, and `Verify Linux (arm64)` for that exact head
- **AND** the native jobs verify the same candidate bundle on macOS 15 and Ubuntu 24.04, each on both architectures, without staging a release, tagging, or publishing
- **AND** they exercise fresh install, failed verification, upgrade, active path, skill setup, discussion preservation, and scoped removal, retaining direct and Homebrew checks on macOS

#### Scenario: Stage only the tested files

- **GIVEN** all seven checks passed on the same exact `main` push and attempt
- **WHEN** `Stage macOS release` verifies the inventory, checksums, formula pins, target platforms, binary versions, and source commits
- **THEN** it stages those tested bytes without rebuilding as `doct-<tag>-<full main SHA>` and records the run, attempt, artifact ID, ZIP digest, and separate `SHA256SUMS` digest
- **AND** no PR build, skipped or failed check, stale head, or mixed attempt qualifies

#### Scenario: Bind public verification to the staged bytes

- **WHEN** the publisher verifies the successful main run, staged artifact and checksums, matching tag target, and exact assets, then publishes those bytes and the manifest digest in the release notes
- **THEN** `Verify published Linux (amd64)`, `Verify published Linux (arm64)`, `Verify published macOS (arm64)`, and `Verify published macOS (amd64)` verify public downloads against the recorded staging pin and repeat the native installation checks, including real Homebrew fetches on macOS
- **AND** a mismatch blocks publication if found beforehand, and a missing or failed public check prevents claiming a verified release even after a successful rehearsal
- **AND** the publisher never moves a tag, overwrites an asset, or substitutes a local rebuild
