## Why

A reviewer should be able to ask about the entire worker diagram, table, or code sample, not just the nearest sentence. An agent should get the exact source evidence and keep the discussion attached after moving a uniquely named object.

## What changes

- Admit whole HTML figures, tables, and preformatted code blocks with unique, explicit authored IDs.
- Use the existing draft, submission, discussion, and agent reply workflows for whole-object feedback.
- Preserve the original selection and show uncertain placement without attaching to another object.

Related: [#152](https://github.com/astrojerms/doct/issues/152). No scripted runtime, SVG member/region selections, or change to Markdown artifact identity.
