# dotsync design

dotsync deploys independent copies of regular files from a checkout to one machine. Changes never flow back into the checkout. The proposed Go CLI uses only the standard library. A machine-local JSON snapshot records the last installed state of each owned file.

## One mapping per package

Each top-level key in `dotsync.json` names one recursive directory mapping.

```json
{
  "shared": {"src": "shared", "target": "."},
  "mac":    {"src": "mac",    "target": ".", "tags": ["mac"]},
  "orb":    {"src": "orb",    "target": ".", "tags": ["orb"]},
  "ec2":    {"src": "ec2",    "target": ".", "tags": ["ec2"]}
}
```

Resolve relative sources against the config directory and relative targets against the installation root (default `$HOME`). Each file keeps its path beneath the source directory. The package name adds no directory component.

Packages without tags are always active. A tagged package is active when any of its tags matches a comma-separated value supplied to `--tags`. For example, a package tagged `["orb", "ec2"]` applies on either host.

| Proposed invocation | Selected packages in the example |
| --- | --- |
| `dotsync --dry-run` | shared |
| `dotsync --tags mac --dry-run` | shared, mac |
| `dotsync --tags orb,dev` | shared, orb |

**Selection describes the entire installation.** Omitting a previously supplied tag can schedule removal of files. The CLI safeguard for this is still open.

This example assumes flattened source trees. Applying it directly to the current dotfiles checkout would put intermediate Stow package names into destination paths. See [Migration from Stow](#migration-from-stow).

## Path identity and ownership

Ownership belongs to the installation. A package name tells us where a file came from. Moving a file between packages while keeping its destination only changes provenance if the contents and mode stay the same.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination path with its original spelling |
| `key` | Normalized absolute destination path used for in-memory lookup |
| `source` | Absolute source path |

Use an ordinary `map[PathKey]*Node`. Compute `key := pathKey(path)` explicitly when ingesting either a desired path or a manifest entry. Normalize separators and dot components lexically. Preserve case on case-sensitive destination filesystems and fold it on case-insensitive ones. Avoid resolving links into their referents. Relative paths are confined to configuration and source traversal.

For example, `/Users/frederic/.config/Git/config` retains that spelling in `path`. On a case-insensitive volume its key is `/users/frederic/.config/git/config`. Two desired files with the same key are a configuration error. Report both sources before either can overwrite the other in the dictionary.

## JSON manifest

Proposed location is `~/.local/state/dotsync/manifest.json`. Store one entry per owned file. Rebuild keys from absolute paths on load. Directories may contain unrelated files and are never owned as a unit.

```json
{
  "version": 1,
  "files": [
    {
      "path": "/home/user/.gitconfig",
      "source": "/home/user/dotfiles/shared/.gitconfig",
      "package": "shared",
      "digest": "sha256:...",
      "mode": 420
    }
  ]
}
```

The digest is abbreviated here. Mode 420 represents Unix permissions 0644. A missing manifest starts an empty installation. Reject unreadable, malformed or unsupported snapshots and duplicate normalized keys before execution.

The digest and mode describe the last successful installation. They let us detect local edits even after the source disappears. Compare file state separately from provenance.

## Reconciliation

1. **Discover** all active packages in memory. Fail on an unreadable or missing configured source before inferring any deletions.
2. **Merge** manifest entries into the same tree by key. Each node now holds an optional desired entry and an optional expected entry. Leave the snapshot unchanged.
3. **Inspect** only the destinations in the combined tree. Record actual state, distinguishing a missing file from an inspection error.
4. **Resolve** conflicts against the selected policy. A separate pass lets the user review the whole plan before any writes.
5. **Execute** the resolved operations. Accumulate successful changes in memory, including provenance changes that required no copy. Keep the previous state for skipped or failed operations.
6. **Persist** the resulting snapshot once if changed. Sort entries by path, write a temporary file beside the manifest and atomically rename it into place. A dry run stops before execution. Atomic replacement protects the snapshot itself. A crash can still leave installed files ahead of the snapshot.

| Expected from manifest | Desired from config | Intent before inspection |
| --- | --- | --- |
| Absent | Present | Create |
| Present | Present | Maintain or update |
| Present | Absent | Delete |

A path absent from both trees never enters the plan. A move to a new destination creates two nodes. The old file still has to pass the deletion check.

See the [acceptance scenarios](acceptance.md) for the default and forced outcomes.

## Migration from Stow

The first compatibility test is whether the new mappings produce exactly the destinations Stow manages today. For example, `shared/git/.gitconfig` must still land at `~/.gitconfig`. Compare against the target tree in `~/dotfiles/docs/target-tree.md` and account for Stow ignore rules in `~/dotfiles/shared/.stowrc`, folded directory links and source links such as the shared Claude skills.

A candidate transition is to stage flattened trees separately, verify destination parity, then unstow using the original layout before the first copy. Rehearse this in a disposable home. Verify that installed files are independent copies and that editing them leaves the checkout unchanged. Keep Stow-specific conversion out of routine reconciliation.

## Open decisions

- Should an identical unmanaged file be adopted, left unmanaged or reported as a conflict?
- Should default mode abort the whole plan on conflict or apply safe operations and skip conflicts? Interactive mode could offer a choice per conflict.
- Should a change in active tags require explicit acknowledgement before deleting files?
- How should we detect destination case behavior, handle Unicode comparisons and apply case-only renames?
- How should migration handle source links and existing destination links, including linked parent directories?
- How should we recover if a run stops between a filesystem change and the snapshot replacement?
