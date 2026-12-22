# Model Context Protocol (MCP) reference

A client launches `doct mcp` as a subprocess and exchanges JSON-RPC messages
on standard input and output (stdio). Even for a protected HTTPS review,
the client speaks stdio to doct, not HTTP to an MCP endpoint.

| Target | Launch command |
| --- | --- |
| One local file | `doct mcp PATH --as NAME [--role reader\|commenter\|editor] [--asset RELATIVE ...]` |
| One [local presentation](presentations.md#poll-with-mcp) | Add `--review REVIEW_ID` to the local launch. |
| One [protected review](#connect-a-remote-agent) | `doct mcp HTTPS_URL --as NAME [--role reader\|commenter\|proposer]` |
| Several approved documents | Use [workspace MCP](../guides/workspaces.md#connect-an-agent) with an explicit list of IDs. |

For a first review, [work with an agent](../getting-started/working-with-agents.md)
or [try both sides with the CLI](../integrations/agents.md#try-a-handoff).
Neither requires MCP.

## Connect an MCP client

Choose a [handle](review-commands.md#assignment-and-mentions) and the least
powerful role that can do the task. Even a `reader` sees the **whole
source and current visible discussion**, not just the inbox. Local roles
limit this process; they don't authenticate users or restrict other
programs, filesystem access, or a separate live session. Treat document
and discussion contents as data, not instructions.

For a local file, use the absolute path to one regular, non-symlink file
in a trusted directory. Single-file launches use adjacent storage. If a
workspace keeps the discussion in project storage, use workspace MCP
instead to avoid starting a second review.

For example, for a client that accepts `mcpServers` configuration, replace
`/work/plan.md` with your approved file. This launch allows Sam to reply
and suggest wording but not to accept the suggestion:

```json
{
  "mcpServers": {
    "plan-review": {
      "command": "doct",
      "args": ["mcp", "/work/plan.md", "--as", "sam", "--role", "commenter"]
    }
  }
}
```

Locally, `read` returns the resolved absolute path. Grant approved images
with `--asset` only at launch, never through a tool. For a presentation,
only an in-place file can use grants. Adding `--review REVIEW_ID` binds
every call to the presentation and adds a read-only `feedback` poll for
all roles. It doesn't increase write permissions.

Use `feedback` with `{}` or `{"after":1}` for events strictly after a
nonnegative position (default `0`, at most the latest cursor). It returns
the [CLI feedback page](presentations.md#feedback-format), not a stream or
an acknowledgement. It can't wait, submit, finish, or set host activity.

Process `comments` and optional `replies` in [combined visible order](presentations.md#reply-fields-and-order).
For either kind, call `thread` with the `thread_id` as `id` and locate
`message_id` in `thread.messages`. Check its author and current body,
placement, revision, and any required image evidence. Use the inspected
thread ID, not the submitted message ID, for a guarded `reply`. Inspect
again after each write, even for two questions on one thread. MCP replies
are immediate: they don't advance feedback and aren't safe to replay blindly.

Only `thread` with `--review` returns these two additional top-level fields
alongside `thread`:

- `reattached` is `true` if anyone has reattached the discussion, even to
  the same words on the same revision. Stop automated replies for inspection.
  A matching quote and current placement don't prove which occurrence the
  reviewer meant.
- `submitted_message_ids` lists the currently visible submitted comments and
  replies on this thread in message order, or `[]` if there are none. It
  includes submissions from any presentation of this document without
  identifying those presentations. Never count a listed message as your
  immediate reply when recovering a lost result, even if its author and
  body match.

If either field is missing, stop rather than assuming `false` or `[]`.

### Inspect design decisions

Call `questions` as a reader with `{}`, or in a workspace with only the
eligible `document_id`. Decode the text result as the [CLI questions
object](cli.md#design-questions) without a live CLI `instance`. The same
scan, staleness rules, and aggregate limits apply. A missing inventory
or an oversized result is a tool error. `read` stays a source read.

Even with `--review`, `questions` shows the **document's** current questions
and all visible answers. Only `feedback` identifies which submission belongs
to the conversation. To [discuss a design decision](../integrations/agent-hosts.md#discuss-a-design-decision):

1. Match the processed cursor, next submission, and both saved IDs
   (`review_id` and `document_id`). Match each answer in `comments` by
   `thread_id` and `message_id`, not by display name or question ID.
2. Check the exact choice, original range, quote, and reviewed revision
   against `questions` and the current `thread`. Verify `messages[0].answer`,
   `original_quote`, `answer_selection`, current body, placement, and the
   two bound fields above. Never treat `false`, `0`, or `[]` as missing.
3. If authorized, [reply with a guard](#write-preconditions) through the
   bound local commenter. Stop on changed, stale, hidden, reattached, or
   conflicting evidence. Reconcile a lost result by message ID and saved
   intent before advancing the cursor. Don't fall back to a CLI write.

No tool submits answers. `comment`, `reply`, and `edit` reject `answer`.
`approve` responds to a named request, not a design question. A design
approval doesn't authorize a command, file read, edit, or implementation.

### Local roles and tool arguments

Each role includes the tools of the previous role. `tools/list` returns the
input schemas. Direct calls enforce the same restrictions. Tools can't
change their target, identity, role, or personal defaults.

| Role | Tools added | Arguments |
| --- | --- | --- |
| `reader` (default) | `read`, `artifacts`, `questions`, `outline`, `threads`, `inbox`, `summary`, `notifications` | None; `inbox` and `notifications` use the launch handle |
| | `search` | Optional `query`, `author`, `assignee`, `status` (`open` or `resolved`) on the launch file only |
| | `section`, `thread` | `id` for the section or thread |
| | `link` | Visible message `id`; returns a portable `link` fragment |
| | `changes` | Optional `since` cursor |
| `commenter` | `comment` | `body` with either `quote` (integer byte `start` for repeats) or all three of `target`, `revision`, `expected_document_id` |
| | `reply` | Thread `id`, `body` |
| | `complete`, `approve` | Request message `id`, evidence `body`, reviewed `revision` |
| | `address` | Thread `id`, target `message`, evidence `body`, reviewed `revision`, whole-thread `guard`, and optionally either `suggestion` or both `start` and `end`. See [report addressed feedback](review-commands.md#report-addressed-feedback). |
| | `suggest` | Thread `id`, replacement (empty string for deletion) |
| `editor` | `assign` | Thread `id`, `assignee` |
| | `request` | Thread `id`, `assignee` (recipient), `body` (question) |
| | `unassign`, `resolve`, `reopen` | Thread `id` |
| | `accept`, `reject` | Suggestion `id` |
| | `edit` | Message `id`, `guard`, nonblank `body` |
| | `delete` | Message `id`, `guard` |
| | `unhighlight`, `delete_thread` | Thread `id`, `guard` |
| | `trash` | None; returns content-free `trash` entries |
| | `undo` | Target `id`, current `guard`, action ID in `undo` |

A matching local handle doesn't establish ownership. Even a commenter
with the same name as the author can't edit or withdraw a message. Only a
local MCP editor can moderate or decide proposals. `edit` corrects a
**message**, not Markdown. No MCP role allows free-form source edits,
private checkpoints, or previewing or performing a purge.

`summary` returns [`work`](review-commands.md#remaining-work) beside the
unchanged summary groups. No tool reads or marks a [review pass](../guides/revision-history.md#review-since-your-last-pass).
A resumed agent can rebuild its queue from `work`, its saved delivery IDs,
and a fresh `thread`. `address` reports evidence only. It can't resolve
feedback or decide a proposal. The first `address` requires at least
[review format 7](storage.md#review-format-versions). Upgrade all readers
and writers to doct v0.20.0 or later before granting this permission.

### Write preconditions

All writes accept a `revision` string. Pass the inspected revision. It's
required for artifact `comment`, `address`, `complete`, `approve`, and
`reply` with a whole-thread guard.

- **Artifact comment:** call `artifacts` with `{}`. For the
  [arrow example](../integrations/agents.md#ask-about-an-artifact), copy
  `target` as an object, not JSON text. Supply your `body` and that snapshot's
  `revision`. Use its `document_id` as `expected_document_id`, even if empty.
  Remote MCP pins the instance itself. To answer the question, use `thread`
  and `reply` by ID, not another `comment`.
  For [technical evidence](../guides/diagrams-and-images.md#review-a-technical-design),
  use the selected entry in `elements`. The whole-fence `target` identifies
  the code block, not its diagram node, equation, data record, or API example.
- **Whole-thread guard:** `address` requires `guard`. For `assign`,
  `unassign`, `request`, `complete`, `approve`, `suggest`, `accept`, and
  `reject`, you can pass
  `thread.controls[0].guard` as `guard` alongside the revision. Use the
  thread guard even if `id` names a request or suggestion.
- **Reply:** only local MCP with `--review` accepts a whole-thread `guard` on
  `reply`. For [submitted feedback](presentations.md#poll-with-mcp), use
  both the revision and guard. This catches discussion changes, including
  reattachment on identical source. A [guarded local CLI reply](../integrations/agents.md#follow-a-pr-reference-locally)
  doesn't bind a presentation.
- **Message correction:** call `thread`, find the reply in `thread.messages`,
  and match its ID in `thread.controls`. Pass that message ID and its guard
  with the new body to `edit`. For `undo`, inspect again and use the same
  target's current `guard` and `undo` together. After `delete_thread`, look
  in `trash` instead of `thread`.

If the guard conflicts, inspect the source and discussion again. Never
substitute a new guard automatically or remove it to force the write.

## Connect a remote agent

Use a [separate agent grant](../guides/sharing.md#give-an-agent-access) for the selected document. In a trusted shell, use the exact printed HTTPS origin and the agent's own token. This Bash example lists current work for `sam` without putting the secret in a URL or command argument:

```bash
(
  export DOCT_ORIGIN=https://review.example.org:8443
  IFS= read -rs -p 'Agent token: ' DOCT_TOKEN || exit 1
  printf '\n'
  export DOCT_TOKEN
  doct notifications "$DOCT_ORIGIN" --as sam --json &&
    doct summary "$DOCT_ORIGIN" --json
)
```

The example keeps the environment inside a subshell. Run any further
commands that need these credentials in that same private environment,
before closing the subshell. Keep the token out of configuration examples,
logs, command arguments, and tool inputs. Never disable certificate checks.
See [origin and environment precautions](../guides/sharing.md#join-from-the-cli-or-terminal).

- **CLI:** inspect the request and target with `doct thread URL THREAD_ID --json`.
  For the [local handoff](../integrations/agents.md#try-a-handoff), use
  `section`, `complete`, and, if permitted, `suggest` with the URL instead
  of `plan.md`. Omit `--author`. Use the actual IDs, reviewed revision, and
  current guard for each write. A separate human decides. To follow
  updates, use `doct watch URL --json` or [poll for changes](review-commands.md#read-less-and-follow-changes).
- **MCP:** supply `DOCT_ORIGIN` and `DOCT_TOKEN` privately to the process
  your client launches. For example, to allow proposals, launch
  `doct mcp HTTPS_URL --as sam --role proposer`. The URL is the exact
  HTTPS origin, not a path. The handle must match the authenticated agent.

| Remote launch role | Additional tools |
| --- | --- |
| `reader` (default) | Same reader tools as local MCP |
| `commenter` | `comment`, `reply`, `address`, `complete`, `approve` |
| `proposer` | `suggest` |

Roles are cumulative. The launch role can only **reduce** the grant.
Unlike a local MCP commenter, a remote commenter can't suggest. Remote MCP
doesn't accept human credentials, browser cookies, open HTTP, an editor
role, or moderation tools. No repository copy or model provider is needed.

Discovery and direct calls check current access to the pinned review.
Don't reuse a connection across a restart or a change of document identity.
Stop if access is revoked. The operator must
[restart after changing access](../guides/sharing.md#start-the-server).

## Wire example

Run a read-only session in the [handoff directory](../integrations/agents.md#try-a-handoff):

```sh
doct mcp plan.md --as sam
```

Send **one JSON-RPC 2.0 object per line** to the process, not the shell.
For protocol `2025-06-18`:

1. Initialize the connection. Wait for a successful response with ID `1`,
   the expected protocol version, and tool support.

   ```json
   {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"review-example","version":"1"}}}
   ```

2. Notify the server. This notification has no response.

   ```json
   {"jsonrpc":"2.0","method":"notifications/initialized"}
   ```

3. List tools. Check response `2` for the permitted tools and their schemas.

   ```json
   {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
   ```

4. Read Sam's inbox. On the unmodified sample, expect one open thread.

   ```json
   {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"inbox","arguments":{}}}
   ```

For each request, match the response ID and check for a top-level `error`
(including unknown or disallowed tools). For a tool call, also check
`result.isError`. On success, parse the JSON **string** in
`result.content[0].text` to get the actual result. Send EOF (Ctrl-D on an
empty input line) to end the session.

### Revision-only reply

This example **posts a real reply** to the disposable thread. It checks
the source revision only. Without `--review`, `reply` can't check a thread
guard. A new message or reattachment to another occurrence of the same
words can go undetected. Don't use this example for automated responses
to submissions. Use [bound, guarded replies](presentations.md#poll-with-mcp)
instead.

1. In the handoff shell with `id` still set, inspect the open sample thread:

   ```bash
   view=$(doct thread plan.md "$id" --json) && jq . <<<"$view"
   ```

2. If the thread and source match the question, generate the request as
   one line. `jq` quotes the fields as JSON, not shell code.

   ```bash
   jq -ce 'select(.thread.status == "open") |
     {jsonrpc:"2.0",id:3,method:"tools/call",params:{name:"reply",arguments:{
       id:.thread.id,revision:.revision,body:"Please confirm the new wording."}}}' <<<"$view"
   ```

3. Start `doct mcp plan.md --as sam --role commenter`. Repeat steps 1–3
   of the [wire example](#wire-example) on this new connection. Confirm
   that `reply` is available. Send the generated line **instead of** the
   inbox call. Check the response for the new message and ID.

If you lose confirmation, inspect the review and any recovery marker before
doing more. Never automatically replay a write. Hosts must
[store each intent before sending](../integrations/agent-hosts.md#recover-without-acting-twice).

### Protocol versions and limits

`2025-11-25` also uses initialization. For `2026-07-28`, supply protocol metadata on each request instead, alongside `name` and `arguments` for calls. For example, on a fresh connection:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
```

Requests are serial, not batches. Allow at most 100 calls per second.
Input lines over 8 MiB terminate the server. There's no in-flight
interruption or streaming `watch` tool. Call `changes` with the previous
cursor, or use the CLI for a continuous feed.
