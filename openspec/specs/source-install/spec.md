# source-install Specification

## Purpose

Let Linux and macOS users install doct at an exact Go release tag and continue reviewing offline. Bind each new release to a verified `main` commit and confirm that users can install it through the public Go module services.

## Requirements

### Requirement: Install a tagged Go release

Starting with v0.25.0, tagged Go module installation SHALL be the only supported distribution for new releases on Linux and macOS. Installation SHALL require no checkout or account. The installed CLI SHALL open a local review offline. New releases SHALL NOT attach custom assets. Previously published tags, releases, and downloads SHALL remain unchanged.

#### Scenario: Install and run the selected release

- **WHEN** a user runs `go install github.com/astrojerms/doct/cmd/doct@v0.25.0` from outside a checkout using public Go module resolution and a fresh `GOBIN`
- **THEN** the installed executable reports `doct v0.25.0` from both version commands
- **AND** it can open and read a local Markdown review offline without an external service

#### Scenario: Find a prior release

- **WHEN** a user follows an existing release or download link for v0.24.1 or earlier
- **THEN** the published tag, release, and download bytes are unchanged, and none is required to install a new release

### Requirement: Preserve review behavior when upgrading

Installation instructions SHALL explain how to verify which binary is active, select the Go-installed copy, and restart running clients after an upgrade. Replacing the CLI SHALL NOT require moving or modifying documents, discussions, or installed skills. The distribution change SHALL NOT alter review compatibility, format upgrade triggers, or behavior for unsupported formats.

#### Scenario: Switch from an older installation

- **GIVEN** a previous archive, Homebrew, or Go installation is earlier on `PATH`
- **WHEN** the user puts the new installation first, refreshes shell lookup, and checks `command -v doct` and `doct version`
- **THEN** the reported path and version identify the selected binary, and `doct doctor` diagnoses the running copy and its managed skill separately

#### Scenario: Resume a saved review

- **GIVEN** a supported review saved with a previous release, with a comment and reply
- **WHEN** the user reads it with the Go-installed release
- **THEN** the same discussion, passage, authors, and messages are available and the Markdown and sidecar remain byte-identical
- **AND** a new reply survives reopening exactly once in order without changing the Markdown

#### Scenario: Reject an unsupported review format

- **WHEN** a user tries to list threads or reply in a review with an unsupported future format
- **THEN** the command fails, identifies the incompatible format, and leaves both files byte-identical

### Requirement: Qualify releases with read-only CI

After the policy cutover, **Unit tests and static checks**, **End-to-end tests**, and **Source install** SHALL pass on the exact PR head before merge and in one attempt of a push run for the exact merged `main` commit before tagging. Starting with the policy merge, `main` SHALL NOT stage native release bundles. CI SHALL have no repository write authority.

#### Scenario: Rehearse the exact source install

- **WHEN** **Source install** runs on a pull request or `main` push
- **THEN** it installs the CLI from the clean checkout for that exact revision into a fresh `GOBIN`
- **AND** it verifies the installed module and clean VCS revision against the candidate, checks both CLI version commands against the installed version, and performs an offline local Markdown review smoke test using that binary
- **AND** it neither creates a public tag nor publishes a release

#### Scenario: Retire legacy gates in order

- **WHEN** the policy PR is ready to merge
- **THEN** its exact reviewed head has passed the three new jobs and all five legacy PR jobs: **Package macOS**, **Verify macOS (arm64)**, **Verify macOS (amd64)**, **Verify Linux (amd64)**, and **Verify Linux (arm64)**
- **AND** after that merge, those five jobs, **Stage macOS release**, and the four public native download verifications aren't gates for new releases
- **AND** the separately reviewed cleanup PR uses the three new gates and removes the retired native release machinery

#### Scenario: Reject unrelated or incomplete release evidence

- **WHEN** a required job is missing, skipped, stale, unsuccessful, from another attempt, or not for the exact merged `main` push
- **THEN** the publisher stops before tagging, without substituting a PR or local run

### Requirement: Publish and verify the exact source tag

Only the designated publisher SHALL create the immutable tag at the verified `main` commit. For v0.25.0 the qualifying commit SHALL be the merged cleanup PR on `main`. The publisher SHALL verify the public tag target and a clean tagged installation through public Go module resolution before publishing release notes without custom assets or claiming verification. The publisher SHALL record the tag, commit, qualifying CI run and attempt, release URL, and public verification results.

#### Scenario: Tag the gated commit

- **GIVEN** independent review, required approvals and checks, and a clean checkout of the exact current `main` commit with one qualifying push attempt
- **WHEN** the publisher confirms the intended tag and release are absent and creates the tag
- **THEN** the public tag points to that commit
- **AND** if publication is interrupted, the publisher checks the remote state before continuing and never moves, replaces, or reuses a mismatched tag

#### Scenario: Verify the public tagged installation

- **GIVEN** the published tag resolves to the recorded commit
- **WHEN** the publisher installs the exact tag outside the checkout through the public Go module proxy and checksum database with a fresh module cache and `GOBIN`, without private overrides
- **THEN** the public module origin matches the expected repository, tag, and commit, both version commands on the newly installed binary report the exact tag, and the binary opens a local Markdown review offline
- **AND** only after those checks pass does the publisher publish release notes without custom assets
- **AND** a local rehearsal or a missing or failed public check cannot establish a verified release

#### Scenario: Correct a published release

- **WHEN** a published version needs a source fix
- **THEN** the publisher uses a new version and repeats the checks rather than moving or replacing the existing tag
