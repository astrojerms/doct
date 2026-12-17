## MODIFIED Requirements

### Requirement: Manage one optional agent skill offline

On Linux and macOS the CLI SHALL support `doct setup --help` and `doct setup install|status|uninstall [--host codex|claude | --skills-dir DIR] [--json]` without a checkout, network, account or server. Setup SHALL NOT discover projects or hosts, edit shell or host configuration, initialize preferences or create review sessions.

#### Scenario: Inspect and install from an empty directory

- **GIVEN** only the executable and a fresh home
- **WHEN** the user runs `doct setup status`
- **THEN** it reports `absent` for `$HOME/.agents/skills/doct/SKILL.md` without creating anything
- **WHEN** the user runs `doct setup install`
- **THEN** it privately creates missing directories and installs the exact bundled `skills/doct/SKILL.md` with a receipt
- **AND** human output identifies the path, `current` state and how to reload the host

#### Scenario: Select a standard user location

- **WHEN** a user runs install, status, or uninstall with `--host codex` or `--host claude`
- **THEN** Codex selects `$HOME/.agents/skills` exactly like the default and Claude Code selects `$HOME/.claude/skills`
- **AND** each operation has the same result as selecting that parent with `--skills-dir`, without inspecting or changing any other installation
- **AND** a missing or unknown host value, repeated selector, or combination of `--host` and `--skills-dir` fails without writing even if both would select the same directory

#### Scenario: Choose a different host or project

- **WHEN** the user supplies one absolute skills directory or a relative one such as `.agents/skills`
- **THEN** only that parent is selected, relative to the working directory for a relative path, with `doct/SKILL.md` appended
- **AND** on success `--json` returns only an object containing `path` (absolute skill file path), `status` (resulting state) and `changed` (boolean, always false for status)

#### Scenario: Refresh an intact installation

- **GIVEN** the installed skill matches its valid receipt but differs from the bundled skill
- **WHEN** the user checks status and runs install twice
- **THEN** status reports `outdated` without writing, the first install updates the skill and receipt to `current`, and the second succeeds unchanged

#### Scenario: Preserve a manual or changed package

- **GIVEN** a manual copy even with identical bytes, an invalid receipt, edited content or unexpected package entries
- **WHEN** the user inspects an otherwise safe package
- **THEN** status reports `unmanaged` or `modified` without writing
- **AND** neither install nor uninstall adopts, replaces or deletes the package

#### Scenario: Reject unsafe targets and invalid invocations

- **WHEN** setup encounters a symbolic link in the path, a hard-linked file, a special file, another unsafe or ambiguous target, a package conflict during mutation or invalid arguments
- **THEN** it refuses the operation without following links or overwriting user files, exits nonzero, diagnoses the problem on stderr and leaves stdout empty even with `--json`

#### Scenario: Remove only the verified skill

- **GIVEN** an intact managed installation
- **WHEN** the user runs uninstall twice
- **THEN** the first removes the package including its receipt and the second succeeds unchanged, both reporting `absent`
- **AND** shared parent directories, other skills, executables, settings, documents, reviews, history, drafts and sessions remain intact, with `doct cleanup REVIEW_ID` a separate operation

## ADDED Requirements

### Requirement: Diagnose the running copy and selected skill offline

On Linux and macOS `doct doctor [--host codex|claude | --skills-dir DIR] [--json]` SHALL use the same selection, default, safety checks, and skill states as `setup status`. It SHALL report the running executable, its version, the selected skill path, its status, a concrete next step, and unknown host activation. It SHALL NOT write files, enumerate other installs, run a host, contact a service, or disclose credentials, environment dumps, or file contents.

#### Scenario: Identify the copy that actually ran

- **GIVEN** another executable named `doct` earlier on `PATH`
- **WHEN** a user runs the intended copy by absolute path with `doctor --host claude --json`
- **THEN** stdout contains only one JSON object with exactly `executable` (running executable path), `version` (the version from that copy's `doct version`, without `doct ` or newline), `path` (absolute skill file path), `status`, `next_step`, and `activation: "unknown"`
- **AND** `path` names `$HOME/.claude/skills/doct/SKILL.md` and the result says nothing about other hosts or binaries

#### Scenario: Decide what to do after a safe inspection

- **WHEN** doctor safely inspects the default, either host, or a chosen skills directory, including a relative project directory
- **THEN** it exits zero and reports the same findings and advice in human or JSON mode, even when the user needs to act
- **AND** for `absent` it suggests installing at the selected location; for `outdated` it suggests refreshing that managed copy with the running binary
- **AND** for `unmanaged` or `modified` it advises inspecting and preserving the package before switching, not forcing replacement or removal
- **AND** for `current` it directs the user to check or reload the skill in the host, without claiming the host loaded it

#### Scenario: Do not diagnose an unreadable target as absent

- **WHEN** selectors are invalid or conflicting, the target is unsafe, or an I/O error prevents inspection
- **THEN** doctor exits nonzero, explains the failure on stderr, and leaves stdout empty even with `--json`
- **AND** it neither follows unsafe links nor creates, repairs, or removes anything
