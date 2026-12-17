# Reading preferences

Use [browser settings](#browser-settings) for one browser profile or
[terminal and server settings](#terminal-and-server-settings) for `doct tui`
and `doct serve`. Neither client reads preferences from the document.
[Display names](../guides/discussions.md#remember-a-display-name) are separate;
a protected review uses your signed-in account instead.

For unfinished comments, see [Resume a draft](#resume-a-draft).

## Browser settings

Open **Settings** in a [live review](../guides/browser.md). Changes save
automatically for this browser profile and origin (scheme, host, and port).

| Setting | Default | Effect |
| --- | --- | --- |
| Theme | System | Follow your device, falling back to light. Choose Light or Dark to override it. |
| Text size and reading width | Medium | Adjust each independently. |
| Show resolved threads | On | Hide resolved threads when off. An explicit search status overrides this setting. |
| Confirm status changes | Off | Prompt before resolving or reopening a thread. |
| Single-key shortcuts | On | Turn off if they conflict with assistive technology. **Commands** and Ctrl-K (Command-K on Mac) still work. |

## Terminal and server settings

For a temporary change, press `:` in the [terminal](../guides/terminal.md)
and choose a theme or density. To save defaults, create `doct/settings.json`
under your user configuration directory:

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
review. **Saved drafts are plaintext on your device.** Use a trusted profile.
A name separates drafts but doesn't restrict access to them.

Reopen the same file or review under the same display name. For an open URL,
the same server must still be running at the same address. Restarting it on
the same file and port doesn't restore drafts.

**Memory only:** Protected HTTPS reviews, edits of posted messages, and
[queued presentation feedback](../getting-started/working-with-agents.md#send-a-review)
don't save drafts to disk. Reloading, quitting, or losing access can lose
unfinished work. A new login can't recover it. Protected visits also stay
in memory.

### In the browser

1. Re-enter your name if you didn't save it. Changing **Author** closes the
   editor; return to the original name to recover saved work.
2. In the threads pane, find **Saved drafts**. Choose **Restore draft** to
   resume. For a stale draft, choose **View text** to copy it instead.
3. [Check the target](#check-the-target-before-posting) before posting.
   Restoring doesn't post. **Discard draft** or **Cancel** in the composer
   removes the draft.

### In the terminal

1. To leave unfinished work, use Ctrl-C to exit. Esc in an ordinary, current
   composer cancels the draft instead.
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

- **Browser:** Clear site data for that origin. This also resets preferences.
- **Terminal:** Remove `doct/terminal` under your user configuration directory.
  [Workspace profiles](../guides/workspaces.md#navigate-and-bookmark) are separate.
