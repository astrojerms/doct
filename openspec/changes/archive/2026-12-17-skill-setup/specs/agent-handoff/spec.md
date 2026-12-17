## ADDED Requirements

### Requirement: Manage one optional agent skill offline

On Linux and macOS the CLI SHALL support `doct setup --help` and `doct setup install|status|uninstall [--skills-dir DIR] [--json]` without a checkout, network, account or server. Setup SHALL NOT discover projects or hosts, edit shell or host configuration, initialize preferences or create review sessions.

#### Scenario: Inspect and install from an empty directory

- **GIVEN** only the executable and a fresh home
- **WHEN** the user runs `doct setup status`
- **THEN** it reports `absent` for `$HOME/.agents/skills/doct/SKILL.md` without creating anything
- **WHEN** the user runs `doct setup install`
- **THEN** it privately creates missing directories and installs the exact bundled `skills/doct/SKILL.md` with a receipt
- **AND** human output identifies the path, `current` state and how to reload the host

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
