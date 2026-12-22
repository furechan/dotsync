---
layout: default
title: CLI reference · dotsync
---

# CLI reference

```text
dotsync [options] <config>
```

Put options before the single JSON configuration file. Preview the complete installation, then repeat the command without `--dry-run` to apply it.

```sh
dotsync --dry-run --tags mac,sops dotsync.json
dotsync --tags mac,sops dotsync.json
```

**Include every extra you want to keep.** Omitting a tag can delete files from a previous sync. Keep the checkout separate from mapped destinations so cleanup cannot delete source files.

## Options

| Option | Behavior |
| --- | --- |
| `--ignore-case=BOOL` | Override automatic case detection for the selected home. |
| `--home DIR` | Use DIR for relative destinations and the ownership ledger. Defaults to `$HOME`. |
| `-t, --tags LIST` | Enable comma-separated extras. Repeated flags combine their tags. |
| `-i, --interactive` | Ask about each conflict (default). |
| `-l, --lazy` | Skip conflicts and release ownership of skipped files. |
| `-f, --force` | Approve all proposed file actions, including deletions. |
| `-n, --dry-run` | Preview the plan without prompting or writing. |
| `--json` | Write machine-readable output to stdout and diagnostics to stderr. |
| `-v, --verbose` | Include unchanged files and directories in human-readable output. |
| `-q, --quiet` | Suppress normal output while preserving errors. |
| `-h, --help` | Show help. |
| `--version` | Show the version. |

Choose at most one conflict mode. You cannot combine `--quiet` with `--verbose` or `--json`. Quiet mode still allows prompts.

## Installation home

Use an existing directory for `--home`. All destinations must stay inside it. The selected home also determines which ownership ledger dotsync reads. To test a configuration against an empty home, run this from the checkout.

```sh
demo=$(mktemp -d)
dotsync --home "$demo" --dry-run --tags mac dotsync.json
```

Case detection applies to the whole home. If detection fails, dotsync assumes case-insensitive lookup on macOS and case-sensitive lookup on Linux. Override it with `--ignore-case=true` or `--ignore-case=false`.

## Base installation and extras

Supply one JSON file containing a list of unnamed directory mappings. Only `src` is required. The optional fields are `dest`, `tags` and `readonly`. Omitting `dest` is equivalent to `"dest": "."`, which places the contents of `src` directly under the selected home.

```json
[
  {"src": "shared/git"},
  {"src": "shared/zsh", "readonly": true},
  {"src": "mac/iterm",   "tags": ["mac"]},
  {"src": "linux/tmux",  "tags": ["orb", "ec2"]},
  {"src": "shared/sops", "dest": ".config/sops", "tags": ["sops"]}
]
```

Resolve relative `src` paths against the configuration file's directory and relative `dest` paths against the selected home. Recursively copy each file using its path relative to `src`. For example, `shared/git/.gitconfig` lands at `~/.gitconfig` and `shared/sops/config.yaml` lands at `~/.config/sops/config.yaml`.

Untagged mappings form the base and always participate. Each requested tag adds every mapping that lists it. A mapping with several matching tags participates once. Neither mapping order nor tag order gives a file priority over another at the same destination.

| Invocation | Desired installation |
| --- | --- |
| `dotsync dotsync.json` | Git and Zsh |
| `dotsync --tags mac dotsync.json` | Git, Zsh and iTerm |
| `dotsync --tags mac,sops dotsync.json` | Git, Zsh, iTerm and SOPS |
| `dotsync --tags orb,ec2 dotsync.json` | Git, Zsh and tmux |

**Every run reconciles the entire installation.** Supply all wanted extras together on each run. After installing with `--tags mac,sops`, running with only `--tags mac` removes unchanged files owned solely through the SOPS mapping. Local edits trigger conflicts by default. Running without tags returns to the base installation. Use `--dry-run` to preview all changes, including deletions.

Each active mapping requires its destination directory, even when the source is empty. dotsync creates missing parents and leaves existing directories unmanaged. Empty subdirectories are omitted unless mapped directly. Unknown tags, duplicate file destinations and configurations with no active mappings are errors.

