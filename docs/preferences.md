# Reading preferences

The browser and terminal have **separate** preferences. Neither looks in
the document for settings. A protected account always takes precedence
over [display names](discussions.md#remember-a-display-name).

## Browser settings

Open **Settings** in the [browser](browser.md). Choices save automatically for this
browser profile and origin. Choose **System** (default, follows your device,
otherwise light), **Light** or **Dark**. Text size and reading width start
at medium. Show resolved threads is on; choose an explicit status in
search to override it. Confirm status changes is off; turn it on for an
extra prompt before resolving or reopening. Turn off **Single-key
shortcuts** if they conflict with assistive technology. The **Commands**
button and Ctrl-K (Command-K on Mac) still work.

## Terminal and server settings

To set defaults for the [terminal](terminal.md) and `doct serve`,
create `doct/settings.json` under
your user configuration directory (`$XDG_CONFIG_HOME` or `~/.config` on
Linux; `~/Library/Application Support` on macOS). This example uses
`density`, introduced in v0.11.0. **Omit that line if you also run
v0.10.0**: older versions reject unknown keys.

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

- `theme` is `dark` **by default**, even if you saved other preferences
  but no theme. Set `"theme": "system"` to keep the terminal's foreground
  and background. `light` and `dark` set both. Change font size in your
  terminal.
- **Color support takes precedence.** A nonempty `NO_COLOR`, an unset
  `TERM` or `TERM` set to `dumb`, `linux`, `vt100` or `ansi` keeps the
  display monochrome even after a theme change. Otherwise doct looks for
  `256color` or `-direct` in `TERM`, or `truecolor` or `24bit` in
  `COLORTERM`. With fewer colors or in System, doct uses text attributes,
  spacing and symbols instead of setting colors. Diagrams still work;
  image thumbnails need color.
- `density` is `automatic` (default), `comfortable` or `compact`.
  Automatic gives paragraphs and sections more space in a roomy window
  and switches to compact spacing in a small one. Pick either spacing
  explicitly to keep it as you resize.
- `width` limits the reading column to `20`–`240` columns or `0` for
  automatic (default). Automatic keeps prose from stretching across a
  wide terminal. Narrower panes wrap to fit.
- `hide_resolved` and `confirm` default to `false`. With `hide_resolved`,
  start with open discussions; `s` changes status, `C` resets to your
  default. With `confirm`, Enter on an ordinary comment or reply prompts for `y`
  to send or Esc to go back. Neither client lets you disable required
  destructive confirmations. CLI writes still don't prompt.
- `doct serve` uses explicit `--addr`, then saved `addr`, then
  `127.0.0.1:7331`. Only a loopback IP or `localhost` with port `0`–`65535`
  can be saved; `0` chooses a free port. Use explicit flags for a protected
  listener. Never store credentials here.
- Use a regular file (not a symlink), at most 16 KiB of JSON. All keys
  are optional. Don't use unknown or duplicate keys, uppercase keys or
  `null`. Invalid settings stop `tui` and `serve`; an explicit `--addr`
  skips the file for `serve`. Remove the file to reset these defaults.
  `doct author` remains separate.

## Resume a draft

An ordinary comment or reply can survive reopening a local file or open
HTTP review. **Saved drafts are plaintext on your device.** Use a trusted
profile. [Queued presentation feedback](present.md#send-a-review) is memory-only.
An open review must still be running at the same address in the same
server instance. Restarting a server, even on the same file and port,
doesn't restore drafts. Use the same file, review and display name.
A name separates drafts, not access to the device.

- **Browser:** re-enter your name if you didn't save it. Find **Saved
  drafts** in the threads pane. Choose **Restore draft** to resume or
  **Discard draft** to remove it. Posting is a separate step. **Cancel**
  in the composer discards the draft. Changing **Author** closes the
  editor; return to the original name to recover saved work. For stale
  drafts, choose **View text** to copy rather than restore them.
- **Terminal:** Ctrl-C exits with unfinished work. Reopen with `doct tui`
  and press `B`. Use `n`/`p` to choose a draft, `r` to restore, `d` to
  discard or Esc to go back. Check the target and press Enter to send.
  Esc in an ordinary composer cancels the draft. The terminal only offers
  drafts with a matching revision and valid target for restoration.
  If you edit the same draft in two terminals, divergent versions are
  saved separately. Saving requires directory `flock` on the same
  [supported systems and filesystems](storage.md#storage-and-safety) as local review
  writes. **Memory only** means storage is unavailable or the saved record
  (including selection and metadata) would exceed 8 MiB.
- **Protected HTTPS and edits of posted messages:** no persistent drafts.
  Protected visits also stay in memory. Reloading, quitting or losing
  access can lose unfinished work. A replacement login can't recover it.

### Check the target before posting

Restoring checks the source and selection or reply target. If text
changed, choose a fresh target rather than trusting a repeated phrase.
A region draft also needs the original image bytes, not just the same path.
A closed or missing thread can't receive a reply. If a send wasn't
confirmed, inspect the discussion **before** sending again. A saved draft
from before the review was initialized won't be offered once the review
has an ID. A new comment still being typed on the same selection in the
same live session can continue through that first initialization. In the
terminal, further typing saves the live draft under the new review ID.
If storage is unavailable, don't count on recovery after exit.

### Clear drafts and visits

To clear local drafts and visits, close the review and clear that origin's
browser site data (also resets preferences) or remove `doct/terminal`
under your user configuration directory. The terminal keeps
[workspace profiles](workspaces.md#navigate-and-bookmark) separately.
This doesn't erase posted messages. Personal state isn't part of a sidecar,
archive or HTML export.
