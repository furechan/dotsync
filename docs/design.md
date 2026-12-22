# dotsync design

dotsync deploys independent copies of regular files from a checkout to one machine. Changes never flow back into the checkout. The proposed Go CLI uses only the standard library. A machine-local JSON snapshot records the files successfully reconciled in the last completed installation.

## Proposed CLI

```text
dotsync [options] <config>
```

| Option | Behavior |
| --- | --- |
| `--home DIR` | Use DIR for relative destinations and the ownership manifest. Defaults to `$HOME`. |
| `-t, --tags LIST` | Enable comma-separated extras. |
| `-i, --interactive` | Ask about each conflict (default). |
| `-l, --lazy` | Skip conflicts and release ownership of skipped files. |
| `-f, --force` | Approve all proposed file actions, including deletions. |
| `-n, --dry-run` | Preview the plan without prompting or writing. |
| `--json` | Write machine-readable output to stdout and diagnostics to stderr. |
| `-v, --verbose` | Include unchanged files in human-readable output. |
| `-q, --quiet` | Suppress normal output while preserving errors. |
| `-h, --help` | Show help. |
| `--version` | Show the version. |

The three conflict modes are mutually exclusive. For a complete machine-readable plan, including conflicts and proposed actions, use `--dry-run --json`. For example, preview a staged installation with the following command.

```sh
dotsync --home /tmp/test-home --dry-run --json --tags mac dotsync.json
```

This reads ownership from `/tmp/test-home/.local/state/dotsync/manifest.json`. The checkout and configuration file stay in place. Relative sources still resolve from the configuration directory.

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

## Read-only copies

By default, or with `"readonly": false`, preserve each source file’s permissions. With `"readonly": true`, clear the owner, group and other write bits on every deployed regular file in the mapping. Preserve read and execute bits. Leave source files and directory permissions untouched.

Use the resulting mode when comparing desired files with installed copies and when recording ownership. Changing only `readonly` can require a permission update even when the file contents are unchanged.

## Path identity and ownership

Ownership belongs to the installation. The absolute source path records where a file came from. If a different mapping supplies the same destination with identical contents and mode, update the source path without copying the file again.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination path with its original spelling |
| `key` | Normalized absolute destination path used for in-memory lookup |
| `source` | Absolute source path |

Use an ordinary `map[PathKey]*Node`. Compute `key := pathKey(path)` explicitly when ingesting either a desired path or a manifest entry. Normalize separators and dot components lexically. Preserve case on case-sensitive destination filesystems and fold it on case-insensitive ones. Avoid resolving links into their referents. Relative paths are confined to configuration and source traversal.

For example, `/Users/frederic/.config/Git/config` retains that spelling in `path`. On a case-insensitive volume its key is `/users/frederic/.config/git/config`. Two desired files with the same key are a configuration error. Report both sources before either can overwrite the other in the dictionary.

## JSON manifest

Each run reads the entire inventory and builds a fresh snapshot, so a single JSON file fits the access pattern without requiring SQLite. The manifest records ownership only. The caller supplies the tags on each run.

The manifest at `<home>/.local/state/dotsync/manifest.json` lists the files dotsync owns in the selected home. Store one entry per owned file. Rebuild keys from absolute paths on load. Directories may contain unrelated files and are never owned as a unit.

```json
{
  "version": 1,
  "files": [
    {
      "path": "/home/user/.gitconfig",
      "source": "/home/user/dotfiles/shared/git/.gitconfig",
      "digest": "sha256:...",
      "mode": 420
    }
  ]
}
```

The digest is abbreviated here. Mode 420 represents Unix permissions 0644. A missing manifest starts an empty installation. Reject unreadable, malformed or unsupported snapshots and duplicate normalized keys before execution.

The digest and mode describe the last successful installation. They let us detect local edits even after the source disappears. Compare file state separately from provenance.

## File decisions

For an existing owned file, compare the actual digest and mode with the manifest first. A difference in either is a conflict, even if the file already matches the desired state or is due for deletion. Report which attributes changed, including expected and actual modes for a permission change.

