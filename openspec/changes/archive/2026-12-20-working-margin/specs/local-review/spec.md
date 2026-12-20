## ADDED Requirements

### Requirement: Opt into human placement evidence from the CLI

`doct reattach-candidates PATH ID --format human` SHALL present existing candidate evidence for reading without changing selection, permissions, or files. It SHALL retain exact byte ranges, revision and continuation. It SHALL not add terminal control sequences or prompt, and `--json` and `--format human` SHALL not be combined.

#### Scenario: Inspect human and machine views of the same quote

- **WHEN** a reviewer uses default text, JSON, and explicit human output against the same review snapshot
- **THEN** default text and JSON remain compatible with previously valid invocations
- **AND** the human view makes the read-only outcome and surrounding evidence clear for both populated and empty results
