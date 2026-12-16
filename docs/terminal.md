# Terminal review

Run `doct tui plan.md` to read offline. See [Terminal keys](#terminal-keys)
for the full shortcut list. Try the
[stalled-job design](rich-documents.md#try-the-terminal) for a tour
of the drawings, table, code and optional image preview. Or try the
multiline editor with just [doct](../README.md#install-or-upgrade) on `PATH`:

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf 'Use **one database** per worker.\n' > "$work/plan.md"
doct tui "$work/plan.md" --author Sam
```

Move to the `o` in **one**. Press `v`, then `l` twice to select **one**,
including the character under the cursor. Press `c`, type a question and
press Enter. If you've enabled confirmations, press `y` after Enter for
each message. Press `r`, type a reply, press **Ctrl-J** for a new line
and continue typing. Press Tab to check the passage or discussion, then
Enter to send the reply. Quit with `q` and
inspect the result with `doct threads "$work/plan.md" --json`.

To join a [live review](browser.md#live-browser-review) instead, use its printed base
URL, for example `doct tui http://127.0.0.1:7331 --author Jo`.
For a local file or an open session, `doct tui PATH|URL [--author NAME]`
uses `DOCT_AUTHOR`, the [saved default](discussions.md#remember-a-display-name), then
`local` if you omit `--author`. A [protected session](sharing.md#join-from-the-cli-or-terminal)
uses your authenticated name and role instead.

If the URL came from `present` or `resume`, use the [Send review keys](present.md#send-a-review)
for new passage and artifact comments. The posting and draft recovery instructions below
describe ordinary messages.

`tui` needs a terminal for both input and output. For scripts or pipes,
use [`read`](cli.md#read-a-document) and the [review commands](cli.md#review-commands).

## Choose a reading view

**Ctrl-L** cycles through these views, even while selecting or drafting:

- **Review** is the default. At 128×44 the document and discussion sit
  side by side; at 80×24 only the active pane appears. Press Tab to switch
  panes. The status bar shows focus, connection and relevant keys.
- **Focus** gives the whole reading area to the discussion.
- **Reader** shows only the document. Tab switches between Reader and
  Focus, regardless of window size.

Press `:` and type `View` to jump directly to **View: Reader**, for
example. Try **Density: comfortable** or **Theme: light** the same way.
`*` marks the current choice. These choices last for this session only;
set [reading preferences](preferences.md#reading-preferences) to save a density or theme.

Use `o` to jump between headings. Rendered Markdown shows the heading
labels without `#` markers, indents lists and sets off quotes and links.
Tables line up under their headers or reflow by row and column. Code
panels keep indentation and blank lines, with language labels and
[syntax highlighting](rich-documents.md#compare-code-and-tables).

Follow Mermaid flowcharts, sequences, states and entity relationships
as Unicode drawings, offline or live. Press `t` on a drawing to inspect
its fence and `t` again to return. Use `v` on the source for exact wording,
`Y` for the [object or arrow](workflows.md#discuss-an-artifact). If a drawing won't
fit, try Reader or read the source shown instead.

With a local file, `doct tui plan.md --asset img/panel.png` also opts into
a [thumbnail](rich-documents.md#terminal-image-previews) of that image
in light or dark on a Unicode terminal with 256 colors or truecolor.
Without a grant or on a URL, you get the description and status, not
a download.

Use `[` and `]` to follow discussions, even when two marks overlap. In
the document margin, `│` marks a highlighted passage and `›` the active
one. If someone removes the mark or doct can't place it reliably, the
discussion card still shows the quote and placement status. Each message
shows who wrote it and when (UTC), separately from later edits and
your unsent draft. Press `m` for **Thread details and messages** to check
full IDs and timestamps. Even a highlight with no messages has a thread
ID. Use `n` and `p` to compare replies, then Esc to return.

## Terminal keys

On Windows, if a shortcut can't open a text field, commands pause so the
text you type won't trigger another action. Press Esc to resume or Ctrl-C to quit.

| Keys | Action |
| --- | --- |
| `?` / `q` | Show help / quit in normal mode; Ctrl-C requests exit from any mode |
| `:` | Commands: type to narrow the list, use arrows and Enter, Esc to dismiss |
| `:` with a local image grant | Search for `image previews` to hide or show thumbnails for this session |
| `:` on a live URL | [Join presence](offline-sync.md#see-whos-here) (Enter to check your name and audience, then `y` to join), Live participants or Leave presence |
| `F8` on a live URL | Leave presence, even while saving or waiting for a refresh |
| `/`, then Enter | Search source and discussion; `n` / `N` for next / previous result |
| `f` / `a` | Filter by author / assignee. Use Ctrl-U to clear a field, Enter to apply. |
| `s` / `w` / `C` | Cycle status (any, open, resolved) / toggle unread / clear search and filters |
| `o` | Markdown outline: choose with arrows or `j` / `k`, then Enter |
| `z` | Next unread discussion |
| `B` | [Resume a saved comment or reply](preferences.md#resume-a-draft) |
| `R` | Read or copy drafts kept with Esc in this session, including edits. Use `j`/`k` to scroll, `g`/`G` for top/end and `n`/`p` to switch drafts. |
| `h` `j` `k` `l` or arrows | Move left, down, up, right |
| `g` / `G`, `0` / `$` | Go to top / bottom, start / end of row |
| `t` | Switch between rendered Markdown and raw source, including the current drawing's fence |
| `v`, then movement | Select a passage in either direction |
| `c` / `H` | Comment on the selection / highlight it without a message |
| `Y` | Browse [artifact targets](workflows.md#discuss-an-artifact), including image regions |
| `[` / `]` | Visit the previous / next thread and follow its target when attached |
| Ctrl-L / Tab | Cycle Review → Focus → Reader → Review / switch panes, including during selection or composition |
| `r` / `x` | Reply to an open thread / resolve or reopen the current thread |
| `i` / `I` / `S` | Inbox / notifications / review summary |
| `=` / `-` | Assign a handle / clear the assignment |
| `Q` | Request review: enter the handle, then the question, pressing Enter after each |
| `c` / `a` on a request in messages | Complete / approve with evidence |
| `+` | Suggest replacement text; for deletion leave empty, press Enter, then `y` |
| `p` in normal mode | Review proposals on the current thread |
| `m` / `T` | Open thread details and messages / open trash. Use `n` and `p` to choose next and previous, `j` and `k` to scroll. |
| In messages: `E` / `d` / `L` | Edit the selected message (Ctrl-U clears the text) / withdraw it / show a copyable link |
| `U` / `D` in normal mode | Remove the current highlight / delete the entire thread |
| `u` | Undo on the current thread, selected message or trash entry, depending on the view |
| `P` in messages or trash | Preview [purge](discussions.md#purge-retained-content) on a local path only |
| `A` | Save a display name with Enter; submit empty to clear it. Presentation: change reviewer for this run only. Not in protected sessions. |
| Ctrl-J in a message | Insert a newline **without sending** |
| Left / Right, Ctrl-P / Ctrl-N in a message | Move by character, or to the previous / next line |
| Backspace / Ctrl-U | Delete the previous character (join lines at the start of a line) / clear the draft |
| Up / Down, Home / End while typing | Scroll the discussion by line or jump to its start / end without moving the insertion point |
| Enter / Esc | Take the indicated step (send, queue, save or prompt for confirmation) / cancel or go back. Esc also cancels a selection. |
| `e` | Open the local file in `$EDITOR` at the passage |

## Find unread discussions

For example, press `a`, type `sam`, press Enter, cycle `s` to open
threads and press `z` for next unread. To mark a thread read, visit it
with `[` or `]`, enter the discussion with Tab in normal mode, open its
messages or navigate to it from search. Filtering, resizing, changing
density or theme, cycling views with Ctrl-L and using Tab while selecting
or typing a draft don't count as visits. Search visits each matching
discussion once, not each occurrence in its messages.
Press `m` for controls on the first matching message. A source hit in
hidden syntax or a text thread inside a drawing reveals the original
passage in raw mode. Press `t` to return. If the outline becomes stale,
press Esc and reopen it with `o`.

## Answer requests and review proposals

Use `@handle` in a message to mention someone. In inbox, notifications,
summary and proposals, use `n`/`p` for next/previous, `j`/`k` to scroll
and Space to page through. Enter visits the discussion or, on a pending
proposal in the summary, opens its diff. To answer a request, open `m`,
select it with `n`/`p`, then use `c` or `a` and enter evidence.

Check the proposal ID, target and **entire** `-`/`+` diff. Quoted text
shows escapes such as `\n`, `\r` and Unicode escapes. Page through with
Space. When permitted, press `a` to accept or `r` to reject. Check the
action, then press `y` to confirm or Esc to cancel. **On Windows**, type
the six digits shown instead of `y` (no Enter). If you mistype the code
or resize the terminal, press Esc and reopen the proposal to try again.
If you need a local editor, open the actual file with `doct tui PATH` and
inspect the proposal there. If the action is stale, reopen the discussion
and check what changed before deciding.

## Confirm changes and recover edits

For deletion, mark removal, undo or [purge](discussions.md#purge-retained-content),
read the target and scroll to the end of the warning (`G` on a small
screen). Press `y` for deletion, mark removal or undo; only uppercase `Y`
confirms irreversible purge. Esc cancels or goes back. If a message changes
while you're editing, press Esc to keep your work in memory. Press `R`
to read or copy it in this session. Use `j`/`k` to scroll and `n`/`p` to
switch drafts. This view can't send changes. After withdrawal or purge,
you can recover your own input, not the withdrawn text that filled the
editor. If the message is still available and editable, use `m`, select
that same message and press `E` to retry. If the original text changed,
only your input returns. Compare with the current message before saving.
**Edits to existing messages** are memory-only.

## Select exact Markdown

Selections include the exact Markdown **between** the first and last
selected characters, including intervening markup and original line endings.
A tab, wide character or letter with a combining accent takes one cursor
step. Wraps, gutter marks and table padding add no bytes. Generated
labels, drawing cells and thumbnails can't start or end a selection.
Try selecting the second `one database per worker` in
`Café one database per worker; one database per worker.` Resize, change
density with `:` and return to the document. On unchanged Markdown the
selection still starts at UTF-8 byte 31 (counting from zero), even if
it now spans two rows.
If a rendered boundary can't be mapped to source, cancel the selection
with Esc, press `t` and select in raw mode. Use the browser or
`doct reattach` to move a text thread.

## Keep writing while you read

When someone replies to the thread you're answering, the discussion
scrolls to the latest message. Tab and Ctrl-L keep your draft, insertion
point and original target. Typing still goes into the draft, not to the
pane you're looking at. In terminals with bracketed paste, pasting multiple
lines inserts text without running shortcuts or submitting. Only actual
line breaks, not screen wraps, become part of the message.

The terminal follows saved edits and discussion changes and reconnects
after a live session is interrupted. If the Markdown changes or an open
server restarts while you type **in the same review**, inspect the new
snapshot. Press Esc to leave the stale draft, then select again and press
`c`, or choose the same thread and press `r`, to recover the text. Check
the target before pressing Enter.
If a thread closes or disappears, press Esc in the stale reply, then
`R` to read or copy the full text without sending it. This also works
during the same protected login.

If the **review itself disappears or is replaced** while you type, Esc
opens your typed text read-only. Scroll with `j`/`k` or jump to the top
or end with `g`/`G`. **Copy it before pressing Esc again** to dismiss it.
The replacement review can't restore or send that draft, even if it uses
the same thread IDs. Text you already kept with Esc remains readable with
`R` under the same author and session, without the original targets or
message prefills. A change of protected login ends the review.

If a comment or reply is **unconfirmed**, pressing Enter again won't resend
it. Press Esc to keep the text and inspect the discussion. Use `[` and `]`
to visit threads and `G` to see the latest message. In the same review,
select a passage with `v` and press `c`, or return to the same thread
and press `r`.
If the message was saved, press Esc in the recovered draft to discard the
copy. Only press Enter if you're sure the message is missing.

## Open the local file in an editor

For local editing, set `EDITOR` to a program that accepts `+LINE` and an
absolute path, for example `export EDITOR=vi`. Arguments are split on
whitespace without shell expansion. Save and exit the editor to return to
the review. If the rendered row has no known source line, press `t`
and move to the line in raw mode. URL sessions never open a local editor.
This handoff doesn't record checkpoints or open discussions. If you use
Vim, invoke [the plugin](editor.md) explicitly inside the editor.
For the built-in source editor, run
[`doct edit PATH`](workflows.md#edit-markdown-and-compare-designs) separately.
