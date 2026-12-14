# Vision: review Markdown where it lives

doct is for people and agents who write design documents in ordinary Markdown and want to discuss a specific passage without moving the document into another editor or service.

## A review we want to enable

A designer highlights “one database per worker” in the browser and asks in the margin, “Who coordinates writes?” An agent reads the thread and its surrounding text as JSON, replies with evidence, and suggests a replacement sentence. A teammate reviews the suggestion in a terminal. If the designer has already rewritten the paragraph in their editor, the teammate sees the conflict instead of overwriting the new wording.

The discussion remains useful even if the sentence disappears. Reviewers can find the original quote, read the replies, and decide whether to attach the thread elsewhere or resolve it. Sharing just the Markdown still gives someone a clean, readable document.

## Priorities

- Work locally and offline first. A server should enable live review, not be required to open a file.
- Give people and agents the same review operations. Nobody should need to scrape a rendered page or hand-edit metadata to participate.
- Prefer an explicitly unplaced comment over a plausible highlight on the wrong passage.

The initial goal is asynchronous review with live discussion updates, not simultaneous keystroke editing, a hosted workspace, or a new Markdown dialect.

**Available today:** [review locally from the CLI](../README.md#try-a-review) or [discuss rendered Markdown in a browser](../README.md#live-browser-review). People and agents can share a live review, reply, resolve or reopen threads and reattach them after edits. An interactive terminal interface and suggested edits are still planned. See the [roadmap](roadmap.md) and [architecture](architecture.md).
