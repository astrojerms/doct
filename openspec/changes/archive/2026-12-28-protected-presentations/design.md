## Access and transport

Use the existing human HTTPS authentication, cookies, and host and origin checks on the presentation listener. `--addr` selects one literal, local unicast IP and port; `--public-host` selects the DNS identity for HTTPS. A certificate and an access file don't make an unspecified or wildcard listener safe. Never derive the advertised authority from headers or accept proxy identity. Doct doesn't decide whether an IP is private: the operator must control reachability and, on a tailnet, configure Tailscale access rules for that host and port. The phone must resolve the dedicated name and validate its certificate without bypassing warnings.

A reader can read the bound presentation, including its exact source and shared discussion. A commenter can also publish private queued feedback. An explicit `review_finish` opt-in lets that commenter end delivery for everyone on this presentation. Protected presentations don't support immediate remote discussion changes, editor roles, or remote agent grants. Neither the presenter label, a peer name, nor authored HTML determines a contribution's identity or authorization.

## Delivery and recovery

Keep `review.ready`, cursor ordering, finish acknowledgement, feedback reads, and bound local MCP replies. The host still knows the local path; the browser doesn't. Omit `tui` only on protected readiness. The protected browser uses the authenticated actor (`view.actor`) and the server capability (`view.presentation.can_finish`); open local views don't add the capability field. The UI isn't a permission check: the server checks the current credential, role, exact presentation, and operation before acting.

Retain the original request and operation ID when a send or finish is unacknowledged. After checking the review and signing in again as the same principal if needed, reconcile the exact operation instead of building a replacement send. An identical committed operation can return its existing receipt only with current authorization and matching credential identity; a mismatch or late revocation can't reveal that receipt. If identity or context can't be confirmed, stop rather than reattribute or replay pending feedback. A receipt reconciles a past action; it doesn't authorize another one.

## Alternatives not taken

- Forward the open listener: this exposes the original unrestricted permissions.
- Support a reverse proxy or infer trust from Tailscale peer identity: this adds separate identity and network configuration paths. Use direct HTTPS with explicit configuration instead.
- Add a remote agent or terminal batch client: the agent already receives the same local events and replies through bound local MCP. The authenticated remote batch client is the browser.
