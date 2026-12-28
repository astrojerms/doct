# Reading preferences

Use [browser settings](#browser-settings) for one browser profile or
[terminal and server settings](#terminal-and-server-settings) for `doct tui`
and `doct serve`. Neither client reads preferences from the document.
[Display names](../guides/discussions.md#remember-a-display-name) are separate;
a protected review uses your signed-in account instead.

For unfinished work, see [ordinary drafts](#resume-a-draft) or
[encrypted presentation drafts](#presentation-draft-recovery).

## Browser settings

Open **Settings** in a [live review](../guides/browser.md). Changes save
automatically for this browser profile and origin (scheme, host, and port).
They don't follow your account to another address or change the shared review.
In an open review, **Author** is a display name, not a sign-in. **Save name**
explicitly remembers it in this browser profile for this origin. A protected
review shows **Signed in as** and uses the account and role from the server.

| Setting | Default | Effect |
| --- | --- | --- |
| Theme | System | Follow your device, falling back to light. Choose Light or Dark to override it. |
| Text size and reading width | Medium | Adjust each independently. |
| Show resolved threads | On | Hide resolved threads when off. An explicit search status overrides this setting. |
| Confirm status changes | Off | Prompt before resolving or reopening a thread, not before posting a comment or reply. |
| Single-key shortcuts | On | Turn off if they conflict with assistive technology. **Commands** and Ctrl-K (Command-K on Mac) still work. |

## Terminal and server settings

For a temporary change, press `:` in the [terminal](../guides/terminal.md)
and choose a theme or density. Press `?` to check whether ordinary comment
and reply confirmations are enabled. To save defaults, create
`doct/settings.json` under your user configuration directory:

- **Linux:** `$XDG_CONFIG_HOME` if set, otherwise `~/.config`.
- **macOS:** `~/Library/Application Support`.

For example, use the following settings to prompt before sending a message,
start with open threads, and let the server choose a free port. If you also
use v0.10.0, omit `density`: v0.11.0 introduced it, and older versions reject
unknown keys.

```json
{
  "theme": "dark",
  "density": "comfortable",
  "width": 60,
  "hide_resolved": true,
  "confirm": true,
  "addr": "127.0.0.1:0"
}
```

All keys are optional. Use a regular file, not a symlink, with at most
16 KiB of JSON. Unknown, uppercase, or duplicate keys and `null` values are
invalid. **Never store credentials here.**

| Key | Default | Accepted values and behavior |
| --- | --- | --- |
| `theme` | `"dark"` | `"light"` and `"dark"` set foreground and background. `"system"` keeps your terminal's colors. Set font size in your terminal. |
| `density` | `"automatic"` | `"comfortable"` adds space between paragraphs and sections. `"compact"` reduces it. Automatic switches as you resize. |
| `width` | `0` | `20`–`240` columns or `0` for automatic. Automatic limits long lines in wide windows. Narrow panes wrap to fit. |
| `hide_resolved` | `false` | `true` starts with open discussions. Press `s` to change status or `C` to return to your default. |
| `confirm` | `false` | With `true`, Enter on an ordinary comment or reply prompts for `y` to send or Esc to go back. |
| `addr` | `"127.0.0.1:7331"` | A loopback IP or `localhost` with port `0`–`65535`. Port `0` chooses a free port. Only `doct serve` uses this setting. |

Neither client lets you disable required destructive confirmations. CLI
writes still don't prompt. For a [protected listener](../guides/sharing.md#invite-reviewers-over-https),
use explicit flags instead of saving a network address.

### Check which name a command uses

For a write to a local file or an open listener, check these sources in order
without making a test post:

1. Look for `--author` in the actual command. This affects that invocation
   and doesn't overwrite the saved name.
2. From the same shell, use `printenv DOCT_AUTHOR` to check the exported
   value. An unset or empty value doesn't override the saved name.
3. Run `doct author --json` to read the saved preference. Its `author` field
   is empty when nothing is saved; it doesn't report the flag, environment,
   fallback, or signed-in account.
4. If none is set, doct uses `local`. In an open or local terminal review,
   the current display name is shown at the top.

For protected HTTPS, [authenticate first](../guides/sharing.md#cli-authentication-and-write-guards),
then check the account instead. For a visible thread, the result of
`doct thread URL THREAD_ID --json` includes the authenticated `actor`.
For a workspace, run `doct workspace ORIGIN list --json`.
A display name doesn't grant permissions or override that identity. Use the
[base address, not a message or workspace link](../guides/workspaces.md#choose-a-cli-target),
as the live command target.

### If settings stop startup

Invalid settings stop both `tui` and `serve`. Correct the file or move it
aside to reset the defaults. For `serve`, an explicit `--addr` skips the file.
The separate `doct author` setting doesn't change.

### If the terminal stays monochrome

Color support takes precedence over the saved theme. Check these conditions:

1. A nonempty `NO_COLOR`, an unset `TERM`, or a `TERM` of `dumb`, `linux`,
   `vt100`, or `ansi` disables color, even after a theme change.
2. Otherwise, doct looks for `256color` or `-direct` in `TERM`, or `truecolor`
   or `24bit` in `COLORTERM`.
3. With fewer colors or the System theme, doct uses text attributes, spacing,
   and symbols instead of setting colors. Diagrams still work;
   [image thumbnails](../guides/diagrams-and-images.md#terminal-image-previews) need color.

## Resume a draft

An ordinary comment or reply can survive reopening a local file or open HTTP
review. **Ordinary saved drafts are plaintext on your device.** Use a trusted profile.
A name separates drafts but doesn't restrict access to them.

Reopen the same file or review under the same display name. For an open URL,
the same server must still be running at the same address. Restarting it on
the same file and port doesn't restore drafts.

**Memory only:** Protected HTTPS drafts and visits and edits of posted
messages don't persist. Reloading, quitting, or losing access can lose
unfinished work. A new login can't recover it. Unsent presentation work
uses [separate recovery controls](#presentation-draft-recovery).

### In the browser

1. Re-enter your name if you didn't save it. Changing **Author** closes the
   editor; return to the original name to recover saved work.
2. In the threads pane, find **Saved drafts**. Choose **Restore draft** to
   resume. For a stale draft, choose **View text** to copy it instead.
3. [Check the target](#check-the-target-before-posting) before posting.
   Restoring doesn't post. **Discard draft** or **Cancel** in the composer
   removes the draft.

### In the terminal

1. Press Ctrl-C to exit with a saved draft. If the terminal warns that the
   draft isn't saved, press Esc to return to it, or confirm to discard it
   and exit. Esc in an ordinary, current composer cancels the draft instead.
2. Reopen with `doct tui` and press `B`. Choose a draft with `n` / `p`.
3. Press `r` to restore, `d` to discard, or Esc to go back. Only drafts
   with a matching revision and valid target can be restored. Check the
   target before pressing Enter to send.

If two terminals edit the same draft, doct saves divergent versions separately.
Saving requires directory `flock` on the same [systems and filesystems](storage.md#storage-and-safety)
as local review writes. **Memory only** means storage is unavailable or the
record, including selection and metadata, would exceed 8 MiB. For recovery
without leaving the session, see [Keep writing while you read](../guides/terminal.md#keep-writing-while-you-read).

### Check the target before posting

- **Source or target changed:** Choose a fresh target. Repeated wording isn't
  enough to identify a passage. A region needs the original image bytes, not
  just the same path. A closed or missing thread can't receive a reply.
- **Send not confirmed:** Inspect the discussion before sending again. Your
  message might already be there.
- **Someone made the first post:** That first write gives the review an ID.
  Saved drafts from before it had an ID are no longer offered. Only a new
  **text-passage comment** still being typed on the unchanged selection in
  the same session can continue through this change. In the terminal, further
  typing saves that live draft under the new ID if storage is available.
  This exception doesn't apply to restored drafts or artifact comments.

For an artifact comment in progress, choose the target again in **Artifacts**
and select **Use target** in the browser. In the terminal, press Esc, use `R`
to copy the kept text, then return to the document and select the target
again with `Y` and Enter. Check the target and message before sending.

### Clear drafts and visits

Close the review first. Clearing personal state doesn't erase posted messages.
Drafts and visits aren't part of a sidecar, archive, or HTML export.

- **Browser:** Clearing site data for that origin also **deletes encrypted
  presentation drafts** and resets preferences.
- **Terminal:** Remove `doct/terminal` under your user configuration directory.
  [Workspace profiles](../guides/workspaces.md#navigate-and-bookmark) and
  encrypted presentation drafts are separate.

## Presentation draft recovery

Every round in a [live presentation](presentations.md#command-guide)
starts in memory only. To resume after reopening, explicitly enable
recovery for **one draft**. Use a trusted page and profile. Keep the
43-character, case-sensitive recovery code separately, not in a URL,
command, chat, or shared file. doct doesn't save or transmit the code.
**Losing the code or the local data can make recovery impossible.**

| Client | Where recovery works | Limits |
| --- | --- | --- |
| Browser | IndexedDB in the same browser profile and origin (scheme, host, and port) | Browser quotas, eviction, and clearing site data can prevent saving or recovery. |
| Terminal on Linux or macOS | The same private `doct/recovery` directory under your [user configuration directory](#terminal-and-server-settings) | 8 MiB per serialized checkpoint before encryption. Use an owner-only directory (`0700`) and files (`0600`), with the same [parent directory restrictions](storage.md#presentation-files-and-sessions) as the session registry. |

The code unlocks one draft only for the presentation and document and, on
open loopback, the exact reviewer name. In a protected browser review,
sign in with the same authorized credential at the same HTTPS origin.
A different token with the same display name can't unlock it. No readable
draft list is stored. Each save uses AES-256-GCM
with a fresh random nonce. Encryption at rest doesn't authenticate an open
listener or protect an unlocked session. There's no transfer between
clients, profiles, or browser origins.

For [design questions](../guides/questions.md), an encrypted save keeps
unfinished input, even an invalid value you're correcting, separately
from the queued item it would replace. It preserves order, original
selections, stale warnings, and whether you supplied an explanation.
Your typing and selections don't enter presence, ordinary drafts, review
passes, or host feedback. You can still unlock an earlier answer-free
draft or pending operation. A comment on a fence stays a comment.

### Save or unlock a presentation draft

1. **Enable recovery.** In the browser, choose **Preview review**, then
   **Protect draft** under **Local recovery** for a protected presentation.
   On open loopback, choose **Protect draft** in the review preview. In the
   live terminal, press `V` then `K`, or Ctrl-K while
   composing. Keep the code and complete the prompt. Wait for confirmation
   that changes are saved locally before closing.
2. **Reopen.** Use the trusted destination for the same presentation. For an
   open review, set the exact reviewer name, including case. For a protected
   review, sign in with the same credential. If the listener stopped, use
   `doct resume REVIEW_ID` with the saved address and any required
   [protected options](presentations.md#command-guide). Check the new
   readiness before entering the code.
3. **Unlock.** In **Preview review**, enter the recovery code and choose
   **Restore draft** (under **Local recovery** in a protected review). In the
   terminal, press `V` then `u`, enter the code, and press Enter. For a new
   listener or login, confirm **Use this session** when prompted only after
   verifying the new binding. In the terminal, press `y` to confirm the new
   listener. Unlocking doesn't send.
4. **Inspect.** Check the restored composition, unfinished edits, preview
   order, targets, and note. For an interrupted answer, use **Resume answer**
   in the browser or continue in the terminal editor. Canceling restores
   the previous queued item. [Recheck each stale answer](../guides/questions.md#revisit-a-decision),
   reselect stale comments, inspect each changed
   reply target again, and reconsider the note after a source change.
   A peer's finish blocks a new send. To remove only this editable draft,
   choose **Discard draft** and confirm, or press `D` then `y` in the
   [terminal preview](keyboard-shortcuts.md#presentation-keys).

If a save fails or another client changes or removes the draft, keep the
current client open. Unsaved changes can be lost. A stale copy can't
overwrite the other copy or send from the old version. A saved draft can
still exceed the [submission limit](presentations.md#submit-a-review-or-finish).

With recovery enabled, the client must save the exact pending send or
finish before transmission. If you reopen without a confirmed result,
the operation stays frozen. [Reconcile the receipt](presentations.md#confirm-the-result)
with an explicit retry, even if a local cleanup failure left a copy after
publication. Don't start another send to replace it.
