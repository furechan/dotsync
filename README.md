# dotsync

dotsync is a proposed one-way dotfile installer. It copies files into place and tracks the copies it owns so it can clean up stale files without deleting local edits.

**Design stage.** There is no executable yet. The plan is a single Go binary using only the standard library, with JSON for both configuration and machine-local state.

- [Design](docs/design.md) covers package selection, path identity, reconciliation and migration from GNU Stow.
- [Acceptance tests](docs/acceptance.md) describe the behavior to verify before using dotsync on a real home directory.

The first milestone is a read-only plan that we can compare with an existing Stow installation. Development starts on Apple Silicon macOS, with Linux arm64 and amd64 as cross-compilation targets and Orb as the first Linux test environment.
