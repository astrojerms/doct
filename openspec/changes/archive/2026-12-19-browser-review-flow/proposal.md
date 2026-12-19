# Focus browser review on discussions and decisions

## Why

[#103](https://github.com/astrojerms/doct/issues/103) describes three obstacles to reviewing a design: pass controls crowd out discussions, answering each question takes repeated navigation, and technical identifiers obscure what people decided.

## What Changes

- Move comparison status and pass controls out of the thread list without hiding how to compare or diagnose a failed restore.
- Offer answers directly from the list and document. Separate browsing from editing, and move to the next question only after successful queueing.
- Lead with readable choices, authors, status and placement. Keep exact evidence and links available without using opaque identifiers as labels.

## Capabilities

### Modified Capabilities

- `live-review`: Make the browser's pass controls, question workflow and evidence accessible on desktop and narrow screens.

## Impact

Browser interaction, browser scenarios and reviewer instructions only. No terminal, host, protocol, persistence, authorization or release changes. Neither navigation nor queueing sends feedback.
