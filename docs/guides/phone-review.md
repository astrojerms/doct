# Review a presentation from a phone

Use a protected `doct present` or `doct resume` to send a private batch of
feedback from your phone while the agent continues on the host. The phone
uses a browser; the agent still reads the same feedback and replies through
local doct commands. Don't forward a default presentation or `doct demo`:
their open loopback listeners have no login.

## Prepare the network and document

- Connect the host and phone to your configured Tailscale network (tailnet).
  Find the host's Tailscale IP. Configure the tailnet's access rules (ACLs or
  grants) to allow only the intended reviewers' devices to reach the review
  port on that host. Doct binds the address you provide; an IP address is
  not by itself proof of privacy or correct access rules.
- Choose a dedicated DNS name that resolves to that Tailscale IP on the
  phone. Provide a currently valid certificate chain for that DNS name and
  its matching private key. The phone must trust the certificate chain
  without exceptions. Don't share the name with untrusted services, even
  on other ports: browser cookies aren't isolated by port.
- Review the exact source and any existing shared discussion before
  granting access. **Even readers can see the full original source**, including
  HTML comments and anything else omitted from the passive preview. Don't
  include private interview notes or other material the audience shouldn't
  read. The preview doesn't run authored scripts, apply authored CSS, or
  fetch external resources. It can display validated inline SVG and explicitly
  granted local images. Review any granted image before sharing it, too.

This is direct HTTPS. Doct doesn't configure Tailscale, DNS, certificates,
trust on the phone, or network rules. Don't use a reverse proxy, Tailscale
Serve, or Funnel for this workflow. Doct checks the HTTPS authority and
browser origin, not forwarded headers or Tailscale peer names.

## Give reviewers the least access they need

Create a private JSON file outside the repository. Put only human accounts
in `users`; each needs a unique `name`, a `role`, and its own random `token`.
These permissions apply only to the bound presentation, not all documents
on the host or its local MCP server.

| Access | What it allows |
| --- | --- |
| `reader` | Read the original source, preview, and shared discussion. |
| `commenter` | Reader access plus queuing comments and replies privately and sending them together. |
| `commenter` with `"review_finish": true` | Commenter access plus ending submissions for everyone in this presentation. |

Doct takes attribution from the signed-in account. A display name in the
report, the presenter label, and a Tailscale peer name don't grant access.
This listener doesn't permit immediate discussion edits, remote moderation,
agent credentials, source writes, or session administration.

Use a regular owner-only access file (`0600` or `0400`), not a symlink. Names
must be nonblank without leading or trailing whitespace or control
characters, and unique even ignoring case. Use a different random secret
of 32–1,024 visible ASCII characters without spaces for each person. For
example, this Bash snippet creates a private directory and an ordinary
commenter account using OpenSSL and `jq`, without printing the token or
putting it in a command argument:

```bash
private=$(mktemp -d) || exit 1
private=$(cd "$private" && pwd -P) || exit 1
(
  set -euo pipefail
  umask 077
  openssl rand -hex 32 | jq -R '{users:[{name:"Jo",role:"commenter",token:.}]}' > "$private/access.json"
)
```

Use `reader` for someone who only needs to read, and add `"review_finish": true`
only to a designated commenter's entry. Don't commit credentials or the TLS
key, enable shell tracing, or put tokens in URLs, commands, logs, or shared
messages. Give each person only their own token using a private channel
separate from the URL. Anyone with their token can sign in as them.

## Start the presentation

In the same shell, put the certificate chain and key in the private
location used below, or substitute their actual paths. Replace
`100.100.100.10` with the host's Tailscale IP, `review.example.org` with
its dedicated DNS name, and `8443` with the permitted port. For IPv6,
write `--addr '[IPV6_ADDRESS]:8443'`, substituting the literal address.
`--addr` is an exact local interface bind, not a name or a wildcard.
`--public-host` is the DNS name only, not a URL, IP address, or host and port.

```bash
doct present report.html --addr 100.100.100.10:8443 \
  --public-host review.example.org --access "$private/access.json" \
  --cert "$private/chain.pem" --key "$private/key.pem" --wait --json
```

