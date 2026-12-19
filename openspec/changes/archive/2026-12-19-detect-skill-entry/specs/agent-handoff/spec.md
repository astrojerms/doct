## ADDED Requirements

### Requirement: Detect the skill entry independently of the directory

Setup and doctor SHALL check `doct/SKILL.md` and `.doct-install` under the selected skills parent without following links. The `doct/` directory alone SHALL NOT count as a manual skill. Inspection SHALL NOT change the directory or its contents.

#### Scenario: Install into an existing empty directory

- **GIVEN** the user owns an empty `doct/` directory with mode `0700` or `0755`
- **WHEN** the user runs `setup status`, `doctor`, and `setup uninstall`
- **THEN** all report `absent` and leave the directory unchanged
- **WHEN** the user runs `setup install`
- **THEN** it publishes the bundled skill and receipt as a private package, both inspections report `current`, and a second install reports `changed: false` in JSON

#### Scenario: Preserve unrelated entries without inventing a manual skill

- **GIVEN** `doct/` contains unrelated entries, including hidden ones, but neither a skill nor a receipt
- **WHEN** the user checks status, runs doctor, or uninstalls
- **THEN** the result is `absent` and nothing changes
- **WHEN** the user installs or an entry appears before replacement
- **THEN** installation refuses to replace the nonempty directory, identifies the conflict on stderr, and leaves stdout empty even with `--json`

#### Scenario: Preserve evidence of a manual or damaged installation

- **WHEN** a regular skill lacks a receipt, or a receipt exists without the skill
- **THEN** a manual skill or invalid receipt remains `unmanaged`, and a valid receipt with a missing skill remains `modified`
- **AND** setup neither adopts nor deletes these entries, replaces a foreign or busy directory, nor treats an unsafe entry or inspection failure as absence
