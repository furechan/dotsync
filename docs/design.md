# Copy-only dotfile installer

Design sketch for a Python installer. GNU Stow remains in use while we work through the migration and test cases.

The installer copies files from the checkout into independent working files. A machine-local SQLite manifest records what it installed. Each run compares the complete desired tree with that manifest before inspecting any destinations. This makes a removed file, a disabled package and a changed target variations of the same operation.

## One mapping per package

The sketch uses TOML. Each section maps the contents of one source directory into one target directory. An omitted flag means the package is always active. A supplied flag enables the corresponding package alongside the unconditional ones.

```toml
[shared]
src = "shared"
target = "."

[mac]
src = "mac"
target = "."
flag = "mac"

[orb]
src = "orb"
target = "."
flag = "orb"

[ec2]
src = "ec2"
target = "."
flag = "ec2"
```

Resolve relative sources against the config directory and relative targets against the installation root (default `$HOME`). For example, with the mac flag active, ingest shared and mac into one tree. A later dedicated git package would use the same mapping rules.

**This example assumes flattened source trees.** Applying it directly to today's checkout would put the intermediate Stow package names into the destination paths. See [Migration from Stow](#migration-from-stow).

## Path identity and ownership

Ownership belongs to the installation. A package name tells us where a file came from. Moving a file between packages while keeping its destination only changes provenance if the contents and mode stay the same.

| Field | Meaning |
| --- | --- |
| `path` | Absolute destination path with its original spelling |
| `key` | Normalized absolute destination path used for dictionary lookup and as the SQLite primary key |
| `source` | Absolute source path |

Use an ordinary `dict[PathKey, Node]`. Compute `key = path_key(path)` explicitly when ingesting a destination. Normalize separators and dot components lexically. Preserve case on case-sensitive destination filesystems and fold it on case-insensitive ones. Avoid resolving links into their referents. Relative paths are confined to configuration and source traversal.

For example, `/Users/frederic/.config/Git/config` retains that spelling in `path`. On a case-insensitive volume its key is `/users/frederic/.config/git/config`. Two desired files with the same key are a configuration error. Report both sources before either can overwrite the other in the dictionary.

Proposed manifest schema, with one row per installed file and no ownership of whole directories.

```sql
CREATE TABLE manifest (
    key     TEXT PRIMARY KEY NOT NULL,
    path    TEXT NOT NULL,
    package TEXT NOT NULL,
    source  TEXT NOT NULL,
    digest  TEXT NOT NULL,
    mode    INTEGER NOT NULL
);
```

The digest and mode describe the last successful installation. They let us detect local edits even after the source disappears. Compare file state separately from provenance.

## Reconciliation

1. **Discover** all active packages in memory. Fail on an unreadable or missing configured source before inferring any deletions.
2. **Merge** manifest rows into the same tree by key. Each node now holds an optional desired entry and an optional expected entry. Leave SQLite unchanged.
3. **Inspect** only the destinations in the combined tree. Record actual state, distinguishing a missing file from an inspection error.
4. **Resolve** conflicts against the selected policy. A separate pass lets the user review the whole plan before any writes.
5. **Execute** the resolved operations. Record successful changes in SQLite, including provenance changes that required no copy. Keep the previous state for skipped or failed operations.

| Expected from SQLite | Desired from config | Intent before inspection |
| --- | --- | --- |
| Absent | Present | Create |
| Present | Present | Maintain or update |
| Present | Absent | Delete |

A path absent from both trees never enters the plan. A move to a new destination creates two nodes. The old file still has to pass the deletion check.

## Acceptance scenarios

Proposed tests for regular files. Use a temporary checkout, installation root and database. Run the merge and decision tests separately with in-memory fixtures.

| Scenario | Default outcome | Forced outcome |
| --- | --- | --- |
| First install into an empty target | Copy and record | Same |
| Repeat with unchanged files | No writes | Same |
| Unowned file at a desired path, different contents | Conflict | Replace and record |
| Source changed, installed file matches last install | Replace and record | Same |
| Owned file missing, still desired | Restore | Same |
| Owned file locally edited, desired version differs from disk | Conflict | Replace and record |
| Source removed, installed file unchanged | Delete and forget | Same |
| Source removed, installed file locally edited | Conflict | Delete and forget |
| Source and installed file both gone | Forget | Same |
| Unrelated file next to a stale owned file | Leave unrelated file alone | Same |

Also test switching mac to orb with a shared destination, moving ownership to a dedicated git package, rejecting duplicate destinations, and matching differently cased names under both filesystem policies. Verify that a failed copy never records the desired version as installed.

Force applies only to targeted file conflicts. Never recursively delete a destination directory. A dry run should leave both the filesystem and manifest unchanged.

## Migration from Stow

The first compatibility test is whether the new mappings produce exactly the destinations Stow manages today. For example, `shared/git/.gitconfig` must still land at `~/.gitconfig`. Compare against the [target tree](target-tree.md) and account for [Stow ignore rules](../shared/.stowrc), folded directory links and source links such as the shared Claude skills.

A candidate transition is to stage flattened trees separately, verify destination parity, then unstow using the original layout before the first copy. Rehearse this in a disposable home. Verify that installed files are independent copies and that editing them leaves the checkout unchanged. Keep Stow-specific conversion out of routine reconciliation.

## Open decisions

- Should an identical unmanaged file be adopted, left unmanaged or reported as a conflict?
- Should default mode abort the whole plan on conflict or apply safe operations and skip conflicts? Interactive mode could offer a choice per conflict.
- How should flags persist across runs? Omitting a previously active flag makes its files deletion candidates.
- How should we detect destination case behavior, handle Unicode comparisons and apply case-only renames?
- How should migration handle source links and existing destination links, including linked parent directories?
- How should we recover if a run stops between a filesystem change and its SQLite update?
