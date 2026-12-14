# Design

## Context

Thread placement can follow moved Markdown using contextual evidence. That is useful for discussion but too weak a basis for changing the document. Also, a Markdown revision cannot tell a client that someone replied or reassigned a thread. People and agents need to distinguish three different things: the passage under discussion, an edit of a specific snapshot and the state of the review they last saw.

## Decisions

- **Keep the proposal separate from the thread's anchor.** On an open, attached thread, select the current located bytes again. Store that selection with the replacement, proposal ID, author, time and status. Derive the diff from the exact before and after strings, not the current document. Neither a later relocation nor an explicit reattachment moves the proposed edit. Resolution and proposal decisions are independent. Reject stale proposals or propose again; do not search, merge or silently rebase.
- **Extend the sidecar, not Markdown.** Keep optional `assignee` and `suggestions` on version 1 threads. Retain strict decoding and validate nested records and identities. Derive the inbox from current open threads and all message bodies, not a second index or a notification queue. A handle is a routing label, not proof of identity.
- **Serialize publication, not reads.** Under the same directory lock as ordinary review mutations, check the pending decision and exact source revision, range and quote. Stage replacements privately on the same filesystem and record recovery evidence at `PATH.doct.txn` before publishing Markdown and then the review by separate renames. Refuse unrelated writes while recovery is pending. An explicit retry for the same proposal must verify the recorded state before resuming. The presence of similar replacement text is never evidence of acceptance.
- **Offer two section views.** Parse Markdown headings with Goldmark and use physical source line boundaries. A section read includes its descendants for context. A snapshot comparison instead cuts at every heading and includes any preamble, so the same source bytes do not travel repeatedly through ancestor sections. Derive opaque IDs from heading text and occurrence, not byte offsets. A renamed heading or renumbered duplicate can change identity.
- **Compare snapshots, not events.** Return a portable cursor with versioned, checksummed state for the document, sections and discussions. Compare content rather than resending all following sections after an offset shift. Include placement in the thread comparison. Report removals and reordering as well as new or changed records. A watch refreshes on session notifications and compares against its latest cursor; a reconnect can skip intermediate saves. No history database or per-client files.
- **Share local operations across transports.** Use typed operations for local commands and MCP tools. The launcher chooses one document, one handle and a capability set. Advertise allowed tools and independently check every call against the role and argument schema. Do not accept paths, authors, shell commands or a generic operation override in tool arguments. Do not add editing commands to the HTTP session.

## Risks / Trade-offs

- Only each individual rename is atomic. Readers can see the source before its decision, and uncooperative local writers can race the last check. Recovery evidence is not authentication, a backup or a power-loss guarantee. Replacing a file does not preserve hard links or all metadata.
- An older strict version 1 reader rejects extended threads. Sharing a review can disclose removed text, proposals, assignments and messages. Upgrade clients together and share Markdown alone when appropriate.
- Cursor size grows with section and thread counts. Argument and transport limits apply. The checksum detects corruption, not forgery. A cursor belongs with its review; it grants no privileges and is not a write guard.
- MCP roles restrict calls to this process, not access through the operating system or a separately exposed HTTP session. Even a reader can see the entire document and review. Use a trusted directory and treat all content as untrusted data.
