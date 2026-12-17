## Decisions

- Embed the source skill rather than fetch it or maintain a second copy. The active binary determines what `current` means. Switching binaries can change that answer without changing any installed files.
- Store a versioned SHA-256 digest of `SKILL.md` in `doct/.doct-install` rather than a global registry. Each host or project can be managed independently. Matching the current skill alone doesn't establish ownership. Compare the installed content with the receipt before comparing it with the bundle. A receipt protects against accidental replacement, not a malicious writer with the same permissions.
- Require an absolute home for the default and physical paths without symbolic links or `..` components. Stage a complete package beside the destination. Publish a new installation only if the destination is absent. For an upgrade, atomically exchange the staged and verified packages. For removal, move the verified package aside first. Delete only entries checked against the original snapshots.
- Limit cleanup to a verified package. The shared parent may predate setup or contain other skills. Never infer that a missing or damaged receipt authorizes deletion.

## Recovery

An interruption can leave a hidden `.doct-*` staging directory beside the package. Inspect and back it up separately. Setup doesn't sweep neighboring directories based on their names.

After interruption, inspect the same target with `status`. Retry installation for an absent or intact outdated package. For an unrecognized or changed package, preserve the whole directory outside host discovery before starting fresh. Inspect unsafe paths separately rather than following links or forcing replacement. To stop using setup, uninstall each intact package with the corresponding directory argument before removing the executable. No review rollback or session cleanup is needed.
