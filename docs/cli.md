---
layout: default
title: CLI reference · dotsync
---

# CLI reference

```text
dotsync [options] <config>
dotsync --status [options]
dotsync --diff [options] <config>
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
| `--status` | Check installed paths against the ledger without a config or tags. |
| `--diff` | Show proposed changes and unified text diffs for the selected config and tags. |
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

## Read-only reports

These flags are in the development build. Run `dotsync --help` to check availability.

```sh
dotsync --status
dotsync --status --json
dotsync --diff --tags mac,sops dotsync.json
```

**What changed locally?** `--status` compares managed paths with the last recorded contents digest, file permissions and object type. It reports `MODIFIED`, `MISSING`, `TYPE` or `BLOCK`. It ignores unmanaged files and never opens the sources. An empty or absent ledger gives a clean report. The ledger stores hashes, so it cannot reconstruct old lines.

**What would a sync change?** `--diff` takes the same config and tags as a sync. It shows planned actions, including conflicts and ownership changes, with unified diffs for changed text. Lines beginning with `-` come from the installed file and `+` lines come from the selected source. A missing side is labeled `/dev/null`. Permission changes show the old and new modes. Binary data, invalid UTF-8, escape bytes and files larger than 2 MiB get summaries. Blocked actions show their reason. Diff output can contain sensitive file contents.

Neither report writes, prompts or needs `--dry-run`. Choose one report at a time and omit `--uninstall`, `--interactive`, `--lazy` and `--force`. Use `--quiet` for the exit code alone, `--verbose` to include unchanged paths or `--json` for all entries. Both return 0 when clean, 2 for differences or blocked actions and 1 for errors.

## Uninstall

Available in v0.2.0 and later.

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

On exit code `0` or `2`, stdout contains a JSON array including unchanged paths. Status lists only ledger entries and leaves `desired` empty. Reports can include `detail` for a human-readable explanation and `diff` for unified text changes.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination |
| `desired`, `owned`, `actual` | Requested object, ownership record and observed object |
| `action` | [Proposed operation](behavior.md#reconciliation-matrix) or the status of a managed path |
| `detail` | Explanation of a reported difference, when available |
| `diff` | Unified text changes for a file, when available |
| `conflict` | Reason for a conflict, when present |
| `result` | After execution, `ok` or `skipped`. Parents created during ledger setup report `unmanaged`. |

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Clean report, conflict-free preview or completed operation without skips |
| `1` | Error or canceled prompt |
| `2` | Report differences, preview conflicts or skipped files |

## Recovery

Destinations must share a filesystem with `<home>/.local/state/dotsync/tmp/`. After an error, repeat the same command with `--dry-run`. Keep the same home and, for syncs, the same tags. Completed operations remain in effect. There is no automatic rollback. See [interruption and recovery](design.md#interruption-and-recovery) for ledger and staging details.
