---
layout: default
title: CLI reference · dotsync
---

# CLI reference

```text
dotsync [options] <config>
dotsync --uninstall [options]
```

For a sync, pass one JSON file after all options. **Each run describes the entire installation.** Include all extras you want to keep. Omitting a tag can delete previously installed files.

```sh
dotsync --dry-run --tags mac,sops dotsync.json
dotsync --tags mac,sops dotsync.json
```

## Options

| Option | Effect |
| --- | --- |
| `--uninstall` | Remove all managed files in the selected home. Omit the config and tags. |
| `-n, --dry-run` | Preview without prompting or writing. |
| `-t, --tags LIST` | Add extras. `-t mac -t sops` equals `--tags mac,sops`. |
| `--home DIR` | Use an existing directory for files and ownership records. Defaults to `$HOME`. |
| `--ignore-case=BOOL` | Override case detection for the whole home with `true` or `false`. |
| `-i, --interactive` | Ask about each file conflict (default). |
| `-l, --lazy` | Skip conflicting files and release ownership. |
| `-f, --force` | Approve file actions, including deletion of locally edited files. |
| `--json` | Print the complete plan and any results as JSON. |
| `-v, --verbose` | Include unchanged paths in text output. |
| `-q, --quiet` | Suppress normal output. Prompts and errors remain visible. |
| `--version` | Print the version. |
| `-h, --help` | Show help. |

The three conflict modes are mutually exclusive. `--quiet` is incompatible with `--verbose` and `--json`.

## Uninstall

Check `dotsync --help` for this flag. It is available in the development build and absent from v0.1.0.

```sh
dotsync --uninstall --dry-run
dotsync --uninstall
```

This targets **every path in the selected home’s ownership ledger**, across all tags. Use the same `--home DIR` for both commands to target another installation. Passing a config or `--tags` is an error. The source checkout can be gone.

Dotsync deletes unchanged managed files and removes directories it created only when empty. It preserves unrelated files. By default it asks before deleting edited files. Declining or using `--lazy` leaves edited files in place and releases ownership. **`--force` approves deletion of local edits.** The same [conflict rules](#conflict-modes), output flags and exit codes apply as for sync.

The dotsync executable and ledger infrastructure remain in place. With no owned paths, uninstall succeeds without writing anything.

## Configuration

`dotsync.json` is an array of directory mappings.

```json
[
  {"src": "shared/git"},
  {"src": "mac/aws", "tags": ["mac"], "readonly": true},
  {"src": "shared/sops", "dest": ".config/sops", "tags": ["sops"]}
]
```

| Field | Meaning | Default |
| --- | --- | --- |
| `src` | Source directory, relative to the config file or absolute | Required |
| `dest` | Destination inside the selected home, relative to it or absolute | `"."` |
| `tags` | Include this mapping if any listed tag is selected | `[]` (always included) |
| `readonly` | Remove all write bits from deployed files | `false` (preserve source permissions) |

dotsync copies regular files recursively and skips source symlinks. It creates the mapped destination even for an empty source. Keep the checkout separate from destination paths to prevent cleanup from deleting sources.

Unknown tags, missing active sources, duplicate file destinations and an empty selection stop the run. Mapping order gives no priority.

[See a complete checkout and matching commands](https://github.com/furechan/dotsync#example-dotfiles-checkout).

## Conflict modes

Interactive mode collects answers before writing. Answer `y` to approve or press Enter to skip. End of input cancels the run.

**Skipping releases ownership.** The file stays untouched. If it is still desired next time, it conflicts again. With `--force`, dotsync can adopt an identical file, replace a differing one or delete an obsolete one. [Some conflicts block every mode](behavior.md#what-stops-a-sync).

## JSON output

```sh
dotsync --dry-run --json --tags mac,sops dotsync.json
```

Use both flags for a noninteractive preview. `--json` alone can prompt and apply changes. Prompts and errors go to stderr.

On exit code `0` or `2`, stdout contains a JSON array including parents and unchanged paths.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination |
| `desired`, `owned`, `actual` | Requested object, ownership record and observed object |
| `action` | [Proposed operation](behavior.md#reconciliation-matrix) |
| `conflict` | Reason for a conflict, when present |
| `result` | After execution, `ok` or `skipped`. Parents created during ledger setup report `unmanaged`. |

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Clean preview or completed sync or uninstall without skips |
| `1` | Error or canceled prompt |
| `2` | Conflicts in a preview or skipped files during a sync or uninstall |

## Recovery

Destinations must share a filesystem with `<home>/.local/state/dotsync/tmp/`. After an error, repeat the same command with `--dry-run`. Keep the same home and, for syncs, the same tags. Completed operations remain in effect. There is no automatic rollback. See [interruption and recovery](design.md#interruption-and-recovery) for ledger and staging details.
