---
layout: default
title: CLI reference · dotsync
---

# CLI reference

Place options before paths. Run `dotsync --help` for all command forms or `dotsync --version` to check your version.

| Task | Command |
| --- | --- |
| Preview or apply a checkout | `dotsync install [-n] [directory]` |
| List local changes | `dotsync status` |
| Show local edits | `dotsync diff` |
| Show incoming changes | `dotsync diff --source [directory]` |
| [Restore](#restore) a deployed copy | `dotsync restore path` |
| [Copy a local edit back](#adopt) | `dotsync adopt [--force] path` |
| [Stop tracking a file](#forget) | `dotsync forget path` |
| [Approve a change once](#override) | `dotsync override path` |
| [Remove all managed files](#uninstall) | `dotsync uninstall [-n]` |

## Configuration

`install` and `diff --source` look for [dotsync.toml](configuration.md) in the specified checkout directory or the current directory. They never search parent directories. Only these two commands take tags.

```sh
dotsync install -n ~/dotfiles
dotsync install ~/dotfiles
```

**Each install replaces the previous selection.** Include every tag you want to keep. The first install binds the home to one checkout. To switch, preview and [uninstall](#uninstall) the old deployment first. A symlink to the same checkout works.

The ledger in `~/.local/state/dotsync/` stores the last installed contents in plaintext. Protect it and its backups.

## Options

| Option | Effect |
| --- | --- |
| `--home DIR` | Use an existing directory for files and the ledger. Defaults to `$HOME`. |
| `-n, --dry-run` | Preview a change without prompting or writing. |
| `-t, --tags LIST` | Select [tags](configuration.md#choose-packages-with-tags) when the config omits `tags_file`. Repeat or separate with commas. |
| `--ignore-case=BOOL` | Override filesystem case detection for the whole home with `true` or `false`. |
| `--json` | Print the complete plan and results as [JSON](#json-output). |
| `-v, --verbose` | Include unchanged paths in text output. |
| `-q, --quiet` | Suppress normal output. Prompts and errors remain visible. |
| `-h, --help` | Show help. |

`--quiet` cannot be combined with `--verbose` or `--json`.

## Conflict modes

Choose one mode for `install` or `uninstall`. [Blocking conflicts](behavior.md#what-stops-a-sync) stop every mode.

| Mode | When a file conflicts |
| --- | --- |
| `--strict` (default) | Stop the entire plan before writing. |
| `-i, --interactive` | Review each conflict before execution. Answer `y` to approve or press Enter to skip. End of input cancels the run. |
| `-l, --lazy` | Skip conflicting files and apply the rest. |
| `-f, --force` | Approve every resolvable replacement and deletion, including loss of local edits. |

Skipping an update keeps the previous ownership record and snapshot. Skipping a deletion releases ownership. Unmanaged files stay unmanaged. See [Resolving conflicts](resolution.md) to handle one path at a time.

## Read-only reports

| Command | Compared with the last install |
| --- | --- |
| `dotsync status` | Managed files and directories. Reports `MODIFIED`, `MISSING`, `TYPE` or `BLOCK`. |
| `dotsync diff` | Installed files, with local edits shown as a unified diff. |
| `dotsync diff --source ~/dotfiles` | Selected sources, including added or removed files, changed mappings and requested permissions. |

Local reports ignore unmanaged paths and work without a checkout. Before the first install they are clean. A source report ignores installed copies and shows all selected files as additions. Use `install -n` to see how the two sides [fit together](behavior.md#choosing-a-report).

Reports never prompt or write. Omit conflict modes. Use `--quiet` for exit status alone or `--json` for all entries.

### Save a diff

```sh
dotsync diff > local.patch
dotsync diff --source > incoming.patch
```

Path summaries go to stderr. In the patch, `-` lines show the last installed version and `+` lines show the selected side. Paths start at the home directory. Missing files use `/dev/null`. **Diffs can contain secrets.**

An empty patch can still mean differences. Changes to modes, ownership, types and empty files have no text hunks. Binary data, invalid UTF-8, escape bytes, files over 2 MiB and missing legacy snapshots get summaries only.

## Uninstall

```sh
dotsync uninstall -n
dotsync uninstall
```

Uninstall covers **all managed paths across all tags**. Use `--home DIR` to select another home. The command rejects checkout paths and tags and works even if the checkout is gone.

Dotsync removes unchanged managed files and empty directories it created. Local edits stop removal by default. `--lazy` keeps edited files and releases them. **`--force` approves deletion of local edits.**

The executable, checkout and ledger infrastructure remain. Once no owned paths remain, uninstall clears the checkout binding.

## File commands

Use a path inside the selected home. Relative paths start at the current working directory, even with `--home`. File commands ignore configuration and tags. They accept `-n`, `--json` and `--quiet`. They never prompt and reject `--verbose` and conflict modes except for `adopt --force`.

### Restore

`dotsync restore ~/.zshrc` **discards local edits** and restores the ledger snapshot and its recorded permission bits, even if the checkout has changed or disappeared. It recreates missing parents. A symlink at the destination is replaced without following it. A linked parent, directory at the file path or missing snapshot prevents restoration.

Use `restore --mode` to restore only the recorded permission bits while keeping local edits. Use `restore --content` to restore only the deployed bytes while keeping local permission bits. These mutually exclusive options require an existing regular file, reject symlinks and leave the ledger unchanged. Mode restoration refuses to change a hard-linked file because chmod would affect all of its names.

### Adopt

`dotsync adopt ~/.zshrc` copies local contents to the **source recorded at the last install**. Preview with `dotsync adopt -n ~/.zshrc` to verify the path. Other destinations may share this source. Adopt preserves source permissions and leaves the installed file and ledger unchanged.

Both files must already exist and be regular files. Links at either file or in the parent path are refused. The current source contents must match the ledger digest. `adopt --force` bypasses only that digest comparison. It cannot create a missing source.

### Forget

`dotsync forget ~/.zshrc` removes ownership and the snapshot, even if the destination is already missing. It leaves the filesystem copy untouched. If the configuration still requests the file, a later install recreates a missing copy or fast-forwards a matching copy. A differing copy triggers an unmanaged-file conflict. Remove the mapping or exclude the file to stop deploying it permanently. Forgetting a path leaves the checkout binding intact.

### Override

```sh
dotsync override ~/.zshrc
dotsync override --list
dotsync install -n ~/dotfiles
```

An override approves one observed destination for the next install. It accepts a modified file, an unmanaged file or a symlink at the file path. Missing paths, unchanged managed files, directories, special files and linked parents are refused.

**Preview the action after approval.** Local edits, mode changes, symlink target changes or a changed ledger record invalidate the match. Source and tag changes can turn a replacement into a deletion without invalidating approval. A matching `OVERRIDE` still shows the conflict reason and does not itself cause exit 2.

`--list` shows stored approvals, including stale ones. Revoke an approval with `dotsync override --clear ~/.zshrc`. A full restore or forget clears it too. Partial restores leave it in place.

Previews and aborted plans preserve approvals. Each successfully committed file consumes its override even if a later operation fails. A completed install clears leftover stale approvals. Uninstall never applies overrides and clears them on completion.

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Clean report, conflict-free preview or completed operation without skips |
| `1` | Blocking conflict, error or canceled prompt |
| `2` | Report differences, preview conflicts, strict refusal of resolvable conflicts or skipped files |

## JSON output

```sh
dotsync install --dry-run --json
```

Use both flags for a read-only preview. `--json` alone can apply changes. Prompts and errors go to stderr. Capture both streams separately.

For [automated diagnosis](resolution.md), check entries with a nonempty `conflicts` array and no matching `override`. Compare `actual` with `owned` to identify local edits and with `desired` to understand the proposed operation. Use `dotsync diff --json` for local content changes or `dotsync diff --source --json` for incoming changes. These diffs can include sensitive file contents.

If resolution stops the plan, all entries have `result` set to `aborted`. This includes unaffected paths. If execution fails on a path, that entry has `result` set to `failed` and an `error` message. Earlier operations can already have taken effect. Errors before a plan exists, such as invalid TOML, are reported on stderr without a JSON plan.

For deployment plans and reports, exit code `0` or `2` comes with a JSON array on stdout including unchanged paths. Local reports list only ledger entries and leave `desired` empty. Source reports leave `actual` empty and `destination_changed` null. Reports can include `detail` for a human-readable explanation and `diff` for unified text changes.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination |
| `desired`, `owned`, `actual` | Requested object, ownership record and observed object |
| `action` | [Proposed operation](behavior.md#reconciliation-matrix) or the status of a managed path |
| `detail` | Explanation of a reported difference, when available |
| `diff` | Unified text changes for a file, when available |
| `conflict` | Human-readable reason for a conflict, when present |
| `conflicts` | Machine-readable reason codes, or an empty array for a conflict-free entry |
| `source_changed` | Whether the desired kind, source path, digest or deployed mode differs from the ledger. Available for install plans and source reports with an ownership record. |
| `destination_changed` | Whether the observed kind, digest or mode differs from the ledger. Requires an ownership record and an observable destination. |
| `override` | `true` when the pending approval matches this install action |
| `result` | `aborted`, `ok`, `skipped`, `failed` or `unmanaged` for parents created during ledger setup. Absent for previews and pending operations. |
| `error` | Execution error for a failed path, when available. |

### Conflict codes

Both change flags refer to the state **before execution** and are `null` when unavailable. A missing file with an existing ledger record counts as changed. An empty conflict array can accompany changes, including `FAST-FORWARD`. Local reports use actions such as `MODIFIED` or `MISSING` to report drift. File commands return their own action summaries.

| Code | Meaning |
| --- | --- |
| `content`, `mode` | Installed bytes or permission bits differ from the ownership record. Both codes can occur together. |
| `unmanaged` | Existing object has no ownership record and conflicts with the requested installation. |
| `type` | Destination kind differs from its ownership record. |
| `symlink_parent` | A required directory is a symlink. |
| `parent` | An ancestor blocks this path. Inspect the ancestor first. |
| `access` | Required directory access is unavailable. |
| `nonempty_directory` | Replacing a directory would leave children behind. |

## Recovery

Destinations must share a filesystem with `<home>/.local/state/dotsync/tmp/`. After an error, repeat the same command with `--dry-run`. Keep the same home and, for syncs, the same tags. Completed operations remain in effect. There is no automatic rollback. See [interruption and recovery](design.md#interruption-and-recovery) for ledger and staging details.

## Upgrading

Check `dotsync --version` before upgrading. If your tag file contains `#` comments, remove them. Use whitespace between tags. Replace `install --diff` in scripts with `diff --source` for incoming changes or `install -n` for the deployment plan.

The default conflict mode is strict. Use `-i` for prompts. An existing file matching the requested contents and permissions now becomes managed automatically.

### Upgrading from v0.3.0

1. Convert the JSON array to the TOML [format](configuration.md). Keep the same mappings and tags. Use `mappings = [ ... ]` and `=` between field names and values. Only `dotsync.toml` is loaded.
2. From the original checkout, run `dotsync install --dry-run` with your usual tags. Confirm the plan before running `dotsync install` with the same tags. Previews leave the database untouched.
3. The first install binds the home to that checkout and records snapshots for verified files, including unchanged ones. Older ledgers have no checkout root, so dotsync cannot verify the first choice. Avoid older binaries after migration.

### Older ledgers

A writer upgrades schema 1 or 2 to 3 transactionally. Older binaries cannot open the upgraded database. The next install fills missing snapshots for verified unchanged files.

Version 0.1.0 used `state.db`. Version 0.2.0 reads that file in place during previews and renames it to `ledger.db` on write. It stops if both exist. Version 0.1.0 cannot see the renamed ledger.
