## Design

Reuse the passive image validator rather than admitting SVG tags into the review DOM. The renderer consumes the exact source and the listener's explicit image snapshots; it does not open paths or fetch resources. Inline SVG is extracted only from a visible, bounded token range. The original source and byte map remain authoritative for comments. The browser renders only generated image markup and an allowlist of fixed layout classes.

A missing grant does not make the document unreadable. Keep captions and descriptions visible. Granting a file uses the same whole-command checks as Markdown; an invalid grant never starts a listener. Managed copies cannot borrow adjacent assets. The original HTML can still be opened independently by its owner.
