# Tasks

## 1. Establish the policy

- [x] 1.1 Add the **Source install** check for exact PR heads and `main` pushes, retaining all seven pre-cutover checks on the policy PR without staging native release artifacts on `main`.
- [x] 1.2 Document Go installation, upgrade and active binary selection; align the project brief and `CONTRIBUTING.md` with the cutover, exact-main gate, publisher privileges, and public verification.
- [x] 1.3 Specify source installation and publication, update the binary-version contract, and retire the active native distribution specs without changing archived proposals.
- [x] 1.4 Validate the change and active specs with strict OpenSpec validation. The change passed before archiving; `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` passed all 24 active specs after sync.

## 2. Cut over and verify

Track the independently reviewed policy and cleanup PRs, exact-head and
exact-main checks, public install evidence, and publication on
[release issue #135](https://github.com/astrojerms/doct/issues/135). Follow
the [release procedure](../../../../CONTRIBUTING.md#publish-a-release).