## Source symlinks

Each active `src` must be a real directory. dotsync copies only regular files and skips all symlinks inside the source tree, including broken links and links to directories.

If a regular file becomes a symlink and no other mapping supplies its destination, the old owned copy becomes a cleanup candidate. The usual digest and mode checks still protect local edits.

## Read-only copies

By default, or with `"readonly": false`, preserve each source file’s permissions. With `"readonly": true`, clear the owner, group and other write bits on every deployed regular file in the mapping. Preserve read and execute bits. Leave source files and directory permissions untouched.

Use the resulting mode when comparing desired files with installed copies and when recording ownership. Changing only `readonly` can require a permission update even when the file contents are unchanged.

## Conflict modes

An existing regular file at a desired destination with no ledger entry is a conflict, even when its contents and mode match exactly. The same rule applies when a first install copied the file but stopped before recording ownership.

Local changes to contents or permissions also cause a conflict, including when a file is scheduled for deletion. Interactive mode reads all answers from stdin before writing. Press Enter to skip a file. End of input cancels the sync.

| Mode | When a file conflicts |
| --- | --- |
| Interactive (default) | Ask whether to perform the proposed action or skip this file. Show the path and action, including when the only change is taking ownership. |
| `--lazy` | Skip the file without prompting. Leave the file untouched and remove any ownership entry. |
| `--force` | Perform the proposed action without prompting. Replace a differing file, adopt an identical unmanaged file without rewriting it, or delete an obsolete owned file even if locally edited. |

**Skipping releases ownership.** Whether skipped interactively or with `--lazy`, the file stays on disk and has no ownership entry. If the path is still desired on the next run, the existing file conflicts as unmanaged, even if identical. If the path is no longer desired, dotsync leaves it alone. This also applies to a declined deletion.

Once adopted, a file is subject to normal cleanup. Configuration errors such as duplicate destinations stop the run in every mode. No mode permits recursive deletion of a destination directory.

A symlink at a desired file path can be replaced with approval. Its target stays untouched. A linked parent directory, insufficient directory access or a blocked type change stops the sync even with `--force`. Cleanup removes only empty directories created by dotsync.

## JSON output

```sh
dotsync --dry-run --json --tags mac,sops dotsync.json
```

Use this command for a noninteractive preview. `--json` alone still applies changes and can prompt. Prompts and diagnostics go to stderr. On error, check the exit status before parsing stdout.

The JSON array includes unchanged paths and parent directories. Each entry contains `path`, the requested object (`desired`), the ledger record (`owned`), the observed object (`actual`) and the proposed `action`. A `conflict` field explains why an action needs attention. After execution, `result` reports `ok` or `skipped`. A parent directory created while setting up the ledger gets the result `unmanaged`.

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Preview found no conflicts or sync completed without skips. |
| `1` | Error or canceled prompt. Earlier operations may have completed if execution had started. |
| `2` | Preview found conflicts or sync skipped files. |

## Recovery

Each successful operation updates the [SQLite ledger](https://github.com/furechan/dotsync/blob/main/cmd/dotsync/ledger.sql) under `<home>/.local/state/dotsync/ledger.db`. A failure stops the run and preserves earlier commits. Preview again before retrying. An interruption between a filesystem change and its database commit may leave a conflict. There is no automatic rollback or undo.

**Upgrading from v0.1.0 to the development build.** A dry run reads the old `state.db` in place. The next sync that opens the writer renames it to `ledger.db` without changing the records. If both files exist, dotsync stops. Avoid running v0.1.0 against a migrated home because it only recognizes the old name.

Destinations must share a filesystem with the staging directory at `<home>/.local/state/dotsync/tmp/`. A write run cleans up an interrupted copy. Dry runs leave staging untouched and refuse to open a ledger with SQLite journal or WAL sidecars. A normal run allows SQLite to recover an interrupted transaction.

See [Behavior](behavior.md) for examples of how dotsync handles individual paths.
