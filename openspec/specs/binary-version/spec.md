# binary-version Specification

## Purpose

Let users and MCP clients identify the running doct binary offline, even when several copies are installed.

## Requirements

### Requirement: Identify the running binary offline

`doct version` and `doct --version` SHALL print exactly `doct <version>` followed by one newline to stdout and exit successfully without opening a document, starting a session or using the network. The version SHALL be the running binary's Go main module version verbatim, or `devel` when build information or the version is missing or the version is `(devel)`. Both macOS release archives and the Homebrew install SHALL report the full release tag.

#### Scenario: Check an installed release

- **GIVEN** a binary built from a tagged release
- **WHEN** a user runs either version command in an empty directory offline
- **THEN** the command exits zero and prints one line containing `doct ` followed by the full tag, including its leading `v`

#### Scenario: Distinguish development builds

- **WHEN** Go records a pseudo-version or a version ending in `+dirty`
- **THEN** both commands retain the entire recorded version, including any `+dirty` suffix

#### Scenario: No usable version

- **WHEN** Go provides no build information, an empty main module version or `(devel)`
- **THEN** both commands print `doct devel` followed by one newline

#### Scenario: Check the active copy after a macOS upgrade

- **GIVEN** a v0.15.0 copy earlier on the shell path than a new v0.16.0 archive or Homebrew installation
- **WHEN** a reviewer checks `command -v doct` and `doct version` before and after putting the new installation first
- **THEN** the paths identify different copies and the versions change from `doct v0.15.0` to `doct v0.16.0`

### Requirement: Reject extra arguments

Neither version command SHALL accept additional arguments. On misuse doct SHALL exit nonzero, write a diagnostic to stderr and leave stdout empty.

#### Scenario: Unexpected path or flag

- **WHEN** a user runs `doct version plan.md` or `doct --version --json`
- **THEN** doct reports an argument error on stderr and exits nonzero without printing a version to stdout

### Requirement: Identify the MCP server build

MCP initialization SHALL return the same version in `serverInfo.version` without the `doct ` prefix or newline. The software version SHALL NOT change protocol version negotiation.

#### Scenario: Compare an MCP server with its CLI

- **GIVEN** a binary whose `doct version` prints `doct <version>`
- **WHEN** an MCP client initializes a server launched from that binary
- **THEN** `serverInfo.version` is exactly `<version>` and `protocolVersion` identifies the negotiated MCP protocol
