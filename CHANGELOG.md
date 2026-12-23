# Changelog

## Unreleased

- Add `--status` to check installed paths against the ownership ledger without a checkout.
- Add `--diff` to show unified diffs from installed files to selected sources. Both reports are read-only and return exit code 2 for differences.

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
