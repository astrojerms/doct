# Read a Markdown document

## Why

People and tools need to inspect the same Markdown that an editor sees. A caller also needs to know which bytes it read so it can detect changes without adding metadata to the file.

## What Changes

- Add `doct read PATH` to print one local UTF-8 Markdown file byte for byte.
- Add `doct read --json PATH` to return the supplied path, a content revision and the Markdown together.
- Reject invalid invocations and unreadable or invalid input without printing partial documents.

## Capabilities

### New Capabilities

- `document-reading`: Read local Markdown without modifying it and report its exact byte revision.

## Impact

The Go CLI and document reader introduce a command-line contract for users and scripts. Existing Markdown files need no migration, sidecars or configuration.
