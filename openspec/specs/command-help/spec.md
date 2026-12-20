# command-help Specification

## Purpose

Let someone look up one command's arguments and examples without running it
or changing established command-line behavior.

## Requirements

### Requirement: Show focused help without running a command

`doct help COMMAND` SHALL show focused help for a top-level command, with
argument order, target type, output mode, and an example. Reading help SHALL
NOT inspect documents, read stdin, load settings, or contact a listener.
Keep existing command syntax, root and leaf help, and output and exit
contracts unchanged.

#### Scenario: Look up a command in isolation

- **WHEN** a user invokes `doct help comment` or another supported top-level command
- **THEN** stdout contains that command's guidance, stderr is empty, and the exit status is zero
- **AND** the command's ordinary operation does not run

#### Scenario: Preserve existing CLI contracts

- **WHEN** a script invokes `doct --help` or an existing command or flag form
- **THEN** its usage, output, and exit status are unchanged by the focused help command
