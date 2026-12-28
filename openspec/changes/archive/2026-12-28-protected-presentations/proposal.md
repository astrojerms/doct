## Why

A reviewer should be able to read an answer on a phone, send questions about selected passages, and continue the same review with the agent on the host. Forwarding the current open loopback port would give anyone who reached it the ability to read, send, or finish.

## What changes

- Add an opt-in direct HTTPS listener for `present` and `resume`. Require an exact local IP bind, an independent DNS name, an access file, and a matching certificate and key. Keep the existing open numeric-loopback default and `demo` unchanged.
- Admit human readers and commenters to the bound presentation only. Derive attribution from sign-in. Grant finish separately to designated commenters.
- Let a signed-in reviewer select text in the passive browser preview, queue feedback privately, send it, and see replies from the existing local agent. Recover an unacknowledged send safely after a disconnect or expired login.
- Keep the source, session binding, host readiness and event stream, and local CLI and bound MCP workflows intact. Protected browser clients don't receive or use a terminal launch command.

## Impact

The accepted scope is [issue #142](https://github.com/astrojerms/doct/issues/142). This changes the `presentations` contract. On a configured tailnet, the operator supplies the Tailscale IP, DNS, device trust, and network access rules. No Tailscale dependency, provisioning, proxy trust, Serve, Funnel, remote agent credentials, remote source writes, or release is included.
