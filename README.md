# dotsync

dotsync is a proposed one-way dotfile installer. It copies files into place and tracks the copies it owns so it can clean up stale files without deleting local edits.

**Design stage.** There is no executable yet. The plan is a single Go binary using only the standard library, with JSON for both configuration and machine-local state.

The proposed CLI takes one configuration file. Untagged mappings form the base installation. Tags add extras for that run.

```sh
dotsync --dry-run --tags mac,sops dotsync.json
```

Each mapping defaults to `"dest": "."`, so `{"src": "shared/git"}` installs the contents of `shared/git` directly under the selected home. Set `"readonly": true` on a mapping to remove write permissions from deployed files while preserving read and execute permissions.

Use `--home DIR` to stage relative destinations and the ownership manifest under a different home directory. Add `--json` to a dry run for a machine-readable plan.

**Each run describes the whole installation.** Running `dotsync dotsync.json` without tags removes previously installed extras if they are unchanged. By default, dotsync asks about each conflict. Use `--lazy` to skip conflicts or `--force` to approve all proposed file actions, including deletion of locally edited files.

**Skipping a conflict releases ownership.** The file stays on disk. If still desired next time, it conflicts as an unmanaged file. Otherwise, dotsync leaves it alone.

- [Design](docs/design.md) covers mappings, tags, path identity, reconciliation and migration from GNU Stow.
- [Acceptance tests](docs/acceptance.md) describe the behavior to verify before using dotsync on a real home directory.

## First milestone

Settle the [open design questions](docs/design.md#open-decisions) and agree on acceptance scenarios before building the installer. Start with a read-only planner against disposable fixtures. GNU Stow still manages the live home directory.

A standalone Go binary can run before Python or uv is available. Development starts on Apple Silicon macOS, with Linux arm64 and amd64 as cross-compilation targets and Orb as the first Linux test environment.
