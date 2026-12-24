# Changelog

## Unreleased

- Select files per mapping with `include`. Global exclusions take precedence. Preview narrowed mappings with `dotsync install -n` to see obsolete copies and local conflicts.

## v0.7.0

- Use `src = "shared/*"` to map all immediate, non-hidden package directories to a common destination. Each package inherits the mapping options. Loose files and symlinks are skipped.
- Active wildcards that match no directories stop planning. Duplicate targets remain errors. Existing explicit mappings keep working.

## v0.6.0

### Upgrading from v0.5.0

- **Breaking tag file change.** Separate tags with any whitespace. Existing one-tag-per-line files still work. Remove full-line and inline `#` comments before upgrading. The `--tags` option still uses commas.
- **Breaking CLI change.** Replace `install --diff` with `diff --source [directory]`. The new report compares deployed snapshots with the selected sources independently of local changes. Use `install --dry-run` to inspect deployment actions and conflicts.
- Both diffs write unified patches to stdout and diagnostics to stderr. Patch paths are relative to the selected home. Missing legacy snapshots produce a summary without consulting the checkout for old contents.
- Add a [documentation index](https://furechan.github.io/dotsync/llms.txt), an automatic sitemap and repository guidance for coding agents.

## v0.5.0

### Upgrading from v0.4.0

- **Strict by default.** Install and uninstall stop before writing on unresolved planning conflicts. Use `--interactive` for prompts.
- **Automatic ownership.** Install records matching regular files as `FAST-FORWARD`, including previously unmanaged files. Both contents and desired permissions must match. These files become eligible for cleanup and uninstall. Preview with `dotsync install -n`.
- **Ledger upgrade.** The next write upgrades the ledger to schema 3. Older releases cannot read the upgraded ledger. Read-only previews leave it unchanged.
- Use either `tags_file` or `--tags`. Combining them fails even if the file is empty. Multiple command-line tag lists still combine.

### Resolving conflicts

- Add `restore`, `forget` and one-shot `override` for individual files. Use `restore --mode` or `restore --content` for partial restores. Overrides use only the destination and ledger. The next install determines replacement or deletion.
- Add `adopt` to copy local contents to the existing recorded source. It preserves source permissions and leaves the ledger untouched. All four file commands resolve relative paths from the working directory.
- Report all conflicts in a completed plan. JSON includes `conflicts`, `source_changed`, `destination_changed`, aborted plans and per-path execution failures. See [Resolving conflicts](docs/resolution.md) for the agent workflow.
- Keep the last deployed snapshot when skipping an update so `status` and `diff` still show local edits. Skipped deletions still release ownership.

### Other changes

- Reject destinations inside the checkout or an active source directory even with `--force`. Protect the recorded checkout during uninstall. Linked parents appear as blocked paths in previews (exit 2).
- Add top-level `exclude` patterns across mappings. Previously installed files that become excluded follow normal cleanup rules.
- Rename the release asset `licenses.txt` to `THIRD-PARTY-NOTICES.txt`.

## v0.4.0

- **Breaking configuration change.** Convert `dotsync.json` to `dotsync.toml` before installing. The CLI still supports JSON output. See the [migration guide](docs/cli.md#upgrading-from-v030).
- Declare an optional `tags_file` in TOML. When declared, the file must be readable. Command-line tags add to its selection.
- Bind each installation home to one canonical checkout. Run `dotsync uninstall` before switching checkouts. The ledger records the effective tags without reusing them.
- Save the last deployed bytes in the private SQLite ledger. `dotsync diff` can show local edits even after the checkout changes or disappears. The ledger stores file contents in plaintext.
- Existing ledgers migrate on the next write. Run the first install from the original checkout. Older releases cannot read the upgraded schema.

## v0.3.0

- **Breaking CLI change.** Use `dotsync install [options] [directory]` and `dotsync uninstall`. Replace file arguments with the directory containing `dotsync.json`. The default is the current directory. Running `dotsync` alone prints help.
- Use `dotsync status` to check local drift and `dotsync diff` to inspect local edits. Use `dotsync install --diff` to preview all proposed changes. All three reports are read-only and exit with 2 for differences.

## v0.2.0

- Add `dotsync --uninstall` to remove files managed in the selected home without the original configuration or sources. Preview with `--dry-run` and use the usual conflict modes.
- Publish the documentation and installer at [furechan.github.io/dotsync](https://furechan.github.io/dotsync/).
- Rename the SQLite ownership database to `ledger.db`. Dry runs still read `state.db`, and the next sync migrates it without changing the schema. After migration, avoid v0.1.0 because it cannot see the renamed ledger.

## v0.1.0

First release for macOS arm64 and Linux arm64/amd64.

- Deploy independent file copies from a JSON configuration with additive tags and read-only mappings.
- Preview changes in text or JSON. Resolve file conflicts interactively or with `--lazy` and `--force`.
- Track file and directory ownership in SQLite after each completed operation.
- Stage verified copies privately and protect locally edited files during cleanup.

Use a disposable home for migration testing. Keep sources separate from destinations. The filesystem and ownership database commit independently, so an interrupted run may need conflict resolution.
