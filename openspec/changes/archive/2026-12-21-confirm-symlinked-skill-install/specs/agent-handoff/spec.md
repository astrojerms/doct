## MODIFIED Requirements

### Requirement: Manage one optional agent skill offline

On Linux and macOS the CLI SHALL support `doct setup --help` and `doct setup install|status|uninstall [--host codex|claude | --skills-dir DIR] [--json]` without a checkout, network, account or server. Setup SHALL NOT discover projects or hosts, edit shell or host configuration, initialize preferences or create review sessions. Only interactive installation SHALL permit following a skills path symlink, with one-time approval of the physical destination.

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

- **WHEN** setup encounters a symbolic link in the package, a hard-linked file, a special file, another unsafe or ambiguous target, a package conflict during mutation or invalid arguments
- **THEN** it refuses the operation without following links inside the package or overwriting user files, exits nonzero, diagnoses the problem on stderr and leaves stdout empty even with `--json`

#### Scenario: Remove only the verified skill

- **GIVEN** an intact managed installation
- **WHEN** the user runs uninstall twice
- **THEN** the first removes the package including its receipt and the second succeeds unchanged, both reporting `absent`
- **AND** shared parent directories, other skills, executables, settings, documents, reviews, history, drafts and sessions remain intact, with `doct cleanup REVIEW_ID` a separate operation

#### Scenario: Approve a symlinked skills directory

- **GIVEN** a selected skills path with a symlink to an existing safe directory
- **WHEN** a user runs `doct setup install` interactively without `--json`
- **THEN** the CLI identifies the symlink and displays the exact physical package destination before writing
- **AND** entering `y` installs the skill in the verified directory without changing the symlink
- **AND** entering `n`, pressing Enter without a response, or ending input leaves both locations unchanged

#### Scenario: Reject a changed destination

- **WHEN** the symlink points elsewhere or the physical directory is replaced during approval
- **THEN** the CLI refuses to install and leaves both destinations unchanged

#### Scenario: Refuse symlinks without prompting

- **WHEN** the skills path crosses a symlink and the command is noninteractive, uses `--json`, or is status, uninstall, or doctor
- **THEN** the CLI identifies the symlink, directs the user to pass the physical path with `--skills-dir`, and performs no writes

#### Scenario: Preserve other safety checks

- **WHEN** the destination is missing, unsafe, or inside private storage, or the package contains unsafe entries
- **THEN** setup refuses the installation without modifying the destination, even if the user would approve following the symlink
