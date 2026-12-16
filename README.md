# doct

doct lets people and agents discuss Markdown right where it's written.
Highlight “one database per worker” and ask “Who coordinates writes?”
An agent can reply on that passage and suggest clearer wording. Comments
stay in a separate file beside your Markdown, so you can review offline
without changing the document.

## Install or upgrade

With **Go 1.25 or later**:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
doct version
```

On **macOS 15**, you can [verify and install a prebuilt release](docs/installation.md)
without Go. For `PATH` fixes, specific versions and upgrades across a shared
review, see [installing with Go](docs/install-go.md).

## Try a terminal review

Already have a file? Run `doct tui plan.md`. No agent or server needed.

Or create a disposable sample on Linux or macOS:

```sh
work=$(mktemp -d) &&
printf 'Use one database per worker.\n' > "$work/plan.md"
```

[Open it in a browser](#prefer-a-browser) or start a terminal review:

```sh
doct tui "$work/plan.md" --author Sam
```

1. Use the arrows to move to the `o` in **one**. Press `v`, then move
   right twice to select the word.
2. Press `c`, type `Who coordinates writes?` and press Enter to post.
3. Try a reply yourself: press `r`, type `Each worker owns its writes.`
   and press Enter. If you enabled confirmations, press `y` after each post prompt.
4. Press `q` to quit. doct saved the discussion in `plan.md.doct.json`.
   In the same shell, [list the threads](docs/cli.md) to check that your
   comment is attached to **one**:

```sh
doct threads "$work/plan.md"
```

### Essential terminal shortcuts

| Keys | Action |
| --- | --- |
| Arrows or `h` `j` `k` `l` | Move |
| `v`, move, `c` | Select a passage and start a comment |
| Tab | Switch between the document and discussion |
| `[` / `]` | Visit the previous / next thread |
| `r`, type, Enter | Reply to the current open thread |
| `/`, type, Enter | Search the document and discussion |
| `t` | Toggle rendered Markdown and raw source |
| `:` | Browse commands |
| `?` / `q` | Show help / quit in normal mode |

## Prefer a browser?

**Localhost is unauthenticated.** Anyone who can reach the port can read
and change the discussion under any name. Use a trusted machine and don't
forward the port.

Run `doct serve plan.md` for your own file, or open the sample from the same shell:

```sh
doct serve "$work/plan.md"
```

Open the printed URL, fill in **Author**, select **per worker** and choose
**Comment**. Type your question and choose **Post comment**. Press Ctrl+C
in the terminal to stop the server. Your discussion stays on disk.

## Next steps

- [Give inline feedback on an agent's answer](docs/present.md) — queue questions and send them together.
- [Look up all terminal shortcuts](docs/terminal.md#terminal-keys) or [browser controls](docs/browser.md).
- [Browse all guides](docs/README.md).
