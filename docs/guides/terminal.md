# Terminal review

Run `doct tui plan.md` to review a local file offline. Use `?` for help,
`:` for commands, and `q` to quit. See [terminal keys](../reference/keyboard-shortcuts.md#terminal-keys)
for shortcuts by task. For scripts or pipes, use
[`read`](../reference/cli.md#read-a-document) and the
[review commands](../reference/cli.md#review-commands) instead. `tui` needs a
terminal for both input and output.

## Post a comment and a multiline reply

With [doct installed](../../README.md#install-or-upgrade), try this temporary
Markdown file. No account or server is needed.

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf 'Use **one database** per worker.\n' > "$work/plan.md"
doct tui "$work/plan.md" --author Sam
```

1. Move the cursor to the `o` in **one** with the arrow keys. Press `v`,
   then `l` twice. The selection includes the character under the cursor,
   so it now covers **one**.
2. Press `c`, type `Why only one?`, and press Enter. If you enabled
   confirmations, press `y` after Enter for each message.
3. On the new thread, press `r` and type `One per worker.` Press **Ctrl-J**
   for a new line, then type `Each worker owns its writes.`
4. Press Tab to check the passage or discussion without leaving the draft.
   Press Enter to send. Look for your reply under the question.
5. Press `q` to quit. In the same shell, inspect the saved thread:

   ```sh
   doct threads "$work/plan.md" --json
   ```

Here's the same layout with the [stalled-job design](diagrams-and-images.md#try-the-terminal).
Use the active margin mark to match a thread to its passage.

![The terminal shows “Only the current claim can finish the job.” beside Sam's question and Mira's reply about checking the token and expiry.](../images/terminal-comment.png)

## Join a live review

Use the printed base URL of a [live review](browser.md#live-browser-review),
for example `doct tui http://127.0.0.1:7331 --author Jo`.

- **Local file or open session:** If you omit `--author NAME`, doct uses
  `DOCT_AUTHOR`, then your [saved name](discussions.md#remember-a-display-name),
  then `local`.
- **Protected session:** [Sign in from the terminal](sharing.md#join-from-the-cli-or-terminal).
  Your authenticated name and role apply instead.
- **Presentation:** If the URL came from `demo`, `present`, or `resume`, use the
  [presentation keys](../reference/keyboard-shortcuts.md#presentation-keys)
  to queue comments and replies together. While submissions are open,
  `r`, text, and Enter queue a reply. Press `V` to preview, then `s` to
  send or `K` to [enable local recovery](../getting-started/working-with-agents.md#save-a-private-round).
  Press `J` on a new reply alert to visit the message. The posting and
  recovery steps below describe ordinary messages, not queued reviews.

## Answer a design question

Press `P` or use `:` to find **Questions**. To jump to a specific prompt,
press `:` and search by kind, such as `parameter`, or by ID, such as
`Question retries`. Choose a result with the arrow keys and Enter.
Step through prompts with `n` and `p`, scroll with `j` and `k`, and
check the IDs. Press Enter in the question view to
visit the fence. Press `t` in the document for raw source. `v` selects
text and `Y` selects an artifact; neither answers a question. Press `P`
to return. Use `[` and `]` to choose a submitted answer and `r` to visit
its discussion.

To answer, use doct v0.21.0 or later and the printed `doct tui URL`
command for an [open presentation](questions.md#try-a-migration-review),
not a file path, ordinary server, workspace, or finished presentation.

1. In **Questions**, press `a` to start or revise an answer. Use Page Up
   and Page Down to read long choices.
2. Use Up and Down to move and Space to select or toggle an option.
   In a ranking, `+` moves the selected option up and `-` moves it down.
   For a parameter or clarification, type the value directly.
3. Optional: Press Tab to add an explanation. Ctrl-J inserts a newline
   there. Press Tab to return to the choice. Ctrl-K starts
   [private recovery setup](../reference/configuration.md#presentation-draft-recovery).
4. Press Enter to queue the answer privately, even for a checklist with
   nothing checked. If a field is invalid, correct it and try again.
   Esc cancels the edit; confirm when prompted to keep the prior item.
5. Press `V` to inspect the whole review. Press `e` to revise, `d` then
   `y` to remove one item, or `s` to send the displayed review. Finish
   is [a separate action](../getting-started/working-with-agents.md#finish-or-reopen-the-review).

If the source changes before sending, use `r` on each stale answer in the
preview or Ctrl-R during an edit. Inspect the current question before
confirming with `y`. Only an unchanged, unique question can be reselected.
If it changed, remove the old item and choose again. If you already sent
but lost the receipt, [retry that same send](../getting-started/working-with-agents.md#recover-a-send-or-finish)
instead.

## Choose a reading view

Press Ctrl-L to cycle through the views, even while selecting or drafting.
Check the status bar for the active pane, connection, and available keys.

| View | What you see | What Tab does |
| --- | --- | --- |
| Review (default) | Document and discussion side by side at 128×44, only the active pane at 80×24. | Switch between panes. |
| Focus | Only the discussion. | Switch to Reader. |
| Reader | Only the document. | Switch to Focus. |

To find reading preferences, press `:` and type `settings`. Use the arrow
keys and Enter to choose a view, density, or theme. For a shorter list,
search for a specific choice, such as `View: Reader`. `*` marks the current
choice. These reading changes last for this session. Set
[reading preferences](../reference/configuration.md#terminal-and-server-settings)
to save a density or theme.

### Navigate the document

- Press Page Up or Page Down to move a screenful in the focused pane.
- Press `o` to jump between headings. Rendered Markdown omits heading `#`
  markers, indents lists, and sets off quotes and links. Tables align under
  headers or reflow by row and column. Code panels preserve indentation
  and blank lines, with language labels and
  [syntax highlighting](diagrams-and-images.md#compare-code-and-tables).
- On a Mermaid drawing, press `t` to inspect its source and `t` again to
  return. Use `v` on the source for exact wording or `Y` for the
  [object or arrow](workflows.md#discuss-an-artifact). Flowcharts, sequences,
  states, and entity relationships render as Unicode drawings offline or
  live. If a drawing won't fit, try Reader or read the source shown instead.
- To see a [local thumbnail](diagrams-and-images.md#terminal-image-previews),
  grant the image at startup, for example `doct tui plan.md --asset img/panel.png`.
  Use Light or Dark in a Unicode terminal with 256 colors or truecolor.
  Without a grant or on a URL, you get the description and status, not a
  download.

### Follow a discussion

1. Use `[` and `]` to visit threads, even if marks overlap. In the document
   margin, `│` marks a highlighted passage and `›` the active one. If someone
   removes the mark or doct can't place it reliably, the discussion card
   still shows the quote and placement status.
2. Focus the discussion and use Page Up and Page Down to read long replies.
   Check who wrote each message and when (UTC). Later edits and your unsent
   draft appear separately.
3. Press `m` for **Thread details and messages**. Check full IDs and
   timestamps, use `n` / `p` to compare replies, and press Esc to return.
   Even a highlight without messages has a thread ID.

## Find unread discussions

To catch up on open questions for `sam`, press `a`, type `sam`, and press
Enter. Cycle `s` to open threads, then press `z` for the next unread thread.
Press `C` to clear search and filters.

To mark a thread read, visit with `[` or `]`, enter the discussion with Tab
in normal mode, open its messages, or navigate to it from search. Filtering,
resizing, changing density or theme, cycling views with Ctrl-L, and using
Tab while selecting or drafting don't count as visits.

Search visits each matching discussion once, not once per occurrence.
Press `m` for controls on the first matching message. A hit in hidden syntax
or a text thread inside a drawing reveals the original passage in raw mode.
Press `t` to return. If the outline becomes stale, press Esc and reopen it
with `o`.

## Answer requests and review proposals

Use `@handle` in a message to mention someone. Press `i` for your inbox,
`I` for notifications, or `S` for a review summary. In these views and in
proposals, use `n` / `p` to choose, `j` / `k` to scroll, and Space to page
through. In the summary, Enter visits the discussion or opens the diff for
a pending proposal.

### Request or respond to a review

To request review or suggest an edit, first visit an **open thread attached
to a text passage**. You can assign an artifact thread with `=`, but for a
change to a diagram, start a separate thread on the
[source passage](diagrams-and-images.md#choose-a-target).

- **Request review:** As an editor, press `Q`. Enter the handle and then
  the question, pressing Enter after each. If the recipient is abbreviated,
  press Ctrl-T while composing to inspect the exact handle. Use Left and
  Right or Page Up and Page Down to read it, and Esc to return to your question.
- **Respond:** On a request addressed to you, press `m`, select the request
  with `n` / `p`, and press `c` to complete or `a` to approve. Enter evidence.
  Neither action edits the source.
- **Suggest a change:** Press `+`, type the replacement, and press Enter.
  To propose deleting the passage, leave the field empty, press Enter, then
  `y`. A proposal doesn't change the document until accepted.

### Inspect a suggestion

1. Press `p` in normal mode on the thread, or open a pending proposal from
   **Summary**. Check the proposal ID and target.
2. Page through the **entire** `-` / `+` diff with Space. Read escapes such
   as `\n`, `\r`, and Unicode escapes as part of the quoted text.
3. **Accepting changes the source.** If permitted, press `a` to accept or
   `r` to reject. Check the action and press `y` to confirm or Esc to cancel.
   **On Windows**, type the six displayed digits instead of `y` (no Enter).
   If you mistype the code or resize the terminal, press Esc and reopen the
   proposal to try again.

![The proposal viewer compares the original claim rule with Mira's replacement requiring a matching token and an unexpired claim. Here a accepts and r rejects.](../images/terminal-suggestion.png)

If you need a local editor, open the original file with `doct tui PATH` and
inspect the same proposal there. If an action is stale, reopen the discussion
and check what changed before deciding.

### Compare since your last pass

Requires doct v0.20.0 or later. Press `O` or F6, or choose **Compare since
your pass** from the `:` palette, to open the read-only **Comparison**
panel. F6 also works while you're writing a draft and leaves the draft
unchanged. The header shows **Baseline: missing**, **available**, or
**unavailable** with a reason, and a **Pass** line says where the pass came
from. Without a baseline, the panel shows the full current document and
all remaining work.

| Task | Keys |
| --- | --- |
| Next or previous change | `n` / `p` (or → / ←) |
| Scroll | `j` / `k`, `g` / `G`, Space |
| Show raw source of both sides | `t` |
| Toggle the full current document | `F` |
| Go to the change in the document | Enter |
| Show remaining work | `w` |
| Recompute after **Outdated** | `u` |
| Close the panel | Esc, `O`, or F6 |
| Follow a thread's evidence | `>` on a thread card or message details; `n` / `p` to choose, Enter to go, `<` to return to the original quote |
| Show an applied change | `>` in an accepted proposal if the revision and replacement still match. Hidden ranges open in raw source. `▏` marks an insertion point. Press `<` to return to the original quote. |
| Decide a proposal | `p`, then `a` or `r`, then `y` |
| Request another round | `Q` on an open thread attached to a text passage |

For a local file, reopening the panel checks your pass and its history
entry again. If nothing changed, you return to the same position.

Rows start with `- ` for old text (inert, not in current source), `~ ` for
changed text, and `+ ` for added text. **source change · rendered position
not shown** marks edits that can't be placed in the rendered view, and
**coarse** marks a large rewrite. If the file or discussion changes while
the panel is open, it shows **Outdated** and waits for `u`.

Proposals show `pending`, `applied at REV`,
`accepted · result unknown`, or `rejected`. Address evidence shows
`reported addressed · not verified`.

- **Local file:** press `M` in the panel, or choose **Mark reviewed** from
  the `:` palette, to mark your durable pass, the same one
  [`doct round`](revision-history.md#review-since-your-last-pass) uses.
  Check the name, revision, and number of visible discussion records, then
  press `y`, or Esc to cancel. If anything changed, the mark is refused;
  press `u` to inspect the new state. This works on a plain Markdown file
  too, without creating a review.
- **Connected session:** Mark reviewed isn't offered. Press `K` to keep a
  pass for this session. In open loopback reviews and trusted local
  presentations, `S` saves it encrypted under `doct/passes/` in your
  configuration directory, separate from drafts, and shows a one-time code.
  `R` restores it with the code after you confirm its origin and save time,
  and `X` discards it. Protected, remote, and workspace reviews keep the
  pass in memory only. A saved pass holds the inspected Markdown, its
  revision, record fingerprints, origin, listener instance, and save time.

Accepting, rejecting, replying, and requesting never mark a pass.

## Confirm changes and recover edits

For deletion, mark removal, undo, or [purge](discussions.md#purge-retained-content),
read the target and scroll to the end of the warning (`G` on a small screen).
Press `y` for deletion, mark removal, or undo. Only uppercase `Y` confirms
**irreversible purge**. Esc cancels or goes back.

**Edits to existing messages stay in memory only.** If a message changes
while you're editing it:

1. Press Esc to keep your input, then `R` to read or copy it in this session.
   Use `j` / `k` to scroll and `n` / `p` to switch drafts. You can't send
   from this view.
2. If the message is still available and editable, return to `m`, select
   the same message, and press `E` to retry.
3. Compare your input with the current message before saving. If the
   original changed, only your input returns. After withdrawal or purge,
   you can recover your own input, not the original text from the editor.

## Select exact Markdown

Selections include the exact source between the first and last selected
characters, including intervening markup and original line endings. Tabs,
wide characters, and letters with combining accents each take one cursor
step. Wraps, margin marks, and table padding add no bytes.

For example, select the second `one database per worker` in
`Café one database per worker; one database per worker.` Resize the window,
change density with `:`, and return to the document. On unchanged Markdown,
the selection still starts at UTF-8 byte 31 (counting from zero), even if it
now spans two rows.

Generated labels, drawing cells, and thumbnails can't start or end a text
selection. If a boundary can't be mapped to source, press Esc to cancel,
press `t`, and select in raw mode. Use the browser or `doct reattach` to
move a text thread.

## Keep writing while you read

Tab and Ctrl-L keep your draft, insertion point, and original target.
Typing still goes into the draft, not the pane you're looking at. In a
multiline draft, Page Up and Page Down move the caret through the draft
without editing or sending it. Up and Down still scroll the discussion. A new
reply scrolls the discussion you're answering to the latest message. In
terminals with bracketed paste, pasting multiple lines inserts text without
running shortcuts or sending. Only actual line breaks, not screen wraps,
become part of the message.

To recover a saved comment or reply after exiting, see
[Resume a draft](../reference/configuration.md#resume-a-draft). In a running
review, use the steps below instead.

### If a draft is stale or a send isn't confirmed

The terminal follows saved edits and discussion changes and reconnects after
an interruption. If the Markdown changes or an open server restarts during
the **same review**, inspect the new document before posting.

1. Press Esc in the **stale or unconfirmed** draft to keep the text. In an
   ordinary, current draft, Esc discards it instead.
2. If a send wasn't confirmed, check whether the message is already there.
   Enter won't resend an unconfirmed draft. Use `[` and `]` to visit threads
   and `G` in the discussion to see the latest message.
3. In normal mode, press `R` to read or copy kept text without sending it.
   This also works if a thread closed or disappeared, including during the
   same protected login. To resume writing, return to normal mode and use
   the matching action:

   | Draft | How to resume in the same review |
   | --- | --- |
   | Text comment | Press `v`, select the passage again, then press `c`. |
   | Artifact comment | Press `Y`, choose the intended target again, then press Enter. A text selection won't recover an artifact comment. |
   | Reply | Return to the same open thread and press `r`. |

4. Check the recovered message and target. If the message was saved, press
   Esc in the recovered draft to discard the copy. Only press Enter if
   you're sure the message is missing.

If someone made the first post while you were typing, only an ongoing new
text-passage comment can continue on an unchanged selection. For an artifact,
copy the kept text with `R` and start again with `Y`. See
[what changes when the review gets an ID](../reference/configuration.md#check-the-target-before-posting).

### If the review disappears or is replaced

Esc opens your typed text read-only. Scroll with `j` / `k` or jump with
`g` / `G`. **Copy it before pressing Esc again** to dismiss it. A replacement
review can't restore or send that draft, even if it uses the same thread IDs.
Text you already kept with Esc remains readable with `R` under the same
author and session, without original targets or message prefills. A change
of protected login ends the review.

## Open the local file in an editor

1. Before starting `doct tui`, set `EDITOR` to a program that accepts
   `+LINE` and an absolute path, for example `export EDITOR=vi`. doct splits
   arguments on whitespace without shell expansion.
2. In a local single-file review, move to the passage and press `e`. If a
   rendered row has no known source line, press `t` and move to the line in
   raw mode first.
3. Save and exit the editor to return to the review.

URL sessions and workspaces never open a local editor. This handoff doesn't
record checkpoints or open discussions. In Vim, invoke
[the plugin](../integrations/vim.md) explicitly. For the built-in source
editor, run [`doct edit PATH`](workflows.md#edit-markdown-and-compare-designs)
separately.
