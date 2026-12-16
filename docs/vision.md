# Vision: review Markdown where it lives

doct is for people and agents who write design documents in ordinary Markdown and want to discuss a specific passage without moving the document into another editor or service.

## A review we want to enable

A designer highlights “one database per worker” in the browser and asks in the margin, “Who coordinates writes?” An agent reads the thread and its surrounding text as JSON, replies with evidence, and suggests a replacement sentence. A teammate reviews the suggestion in a terminal. If the designer has already rewritten the paragraph in their editor, the teammate sees the conflict instead of overwriting the new wording.

The discussion remains useful even if the sentence disappears. Reviewers can find the original quote, read the replies, and decide whether to attach the thread elsewhere or resolve it. Sharing just the Markdown still gives someone a clean, readable document.

A reviewer can also [ask about one arrow or part of a wireframe](rich-documents.md#choose-a-target). An agent should be able to tell which connection the reviewer meant without seeing the drawing. If the author moves a step, the question follows its identity. If two steps now compete for that identity, the discussion stays available without pointing at either.

## Priorities

- Work locally and offline first. A server should enable live review, not be required to open a file.
- Give people and agents the same review operations. Nobody should need to scrape a rendered page or hand-edit metadata to participate.
- Prefer an explicitly unplaced comment over a plausible highlight on the wrong passage.
- Let a substantial answer be the document itself. Reviewers choose when to share their questions; an agent host can return to the same passages without asking anyone to paste feedback into chat.

The initial goal is asynchronous review with live discussion updates, not simultaneous keystroke editing, a hosted workspace, or a new Markdown dialect.

**Released in v0.9.0 or earlier:** [review from the keyboard](../README.md#terminal-review) or [use the CLI](../README.md#try-a-review) offline. Both can also join a [live browser review](../README.md#live-browser-review). [Correct or withdraw a message](../README.md#manage-a-discussion) without losing replies, or remove a highlight and keep discussing the passage. Use the browser or CLI to reattach a thread after edits. Use the [local CLI or MCP tools](agent-review.md) to assign work, read a section, propose changes and decide on exact edits.

[Request evidence](agent-review.md#try-a-handoff) from a person or an agent on the exact passage you reviewed. A reply, an approval and a decision to change the source are separate actions. Review the proposed edit in the browser or terminal. A [remote agent](sharing.md#give-an-agent-access) can suggest wording without receiving permission to apply it.

[Share a copy](sharing.md) with or without the discussion, merge sidecars in Git or invite reviewers to a protected live session. The browser can also annotate existing HTML without inserting markers in the file. To follow a conversation across files, [select the documents for a workspace](workspaces.md) without sharing the rest of the repository. See the [architecture](architecture.md) for how the clients share a review.

[Present a design for review](conversational-reviews.md) instead of printing a long answer in chat. Read it locally in the browser or terminal, send a round of inline questions and inspect the replies and suggested edits in place. Finish when you're done asking questions, even if you don't agree with the proposal. Only the host can resume the task; feedback isn't permission to run commands or apply edits.

[Answer from Vim](editor.md) without leaving the source file, or [point a teammate to the discussion from GitHub](github.md). Keep access separate from identification: a reviewer chooses which files to open, and a reference alone reveals neither the discussion nor a way to download it.
