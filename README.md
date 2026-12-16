# doct

Review Markdown with people and agents in your browser or terminal.
Comment on a passage and follow the conversation as the document changes.
doct keeps discussions in a separate file beside your Markdown.

## Install or upgrade

With **Go 1.25 or later**:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
doct version
```

On **macOS 15**, you can [install a prebuilt release](docs/installation.md)
without Go. For `PATH` help or upgrades, see [installing with Go](docs/install-go.md).

## Iterate with an agent

Make sure your agent can run `doct`, then
[enable the doct skill](docs/conversational-reviews.md#install-the-skill).
Try this prompt:

> Draft a retry policy in `plan.md` and present it for review with doct.
> Reply to my comments inline and suggest revisions before editing the file.

Open the browser link or run the terminal command the agent gives you.
Queue comments on specific passages, then choose
[**Send review**](docs/present.md#send-a-review). If the agent doesn't resume
automatically, tell it **“Check my doct review.”**
Read its replies in place and repeat until you're ready to **Finish review**.

## Review an existing file

- **Terminal:** Run `doct tui plan.md` to review offline.
- **Browser:** Run `doct serve plan.md` and open the printed URL.

Browser and agent reviews use an unauthenticated local server by default.
Anyone who can reach it can read and post. Don't forward the port.

### Essential terminal shortcuts

| Keys | Action |
| --- | --- |
| Arrows or `h` `j` `k` `l` | Move |
| `v`, move, `c` | Select a passage and comment |
| Tab | Switch between document and discussion |
| `[` / `]` | Previous / next thread |
| `r` | Reply |
| `?` / `q` | Help / quit |

[All shortcuts](docs/terminal.md#terminal-keys) · [Browser guide](docs/browser.md) ·
[Agent skill](skills/doct/SKILL.md) · [All guides](docs/README.md)