If the file matches the manifest and is still desired, use `KEEP` only when both digest and mode also match the desired state. Otherwise use `REPLACE`, including when only the desired mode changed. A source path change alone updates provenance on `KEEP`.

Both `COPY` and `REPLACE` apply the desired permissions as part of the operation. The plan has no separate `CHMOD` action. Record success only after the desired contents and mode are in place.

## Conflict modes

An existing regular file at a desired destination with no manifest entry is a conflict, even when its contents and mode match exactly. The same rule applies when a first install copied the file but stopped before publishing the manifest.

Resolve each file conflict independently. All three modes proceed with safe operations.

| Mode | When a file conflicts |
| --- | --- |
| Interactive (default) | Ask whether to perform the proposed action or skip this file. Show the path and action, including when the only change is taking ownership. |
| `--lazy` | Skip the file without prompting. Leave the file untouched and omit it from the new manifest. |
| `--force` | Perform the proposed action without prompting. Replace a differing file, adopt an identical unmanaged file without rewriting it, or delete an obsolete owned file even if locally edited. |

**Skipping releases ownership.** Whether skipped interactively or with `--lazy`, the file stays on disk and has no entry in the new snapshot. If the path is still desired on the next run, the existing file conflicts as unmanaged, even if identical. If the path is no longer desired, dotsync leaves it alone. This also applies to a declined deletion.

Once adopted, a file is subject to normal cleanup. Configuration errors such as duplicate destinations stop the run in every mode. No mode permits recursive deletion of a destination directory.

## Reconciliation

1. **Discover** all files in active mappings in memory. Fail on an unreadable or missing active source before inferring any deletions.
2. **Merge** manifest entries into the same tree by key. Each node now holds an optional desired entry and an optional expected entry. Leave the snapshot unchanged.
3. **Inspect** only the destinations in the combined tree. Record actual state, distinguishing a missing file from an inspection error.
4. **Resolve** conflicts against the selected policy. A separate pass lets the user review the whole plan before any writes.
5. **Execute** the resolved operations. Build a fresh snapshot in memory from successfully reconciled desired files. Include verified unchanged owned files, approved adoptions and provenance updates even when no copy was needed. Omit skipped and deleted paths.
6. **Persist** the resulting snapshot once if changed. Sort entries by path, write a temporary file beside the manifest and atomically rename it into place. A dry run stops before execution. Atomic replacement protects the snapshot itself. A crash can still leave installed files ahead of the snapshot.

| Expected from manifest | Desired from config | Intent before inspection |
| --- | --- | --- |
| Absent | Present | Create |
| Present | Present | Maintain or update |
| Present | Absent | Delete |

A path absent from both trees never enters the plan. A move to a new destination creates two nodes. The old file still has to pass the deletion check.

See the [acceptance scenarios](acceptance.md) for the default and forced outcomes.

## Migration from Stow

Read `~/dotfiles/AGENTS.md` before working in the dotfiles repository. The first compatibility test is whether the new mappings produce exactly the destinations Stow manages today. For example, `shared/git/.gitconfig` must still land at `~/.gitconfig`. Compare against the target tree in `~/dotfiles/docs/target-tree.md` and account for Stow ignore rules in `~/dotfiles/shared/.stowrc`, folded directory links and source links such as the shared Claude skills.

Map existing Stow directories individually, verify destination parity, then unstow using the original layout before the first copy. Rehearse this in a disposable home. Verify that installed files are independent copies and that editing them leaves the checkout unchanged. Keep Stow-specific conversion out of routine reconciliation.

## Open decisions

- How should we distribute the compiled binaries?
- How should interactive mode handle a conflict when no terminal is available? What exit status should skipped conflicts produce?
- How should we detect destination case behavior, handle Unicode comparisons and apply case-only renames?
- How should migration handle source links and existing destination links, including linked parent directories?
- If an operation fails partway through execution, should the run publish a partial snapshot or leave the previous manifest in place?
- How should we recover if a run stops between a filesystem change and the snapshot replacement?