Send only the actual HTTPS `url` from `review.ready` to the intended
reviewers. This readiness line has no `tui` command; keep the local path
and host output private. The `--wait` stream still delivers feedback and
finish to the host. A host that polls can still use `doct feedback` or
[bound local MCP](../reference/presentations.md#poll-with-mcp).

If the listener stops, use `doct resume REVIEW_ID` in place of
`doct present report.html` with the same protected options. The access
and TLS settings aren't inherited. Verify fresh readiness before sending
the link again. Stopping isn't finishing, and a finished review stays
finished after resume. If a finish request might have succeeded, omit
`--wait` when you resume: `--wait` replays the finish event and exits.

## Send feedback and read the reply

These steps use the controls for an HTML presentation. For Markdown, use
**Preview review** in place of **Review & send**.

1. On the phone, open the exact HTTPS URL, including its port, while
   connected to the tailnet. If the browser warns about trust or the name,
   stop and ask the host to fix DNS or certificate trust. Don't click through
   the warning or replace the name with an IP address.
2. Sign in with your token. To jump to a section of an HTML report, tap
   **Outline** above the report and choose a section. See
   [how HTML outlines and disclosures work](sharing.md#what-the-browser-preserves).
3. If you have commenter access, select text with the phone's selection
   handles, choose **Comment**, and queue a comment. Check the selection
   details if the same wording appears more than once.
4. Tap **Review & send** above the report. If you don't have a draft or
   pending submission, find it under **More** instead. Check the passage
   and any queued replies, then choose **Send review**. Other reviewers and
   the local agent don't see your queue before you send it.
5. Check the receipt. In an HTML report, tap **Comments** and open the
   published thread to see the local agent's reply or queue a follow-up.
   Tap **Close comments** to return to your reading position.
6. If the host designated you to finish, send any remaining feedback first,
   then choose **Finish review** (under **More** in HTML). Finishing closes
   submissions for everyone; it doesn't send unsent work, edit the document,
   or delete discussion.

### Recover after an interrupted send

Before you send, open **Review & send**, expand **Local recovery**, and
choose **Protect draft**. Keep the recovery code separately. The browser
keeps an encrypted copy in the same profile and HTTPS origin, bound to
this presentation and your authenticated account.

If the host's file becomes unavailable while you're drafting, keep the
tab open. When doct can verify the same login, it hides the document and
your work. Choose **Retry** or wait for the document to return. The draft
reopens only in the same live session. Nothing sends automatically.
Without encrypted recovery, reloading, signing out, or replacing that
login loses unsent work, even if you sign in with the same token.

If the connection drops or the sign-in expires, keep the original tab
open. If the page asks you to sign in again, verify the trusted HTTPS
destination and use the same credential, not another account or a
replacement token with the same display name.

- If you tried to send without enabling recovery, open **Review & send**
  after signing in again and choose **Restore unconfirmed submission**.
  Reloading, signing out, a detected account switch, or more than 16
  verified restarts removes this memory-only copy. Unsent work without
  recovery is lost when the login expires.
- If you saved an encrypted copy, open **Review & send** (under **More**
  when the report shows no pending work). Expand **Local recovery**, choose
  **Restore draft**, and enter the code. Confirm **Use this session** only
  after checking the live presentation and signed-in account.

Use one account per browser profile. Before handing the device to someone
else, wait for confirmation in the tab where you chose **Sign out** (under
**More** in HTML).
A sign-out request in another tab isn't confirmation. If the session
changed, check the current account and sign out again. Tabs share a
session cookie. Avoid overlapping sign-ins and sign-outs, especially if
the browser blocks shared storage or lacks Web Locks. A tab can miss an
account switch if it misses a
[sign-in notice](../reference/http-api.md#presentation-api).

Use only one tab to recover a draft. The browser saves the exact submission
just before sending it. If the tab crashes at that point, or another tab
opens the saved copy while the send is interrupted, the copy can show a
pending submission even if the server never received it.

Choose **Retry submission** to send that exact request or confirm it if
the server already received it. Don't retype the batch and press **Send
review** again to replace an uncertain send. A newer cursor or a finished
review isn't proof that your particular request succeeded.

If the listener stopped before you received a finish receipt:

1. On the host, check `doct feedback REVIEW_ID --json` and resume the same
   review **without `--wait`**. Use the original DNS name and port and the
   complete protected options. Verify that the new `review.ready` URL
   matches the original HTTPS origin before telling the reviewer to retry.
2. On the phone, keep the original tab open. Sign in with the original
   credential if prompted, open **Review & send**, and restore the pending
   finish as described above. Choose **Retry submission** and check the
   receipt rather than issuing a new finish.

If access changed, the binding doesn't match, or you no longer have the
pending operation, don't guess whether it committed. Ask the host to check
local feedback for that review before sending anything again. Don't share
your token or private draft in a troubleshooting message.
