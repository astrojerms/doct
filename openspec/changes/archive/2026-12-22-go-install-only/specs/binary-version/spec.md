## MODIFIED Requirements

### Requirement: Identify the running binary offline

`doct version` and `doct --version` SHALL print exactly `doct <version>` followed by one newline to stdout and exit successfully without opening a document, starting a session or using the network. The version SHALL be the running binary's Go main module version verbatim, or `devel` when build information or the version is missing or the version is `(devel)`. Installation at an exact Go release tag SHALL report the full tag.

#### Scenario: Check an installed release

- **GIVEN** a binary installed through `go install github.com/astrojerms/doct/cmd/doct@<tag>`
- **WHEN** a user runs either version command in an empty directory offline
- **THEN** the command exits zero and prints one line containing `doct ` followed by the full tag, including its leading `v`

#### Scenario: Distinguish development builds

- **WHEN** Go records a pseudo-version or a version ending in `+dirty`
- **THEN** both commands retain the entire recorded version, including any `+dirty` suffix

#### Scenario: No usable version

- **WHEN** Go provides no build information, an empty main module version or `(devel)`
- **THEN** both commands print `doct devel` followed by one newline

#### Scenario: Check the active copy after a macOS upgrade

- **GIVEN** a v0.24.1 copy on macOS earlier on `PATH` than a Go installation of a newer release
- **WHEN** a reviewer checks `command -v doct` and `doct version` before and after putting the new installation first
- **THEN** the paths identify different copies and the versions identify their respective releases
