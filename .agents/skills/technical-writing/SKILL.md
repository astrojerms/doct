---
name: technical-writing
description: Write, edit, or review technical documentation using the Google Developer Documentation Style Guide. Use for READMEs, quickstarts, tutorials, how-to guides, API and CLI references, design documents, and troubleshooting guides.
---

# Write technical documentation

Help the reader complete a task, understand a concept, or make a decision.
Follow explicit project style rules first, then the
[Google Developer Documentation Style Guide](https://developers.google.com/style).
For terminology questions, see [Google's word list](https://developers.google.com/style/word-list).
Use the guidance below offline. Look up a specific rule when you need it.

## Identify the reader and the goal

1. Determine who the reader is, what they already know, and what they need
   to do next. Use the request and nearby documentation. Ask a focused
   question only if the answer would change the instructions materially.
2. Check the facts against the relevant version of the product, its source,
   or its specification. Preserve exact names, defaults, units, limits,
   compatibility constraints, and warnings. Flag gaps instead of guessing.
3. Choose the smallest useful deliverable. For a rewrite, preserve meaning
   and scope. For a review, report problems and proposed fixes without
   editing the document unless asked.

## Choose a structure

Lead with the answer or outcome. Put prerequisites before the first action
that depends on them. Use the structure that fits the reader's goal:

- **README or quickstart:** Explain what the product does. Show one path
  from installation to a recognizable result. Link to the details instead
  of listing every option or narrating every keystroke.
- **Procedure or tutorial:** State the goal, walk through a realistic task,
  and show how to verify the result. Include cleanup if the task leaves
  resources behind.
- **Reference:** Start with the interface or syntax. Group related inputs,
  defaults, outputs, and errors. Show a representative example.
- **Concept or design:** Explain the problem and the model or proposed
  decision. Give a concrete example. Distinguish current behavior from
  proposals and explain the tradeoffs that affect the reader.
- **Troubleshooting:** Start with an observable symptom. Show how to
  distinguish likely causes, fix the problem, and confirm recovery.

Use one page title and nest headings without skipping levels. Write
[headings in sentence case](https://developers.google.com/style/headings).
Start a task heading with a base verb, such as “Configure retries.” Use a
noun phrase for a concept, such as “Retry limits.”

## Write clear instructions

- Address the reader as _you_. Prefer active voice. Name the component
  that performs an automatic action so readers know what they control.
- Use plain, conversational US English and serial commas. Keep paragraphs
  focused. Define unfamiliar terms on first use. Avoid idioms, stereotypes,
  and words that minimize effort, such as _simply_ and _obviously_.
- [Distinguish requirements from recommendations](https://developers.google.com/style/prescriptive-documentation).
  Use an imperative or _must_ for requirements, _we recommend_ for advice,
  _can_ for options, and _might_ for possible outcomes. Don't turn an
  ambiguous _should_ into a requirement without evidence.
- In a [procedure](https://developers.google.com/style/procedures), put the
  condition and location before the action. Warn about loss or cost before
  the step that causes it. Follow the action with the observable result.
- Number steps that depend on order. Use a sentence for a single step and
  bullets for unordered items. Keep items parallel. Start optional steps
  with “Optional:”.

## Format examples and links

- Use [code formatting](https://developers.google.com/style/text-formatting)
  for identifiers, paths, flags, commands, and literal input. Preserve their
  exact spelling and capitalization.
- Focus on the task. Name [UI elements](https://developers.google.com/style/ui-elements)
  only when it helps the reader. Use bold for visible labels and match their
  spelling. Unless project rules specify otherwise, match the capitalization
  except in two cases: Use sentence case for an all-uppercase label, and
  use sentence case for all labels you mention together if their capitalization
  is inconsistent. For example, for a button labeled REFRESH, write “Click
  **Refresh**.”
- Separate commands from output. Use fenced code blocks with the language
  name. Omit shell prompts from copyable commands. Prefer concrete, safe
  sample values. If readers must substitute a value, use a descriptive
  [placeholder](https://developers.google.com/style/placeholders) such as
  *`PROJECT_ID`*. After the command, explain what to substitute.
- Make [links and images accessible](https://developers.google.com/style/accessibility).
  Write link text that makes sense on its own. Describe the purpose of
  informative images in alt text. Include essential information in the text,
  not just in screenshots, colors, or spatial directions.

## Example: Edit an instruction

Before: “You should simply click the green Save button on the right if you
want to keep your changes. A confirmation will be displayed.”

After: “To keep your changes, click **Save**. The app displays a confirmation.”

The revision puts the goal first, identifies the control by its label, and
states what the app does. It doesn't invent the confirmation text.

## Check the result

1. Follow the document from the reader's starting point. Check for missing
   prerequisites, inconsistent terms, ambiguous pronouns, and repeated steps.
2. Check commands and examples in a safe, authorized environment when
   possible. Don't run a destructive operation to verify prose. Check links,
   including links to headings you renamed. State what you couldn't verify.
3. Deliver the requested document or edit without a style report. For a
   review, prioritize errors that could lead readers to a wrong result.
   Give the location, impact, and a concrete correction for each finding.
