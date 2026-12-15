# Review an agent's answer in place

## Why

When an agent writes a design, the reviewer needs the document, not a terminal transcript to copy into a file. They may want to reconsider several questions before sending them together. Watching a changing discussion can't tell the host which comments belong together, whether the reviewer is done or what happened while the host was away.

## What Changes

- **#61:** Present a Markdown file or stdin on loopback. Give the host and reviewer a usable browser URL, terminal command and stable review identity before waiting.
- **#62:** Draft inline comments and a cover note privately in the presented browser or terminal review. Send a batch together, repeat as needed and finish explicitly, even without feedback.
- **#63:** Deliver ordered submissions and finish through structured CLI output and local MCP polling. Keep exact passage evidence separate from current placement and visibility. Continue on the same threads with existing reply, suggestion and independently authorized editing operations.
- **#64:** List, resume and archive local presentations. Keep a temporary answer and its discussion as ordinary files, or explicitly clean up archived temporary work.
- **#65:** Offer an optional provider-neutral skill and runnable host examples for waiting, polling and resuming manually. Exercise the conversation without a model account.

## Capabilities

### New Capabilities

- `presentations`: Foreground presentation, local identity, storage, retention and recovery.
- `conversational-reviews`: Private composition, atomic publication, explicit completion and replayable feedback.
- `agent-handoff`: Opt-in handoff, continuation of the original task and safe interruption recovery across clients.

## Impact

Target Linux and macOS. Add private local session records and opt-in CLI, browser, terminal and stdio MCP behavior. **Compatibility:** the first send or finish requires a version 4 sidecar, including for an existing file. Upgrade writers before using it. Presentation alone does not require a format upgrade. Preserve review history through ordinary writes, sharing, Git and storage moves.

Presentation requires a document ID of at most 256 bytes and nonblank UTF-8 title and presenter labels of at most 4096 bytes each. Only the optional heading preview may be shortened: at a UTF-8 character boundary, to at most 512 bytes including the appended ellipsis. The reviewed quote, section ID and byte positions stay exact.

No new dependency, hosted service, background agent, model integration or source-write permission. Ordinary serving, local file review, workspaces and protected sharing retain their existing behavior. The host decides when to resume a task; doct reports feedback, not executable instructions.
