## Decisions

**Navigation metadata is not placement evidence.** The browser reads only renderer-generated outline metadata and targets. Authors can mark `<nav data-doct-outline>` and use local fragment links to unique rendered targets. Treat labels as text, ignore invalid entries, and use rendered headings when no entry qualifies. Reuse Outline rather than exposing the author block as a second navigation control.

**Preserve passive structure, not page authority.** Rebuild supported elements and native disclosures, copying only the initial boolean open state. Map authored target identifiers to doct-owned identifiers; never import arbitrary attributes, CSS, or resource URLs. Preserve the bytes and byte spans of the original source. Terminal reviews retain passive text access; richer navigation is browser-only.

**Reveal only on deliberate navigation.** Open containing disclosures before measuring or focusing a search or thread destination. Same-document, same-revision article refreshes preserve disclosure choices. A changed revision still uses ordinary anchor validation and may leave the thread unplaced.
