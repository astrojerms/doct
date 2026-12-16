# macos-distribution Specification

## Purpose

Let Mac users verify, install and upgrade a native doct release directly or through Homebrew without building it or losing existing discussions.

## Requirements

### Requirement: Install a verified native macOS release

Each release starting with v0.16.0 SHALL offer versioned Apple silicon and Intel archives, a Homebrew formula pinned to those archives and SHA-256 checksums for all three. On macOS 15, reviewers SHALL be able to install either directly in a user directory or through an explicit local Homebrew tap without building doct, configuring GitHub or weakening macOS security. Instructions SHALL explain trust, verification and Gatekeeper limits.

#### Scenario: Install directly on either Mac

- **WHEN** a reviewer verifies and extracts `doct-v0.16.0-darwin-arm64.tar.gz` on Apple silicon or `doct-v0.16.0-darwin-amd64.tar.gz` on Intel
- **THEN** the installed `doct` reports `doct v0.16.0` and can open a local Markdown review offline without Go, an editor plugin or a GitHub account

#### Scenario: Install through Homebrew

- **WHEN** a reviewer verifies the selected release's `doct.rb`, adds it to a dedicated local tap and installs its formula with Homebrew
- **THEN** Homebrew fetches and verifies the matching native archive from that release and installs its prebuilt executable
- **AND** the reviewer can check the tag and read a local discussion without a doct source build

#### Scenario: Detect changed downloads before use

- **GIVEN** the expected digest of `SHA256SUMS` in the chosen release notes
- **WHEN** the checksum list differs, an expected entry is missing or the selected formula or archive fails verification
- **THEN** the documented procedure stops before using the unverified file or replacing an existing installation

### Requirement: Upgrade without losing discussion

The direct and Homebrew instructions SHALL let reviewers choose a newer release, verify the active copy and resume a supported review without recreating or migrating it on read. They SHALL explain how to refresh the local formula, detect stale copies and restart running clients. Unsupported sidecar versions SHALL fail clearly without rewriting either file.

#### Scenario: Resume a discussion after either upgrade

- **GIVEN** a reviewer saved a comment and reply with v0.15.0
- **WHEN** they replace the verified executable or refresh the verified formula and run `brew upgrade` for that tap's doct
- **THEN** the active copy reports `doct v0.16.0` and inspection shows the same review, thread, passage, authors and messages with both files byte-identical
- **AND** after another reply and reopening, all messages appear once in order on that thread and the Markdown is unchanged

#### Scenario: Encounter a newer review format

- **WHEN** the upgraded reviewer lists threads or tries to reply in a review with an unsupported future version
- **THEN** each command exits nonzero, identifies the incompatible review format and leaves the Markdown and sidecar byte-identical

### Requirement: Publish only the tested release bytes

Release staging SHALL bind one immutable bundle to the exact verified `main` commit and intended version. CI SHALL have no release write authority. Only a publisher who checks that binding, the successful checks, the tag target and the assets SHALL attach the tested bytes. Never replace published assets. Release instructions SHALL cover the next version, staging, publication and verification from public downloads.

#### Scenario: Rehearse without publishing

- **WHEN** a pull request runs `CI`
- **THEN** `Unit tests and static checks` and `End-to-end tests` remain required alongside `Package macOS`, `Verify macOS (arm64)` and `Verify macOS (amd64)` for this head
- **AND** native macOS 15 checks exercise the packaged archives and real Homebrew install and upgrade on each architecture without publishing a tag, release or release bundle

#### Scenario: Stage a verified main build

- **GIVEN** both primary jobs, packaging and both native checks passed for the same `main` push
- **WHEN** `Stage macOS release` succeeds for v0.16.0
- **THEN** `doct-v0.16.0-<full main SHA>` identifies the tested archives, `doct.rb` and `SHA256SUMS` from that run, with an artifact identity and digest for the publisher
- **AND** no pull request build, missing, skipped, stale or unsuccessful prerequisite qualifies

#### Scenario: Refuse a mismatched publication

- **WHEN** the publisher cannot confirm the exact successful main run and bundle digest, matching tag and commit, complete asset checksums, formula pins and binary versions, or finds an existing published asset
- **THEN** publication stops without substituting a rebuild, moving a tag or overwriting a download

#### Scenario: Verify the released installation paths

- **WHEN** the publisher attaches the verified bytes at the pinned tag and publishes the checksum list's digest
- **THEN** `Verify published macOS (arm64)` and `Verify published macOS (amd64)` check the public downloads against the staged release and exercise direct and Homebrew installation and upgrade natively
- **AND** a missing, changed or unusable download prevents claiming a verified release even if rehearsal passed
