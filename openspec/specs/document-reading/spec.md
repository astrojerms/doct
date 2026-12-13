# document-reading Specification

## Purpose

Let users and scripts read local Markdown as written and compare revisions without modifying the document.

## Requirements

### Requirement: Read one local Markdown file without modification

`doct read [--json] PATH` SHALL accept one local UTF-8 Markdown file without requiring doct markers or metadata. Neither mode SHALL modify the file or create sidecars. By default the command SHALL write the exact file bytes to stdout and exit successfully.

#### Scenario: Preserve whitespace and line endings

- **GIVEN** a UTF-8 file with CRLF line endings, trailing spaces and no final newline
- **WHEN** the user runs `doct read PATH` on that file
- **THEN** stdout matches the file byte for byte and the exit status is zero
- **AND** the file and its directory contents remain unchanged

#### Scenario: Empty Markdown is valid

- **GIVEN** an empty file
- **WHEN** the user runs `doct read PATH` on that file
- **THEN** stdout is empty and the exit status is zero

### Requirement: Report the revision of the returned content

`doct read --json PATH` SHALL emit one JSON object with `path` equal to the supplied path, `markdown` equal to the original UTF-8 text and `revision` equal to `sha256:` followed by the lowercase hexadecimal SHA-256 digest of the exact file bytes.

#### Scenario: Preserve the path and text in JSON

- **WHEN** the user runs `doct read --json ./notes.md` on a valid document
- **THEN** the command exits successfully and the decoded `path` is `./notes.md`
- **AND** encoding the decoded `markdown` as UTF-8 reproduces the file bytes used to compute `revision`
- **AND** no files are created or modified

#### Scenario: Compare content rather than document identity

- **GIVEN** two files at different paths with identical bytes
- **WHEN** both files are read in JSON mode
- **THEN** their revisions match
- **AND** adding a final newline to only one file makes the revisions differ on the next read

### Requirement: Fail without document output

For invalid arguments, a missing or unreadable file, or invalid UTF-8, the command SHALL exit nonzero, leave stdout empty and write a diagnostic to stderr identifying the argument or file problem. It SHALL NOT implicitly read stdin.

#### Scenario: Invalid invocation

- **WHEN** the user omits the path, supplies multiple paths or uses an unknown option
- **THEN** the command reports the argument error on stderr and exits nonzero without reading stdin or writing to stdout

#### Scenario: Input cannot be read

- **WHEN** a requested file is missing or unreadable in either output mode
- **THEN** stderr identifies the path and read failure, stdout is empty and the exit status is nonzero

#### Scenario: Invalid bytes follow valid text

- **WHEN** a requested file contains invalid UTF-8 after a valid prefix in either output mode
- **THEN** stderr identifies the UTF-8 problem, stdout is empty and the exit status is nonzero
