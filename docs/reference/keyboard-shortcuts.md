# Keyboard shortcuts

Choose [browser keys](#browser-keys), [terminal keys](#terminal-keys), or
[presentation keys](#presentation-keys). For switching documents, see
[workspace navigation](../guides/workspaces.md#navigate-and-bookmark).

## Browser keys

In a [live browser review](../guides/browser.md), use these shortcuts outside
text fields, other inputs, and dialogs. Use lowercase letters without Shift.
To turn off single-key shortcuts, open [Settings](configuration.md#browser-settings).
**Commands** and Ctrl-K (Command-K on Mac) still work.

| Key | Action |
| --- | --- |
| `?`, Ctrl-K, or Command-K | Open **Commands**. Choose **Resume writing** to return to an active draft. |
| `/` | Search the source and discussion. |
| `[` / `]` | Go to the previous / next search result. |
| `o` | Open **Outline**. |
| `j` / `k` | Visit the next / previous thread. |
| `u` | Visit the next unread thread. |
| `r` | Reply to the current thread if you can post a reply. |
| `,` / `.` | In a [comparison since your pass](../guides/browser.md#compare-since-your-last-pass), go to the previous / next change. |

In **Commands**, **Search**, or **Artifacts**, type to narrow the choices.
Use Up and Down to move through choices and Enter to select one. In search,
Down on the last result loads the next page if available. Esc dismisses a
dialog or clears the passage selection outside a dialog.

In an [HTML presentation](../guides/browser.md#review-an-html-presentation),
choose **More** > **Comment on passage**. Use Up or Down to choose the
heading or paragraph, then Enter to start a comment.

In [**Questions**](../guides/browser.md#answer-a-design-question), use
Tab and Shift-Tab to reach questions and actions. Press Enter on a prompt
to open it. Use Space for checkboxes and Enter on rank move buttons.
**Queue answer** adds to a private preview and opens the next question,
if any. **Cancel answer** keeps any previous item without advancing.
Neither action sends feedback.

## Terminal keys

In a [terminal review](../guides/terminal.md), keys are case-sensitive.
Unless noted, start in normal mode, outside an editor, selection, or menu.
For example, `r` replies there but rejects a proposal in the diff viewer.
On Windows, if a shortcut can't open a text field, commands pause so typing
won't trigger another action. Press Esc to resume or Ctrl-C to quit.

### Read and navigate

| Keys | Action |
| --- | --- |
| `?` / `q` | Show help / quit. Ctrl-C requests exit from any mode. If a comment or reply would be lost, cancel the exit with Esc or confirm to discard it. |
| `:` | Open **Commands**. Type to narrow the list, use arrows and Enter to choose, or Esc to dismiss. |
| Ctrl-L | Cycle Review → Focus → Reader → Review, even during selection or composition. |
| Tab | Switch panes, even during selection or composition. Typing still goes into an active draft. |
| `h` `j` `k` `l` or arrows | Move left, down, up, or right. |
| `g` / `G`, `0` / `$` | Go to the top / bottom, or start / end of a row. |
| `o` | Open the Markdown outline. Use arrows or `j` / `k`, then Enter. |
| `t` | Switch between rendered Markdown and raw source. On a drawing, inspect its fence. |
| `:` with a local image grant | Search for `image previews` to hide or show thumbnails for this session. |
| `e` | Open a local, single-document file in `$EDITOR` at the passage. |

### Find a discussion

| Keys | Action |
| --- | --- |
| `/`, then Enter | Search source and discussion. Use `n` / `N` for the next / previous result. |
| `f` / `a` | Filter by author / assignee. Ctrl-U clears the field. Enter applies the filter. |
| `s` / `w` / `C` | Cycle status (any, open, resolved) / toggle unread / clear search and filters. |
| `z` | Visit the next unread discussion. |
| `[` / `]` | Visit the previous / next thread and follow its target when attached. |
| `i` / `I` / `S` | Open the inbox / notifications / review summary. |
| `m` / `T` | Open thread details and messages / trash. |

In these lists, use `n` / `p` to choose the next / previous item and `j` / `k`
to scroll. In the inbox, notifications, and summary, Space pages through the
list and Enter visits a discussion or opens a pending proposal's diff.

### Comment and reply

| Keys | Action |
| --- | --- |
| `v`, then movement | Select a passage in either direction, including both ends. Esc cancels. |
| `c` / `H` on a selection | Comment / highlight without a message. |
| `Y` | Browse [artifact targets](../guides/diagrams-and-images.md#choose-a-target). Use `n` / `p` to choose, `j` / `k` to scroll, and Enter to comment. On a verified image, `R` starts a region selection. |
| `r` / `x` | Reply to an open thread / resolve or reopen the current thread. |
| `A` | Save a display name with Enter. Submit empty to clear it. Not available in protected sessions or workspaces. See [presentations](#presentation-keys) for the temporary override. |
| `:` on a live URL | Choose [Join presence](../guides/offline-sync.md#see-whos-here) (Enter to check your name and audience, then `y` to join), Live participants, or Leave presence. |
| F8 on a live URL | Leave presence, even during a save or refresh. |

### Write and recover drafts

| Keys | Action |
| --- | --- |
| Ctrl-J in a message | Insert a newline **without sending**. |
| Left / Right, Ctrl-P / Ctrl-N | Move by character, or to the previous / next line. |
| Backspace / Ctrl-U | Delete the previous character (join lines at the start of a line) / clear the draft. |
| Up / Down, Home / End | Scroll the discussion by line or jump to its start / end without moving the insertion point. |
| Enter / Esc | Take the indicated step (send, queue, save, or prompt for confirmation) / cancel or go back. Esc discards an ordinary, current draft. |
| `B` in normal mode | [Resume a saved comment or reply](configuration.md#resume-a-draft). Use `n` / `p` to choose, `r` to restore, or `d` to discard. |
| `R` in normal mode | Read or copy [drafts kept in this session](../guides/terminal.md#keep-writing-while-you-read), including edits. Use `j` / `k` to scroll, `g` / `G` for top / end, and `n` / `p` to switch drafts. |

### Manage messages and threads

| Keys | Action |
| --- | --- |
| `E` / `d` / `L` in messages | Edit the selected message (Ctrl-U clears the text) / withdraw it / show a copyable link. |
| `U` / `D` in normal mode | Remove the current highlight / delete the entire thread. |
| `u` | Undo on the current thread, selected message, or trash entry, depending on the view. |
| `P` in messages or trash | Preview [purge](../guides/discussions.md#purge-retained-content) on a local, single-document path only. In normal mode `P` opens [design questions](#design-question-keys) instead. |

Read the entire confirmation (`G` to reach the end). Press `y` for deletion,
mark removal, or undo. Only uppercase `Y` confirms **irreversible purge**.
Esc cancels.

### Design question keys

| Keys | Action |
| --- | --- |
| `P` in normal mode or **Questions** in `:` | Open the [question view](../guides/terminal.md#answer-a-design-question), including on a local file. In `:`, search by kind or question ID to jump directly to a prompt. |
| `n` / `p`, `j` / `k`, `g` / `G` | Next / previous question, scroll, or jump to the top / end. |
| Enter, then `P` | Visit the exact source, then return. |
| `[` / `]`, `r` | Choose a visible answer, then visit its discussion. |
| `a` | In an open presentation, answer privately or revise a queued answer. |
| Up / Down, Space | Move and choose or toggle. For rank, move the focused choice up with `+` or down with `-`. |
| Tab, Ctrl-J | Switch between value and explanation. Insert a newline in the explanation. |
| Ctrl-U, Page Up / Page Down | Clear the text field, or scroll the editor. |
| Ctrl-L | Inspect the document without closing the editor. Press Ctrl-L again to return. |
| Ctrl-R | Inspect a stale edit for reselection. Confirm an unchanged question with `y`. |
| Enter / Esc in the editor | Queue the answer / cancel the edit. Confirm cancellation if prompted. |

### Request review and decide proposals

`Q` and `+` require an **open thread attached to a text passage**, not an
artifact. Actions also depend on your role. See
[how to inspect a proposal](../guides/terminal.md#answer-requests-and-review-proposals).

| Keys | Action |
| --- | --- |
| `=` / `-` | Assign a handle / clear the assignment. |
| `Q` | Request review. Enter the handle, then the question, pressing Enter after each. |
| Ctrl-T in a review request | Inspect an abbreviated recipient without sending. Use Left/Right, Home/End, or Page Up/Down; Esc returns to the draft. |
| `c` / `a` on a request in messages | Complete / approve with evidence. |
| `+` | Suggest replacement text. To suggest deletion, leave the field empty, press Enter, then `y`. |
| `p` in normal mode | Open proposals on the current thread. Use `n` / `p` to choose, `j` / `k` to scroll, or Space to page through the diff. |
| `a` / `r` in a diff | Accept / reject if permitted. Confirm with `y` (on Windows, type the six displayed digits without Enter), or cancel with Esc. |

### Compare since your pass

| Keys | Action |
| --- | --- |
| `O` or F6 | Open or close the [comparison panel](../guides/terminal.md#compare-since-your-last-pass). F6 also works over an unsent draft. |
| `n` / `p` (or → / ←), Enter | Choose the next / previous change, or go to it in the document. |
| `t` / `F` / `w` | Show raw source of both sides / toggle the full current document / show remaining work. |
| `u` | Recompute an **Outdated** comparison, or inspect again after a refused mark. |
| `M` | On a local file, mark your pass. Confirm with `y`. |
| `K` / `S` / `R` / `X` | In a connected session, keep the pass / save it encrypted / restore it with its code / discard it. |
| `>` / `<` | Follow a thread's evidence or show an accepted proposal's applied change on the current revision / return to the original quote. |

## Presentation keys

On a `demo`, `present`, or `resume` URL, new passage comments, artifact
comments, design answers, and replies queue privately while submissions are open. Highlights
and status changes take effect immediately. **Reloading or quitting can
lose unsent work** unless you enable [encrypted recovery](configuration.md#presentation-draft-recovery)
for that draft. See [Send a review](../getting-started/working-with-agents.md#send-a-review).

- **Browser:** Use `r` to reply, then **Queue reply**. Tab to **Preview
  review** to edit, send, or protect the draft. On a new reply alert, Tab
  to **Go to reply** and press Enter.
- **Terminal:** Press `A` before drafting to change reviewer for this run.
  Select text with `v`, movement, and `c`, choose a target with `Y` and
  Enter, or press `r` on an open, attached thread. Type and press Enter to
  queue. Ctrl-K in a private composer starts recovery setup. `J` in normal
  mode visits a new reply. After finish, new replies post immediately.

In the terminal, press `V` to open the review preview, then use these keys:

| Keys | Action in the preview |
| --- | --- |
| `n` / `p`, `j` / `k`, `g` / `G` | Choose the next / previous item, scroll, or jump to the top / end. |
| `e` / `d` | Edit a comment, answer, or reply and save with Enter / remove it after confirming with `y`. |
| `r` | Reselect a stale target with `Y` or a passage with `v`, movement, and `c`. On an answer or reply, inspect the unchanged question or the same thread and press `y` to renew just that item. |
| `K` | Show a new recovery code. Keep it separately, then press `y` to enable recovery for this draft. |
| `u` | Unlock a saved draft with its code and Enter. After a listener restart, verify the new session before confirming with `y`. |
| `D` | Discard the active draft after confirming with `y`. Not available for an uncertain send or finish. |
| `N` | Edit the cover note. Enter saves or reaffirms it after changes. Empty Enter removes it. **Sent notes are permanent shared history.** |
| `s` | Send the review. After a lost receipt, inspect the result first. `s` retries that exact send or finish. |
| `f` | Finish the review for **everyone**, ending new batches but not discussion. Confirm with `y` or cancel with Esc. |
| `?` / Esc | Toggle help / return to the document without sending. |
