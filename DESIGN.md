# Doct design: Working Margin

A review is a document with a conversation in its margin. The document stays
legible on its own; an explicit thread marker connects the text and replies.
[Product context and baseline evidence](docs/development/product-ux-audit.md)
explain the workflow and terminology this design preserves.

## Direction contract

- **Thesis:** Keep the document primary and keep its active conversation
  near the passage. Do not turn the review into a queue of tickets.
- **Own world:** On the Web, use a cool neutral toolbar, reading field and
  conversation margin. Reserve indigo for the active passage, focus and
  primary actions. Use a readable sans-serif document face and monospace
  for exact source evidence. Light and dark use the same hierarchy.
- **Story:** Read, find the exact thread, reply, and return to the same
  passage. If the passage moved, compare source evidence without moving the
  thread until confirmation.
- **First viewport:** Give the document the larger area and align numbered
  marks with their discussions. Keep the desktop toolbar compact. Keep
  **Document** and **Threads** labeled in compact layouts and expose named
  tools without relying on hover.
- **Form:** Working Margin with Proof Strip as the reattachment decision,
  approved from the code-led comparison (`seed:78d8faffa0d89b28`).
- **Finish:** “unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance”

## Tokens and components

| Role | Treatment |
| --- | --- |
| Toolbar, reading field, conversation | Quiet neutral surfaces, differentiated by tone and dividers. Use CSS roles rather than repeating literals in components. Explicit and system appearance remain independent from review storage. |
| Secondary Web tools | Use one icon vocabulary with accessible names, hints on hover and keyboard focus, and visible labels in **Tools** on compact or no-hover layouts. Keep shortcuts truthful and consequential actions labeled. |
| Focus, passage, state | A visible focus outline and an annotation number distinguish the active thread. Pair semantic color with status text. Connection, placement, thread status and draft persistence remain independent. |
| Type and space | Use local font stacks and a bounded reading measure. Prefer spacing and one divider to stacked containers. Allow exact names to wrap. |
| Thread and message | A flat message list; separate author, time, and message. Match the visible thread number to the navigation target; never infer attachment from a quote. Keep consequential actions labeled and reachable by keyboard. |
| Proof Strip | Separate numbered choices, aligned wide and stacked narrow. Keep source-only and position cues with the choice and exact bytes under **Source details**. Keep Cancel, paging and the single commit control reachable. Changing the selected option does not write. |

## Native surfaces

- **TUI:** Use the emulator's font and background in default mode. Explicit
  light and dark palettes share the plum identity; 16-color and monochrome
  views preserve labels and focus cues. Keep motion and focus keys stable.
  Read rich content with its current fallbacks; compact views give priority
  to the active pane, draft state, and available actions.
- **CLI:** `reattach-candidates --format human` opts into reading-oriented
  context and labeled evidence. Plain output is safe to pipe and copy. It
  never prompts, paints terminal control sequences, or writes a review.
  Existing default stdout, JSON, stderr, and exit meanings remain stable.

Changing this surface does not change authorization, matching, draft
persistence, review file versions, or defaults for scripted commands.
