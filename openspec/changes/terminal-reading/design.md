# Terminal reading design

## Separate the view from the content

Use the existing terminal model. Reader gives the document the available pane, Focus gives it to the discussion and Review starts side by side where both are usable. When Review no longer fits, show the active pane instead of stacking two short panes. Widening restores the split, not a different view. Keep rendered versus raw independent of this choice. Track the document position by source, the discussion by thread and message, and the draft by its own target and caret. A redraw is not a visit or an action.

Budget space for labels, controls and visible input before laying out the panes. Reserve a stable gutter outside the text so a new highlight need not change wrapping. Spend spare columns on margins rather than stretching prose across a wide screen. Respect a chosen reading width as a ceiling; automatic width should fit a typical paragraph in a column of roughly 70–80 cells when space permits. Automatic density gives roomy windows the comfortable spacing and conserves space in small windows. Sacrifice decoration before content or essential controls.

## Render blocks, select bytes

Keep the local passive Markdown renderer and its mapped runs. Carry heading depth and block boundaries into layout. Use weight, level cues and whitespace, not a single accent color, to separate sections. Distinguish prose, quotations, lists, inline formatting and code. Wrap prose at word boundaries using measured grapheme widths; break overlong tokens only between graphemes. Preserve explicit breaks and preformatted lines. Measure table columns in cells, including empty columns. Align them when they fit; otherwise show cells in source order with enough context to identify their column and row. Wrapping an entire wide grid as a string loses that context.

Separate the measured width of a grapheme or tab from its single cursor stop and exact source interval. Padding, generated labels, column separators and gutter marks have no source interval. Keep mapped cells in source order even in a narrow table. Never derive a quote from painted rows: slice the displayed revision between the outer boundaries of the two endpoint cells. Preserve both endpoint intervals and direction through reflow; never substitute the nearest cell for an unavailable endpoint. Raw mode continues to expose syntax, whitespace and empty source lines without Markdown styling or block spacing.

Project each attached mark separately before combining any overlapping visual highlights. Use that same projection for the gutter, active treatment and navigation. Don't infer a mark from matching words. Unplaced threads, removed marks and ranges that split a displayed grapheme must not paint a false target. Keep the quote and explanation available in discussion.

## Keep navigation and input independent

Use terminal attributes and text cues as well as contrasting foreground/background pairs. System appearance leaves palette choice to the terminal. Preserve cursor, selection and active-thread distinctions over styled text and restore the pane style after each run. Treat every supplied label, quote and body as untrusted, including in details. Keep stable IDs for targeting, links, proposal inspection and confirmations even where the ordinary reading view omits them.

Route a dedicated view key separately from text entry. Keep the editable text distinct from wrapped rows so caret movement, real newlines and bracketed paste never turn into commands or synthetic sends. Keep submission, cancellation and required confirmations explicit. Do not change input framing, editor handoff or proposal display guards to make shortcuts easier to handle. Keep existing private settings and recovery boundaries: protected and unsent presentation work stays in memory; no layout change can authorize a stale submission.

## Evidence

Check measured rows, source intervals, styles and input transitions with focused tests. In a real terminal resize between wide and narrow layouts, compare densities and themes, navigate a marked passage and edit a reply. Inspect the saved quote, byte start and message through the CLI, not just the terminal's own rendering. Exercise existing local, live, workspace, presentation and guarded-action journeys.
