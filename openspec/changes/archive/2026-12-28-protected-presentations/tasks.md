## 1. Transport and permission checks

- [x] Exercise `present` and `resume` over real HTTPS with an exact literal interface bind, a separately configured certificate name, and human access. Check that unsafe or incomplete configurations fail before readiness and never fall back.
- [x] Check open `present`, `resume`, and `demo` for unchanged numeric loopback, permissions, and readiness. Check protected JSON readiness for no `tui` or secrets, verify ordered events through protected `--wait` and `feedback`, and check the existing bound local MCP workflow.
- [x] Check unauthenticated requests, reader/commenter separation, explicit finish permission, signed-in attribution, origin and bound presentation checks, denied source writes and administration, and exact receipts across permission changes or revocation.

## 2. Browser review and recovery

- [x] On protected HTTPS, send queued feedback on the second of two repeated HTML passages containing inline markup and multibyte text. Check that the draft wasn't published early and that the host receives the exact revision, UTF-8 byte range, quote, and thread ID. Post a bound local CLI reply and see it on the same thread without changing the source.
- [x] Lose a send receipt and exercise expired sign-in. Restore an unconfirmed in-memory operation in the same tab after signing in again, and test encrypted recovery after signing back in. Retry the exact operation only for the same credential and presentation. Verify one delivery and no wrong-principal content or receipt disclosure. Confirm a normal commenter can't finish.
- [x] Check that local Markdown and HTML browser and terminal flows still work.

## 3. Physical phone tailnet smoke checklist

Neither a physical iPhone nor an Android phone was available for this change. A host-side smoke check used the actual Tailscale interface, a disposable DNS identity and a verified TLS certificate; it did not test access from another peer. The browser journeys used phone-sized touch emulation and aren't physical-device evidence.

To verify on devices, run the following on iOS Safari and Android Chrome connected to the configured tailnet. Record the tested head, OS and browser versions, and results by device. Use a disposable report and distinct test tokens; redact tokens, private details, and access files.

- [ ] For each device, open the dedicated DNS URL over the tailnet without a trust warning or certificate exception. Verify sign-in is required; confirm a device or peer outside the configured access rules can't reach the listener.
- [ ] For each browser in portrait, sign in as a reader and check that the report and published discussion are readable but there is no send or finish action. Sign in as a regular commenter, use native touch selection across inline formatting in the second repeated passage, type with the software keyboard, preview the private batch, and send once. Check that important controls remain reachable and the exact feedback reaches the host. Confirm the bound local agent's reply appears on the phone and finish is unavailable.
- [ ] For each device, turn on **Protect draft**, then interrupt the response after the host records a send. Reopen the trusted browser destination, sign in as the same commenter, restore the saved draft, and retry the pending operation explicitly. Confirm there is still only one delivery. On a separate run, switch to a different account on that browser and confirm the original private batch and receipt are not exposed or sent as that account.
- [ ] For each device, use a designated commenter on a fresh review to finish, verify the acknowledgement and one ordered `review.finished` host event, and confirm the source is unchanged.

## 4. Documentation and integration

- [x] Document setup, source disclosure, separate token handoff, capability, and recovery in the docs and skill.
- [x] Validate the OpenSpec delta, record verification results and device gaps, and sync the active spec. Independent review and exact-head CI are tracked on [issue #142](https://github.com/astrojerms/doct/issues/142).
