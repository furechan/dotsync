---
layout: default
title: Design · dotsync
---

# Design

dotsync builds one plan per home. It merges three views of each destination by absolute path.

| View | Source | Question |
| --- | --- | --- |
| Desired | Active mappings | What should exist? |
| Owned | SQLite ledger | What did dotsync last install? |
| Actual | Filesystem | What exists now? |

The ledger lets dotsync distinguish a source change from a local edit. A preview builds the same plan as a sync and stops before prompts or writes.

`status` loads the ledger and inspects managed destinations without discovery or write-access checks. `diff` reads the last deployed contents for changed files and verifies the stored digest. Legacy rows without a snapshot can use a matching source until the next install. `install --diff` uses the full preview plan. All three reports take a shared home lock and skip execution.

`uninstall` skips discovery and starts with an empty desired tree. Ledger loading, planning, conflict resolution and execution follow the same path as an install. An install with no active mappings still fails before cleanup.

## Reconciliation

1. **Discover** regular files in active mappings. Include mapping destinations and required parents. Skip symlinks. Reject duplicate file destinations and unreadable sources before planning deletions.
2. **Merge** ownership records, including paths absent from the new configuration. Moving a file creates two decisions, one for each path.
3. **Inspect** parents before children without following symlinks. Distinguish missing paths from inspection failures.
4. **Resolve** all [file conflicts](cli.md#conflict-modes) before writing. Recheck directory cleanup permissions after the user decides which children to keep.
5. **Execute** each operation and commit its ownership change before starting the next. Clean up obsolete directories deepest first.

The [reconciliation matrix](behavior.md#reconciliation-matrix) lists the resulting actions. The [decision function](https://github.com/furechan/dotsync/blob/main/cmd/dotsync/decision.go) handles individual paths.

## Path identity

The ledger preserves original path spelling. In memory, dotsync cleans path components and computes a lookup key without resolving symlinks. Two desired files with the same key invalidate the plan.

Case detection runs once on the selected home. Mixed case policies across subdirectories can produce incorrect matches. Use `--ignore-case=true` or `--ignore-case=false` to override detection.

| Platform | Detection | Fallback |
| --- | --- | --- |
| macOS | `_PC_CASE_SENSITIVE` | Case-insensitive |
| Linux | `FS_CASEFOLD_FL` | Case-sensitive |

Keys use Unicode NFC on macOS and on case-insensitive Linux homes. Case folding uses Go lowercasing. Case-sensitive Linux keys preserve the original bytes.

## Ownership ledger

The [SQLite schema](https://github.com/furechan/dotsync/blob/main/cmd/dotsync/ledger.sql) extends the [original schema](https://github.com/furechan/dotsync/blob/main/cmd/dotsync/ledger_v1.sql) and records current ownership under `<home>/.local/state/dotsync/`. Each file row contains its destination, source, digest, mode and last deployed bytes. The private directory uses mode `0700` and the database uses `0600`. The data is unencrypted. Directories have only a path. Existing directories and ledger infrastructure stay unmanaged.

An advisory lock on the home covers planning through execution. Writers take an exclusive lock. Previews take a shared lock and refuse databases with journal or WAL sidecars. A normal sync allows SQLite recovery. A missing database means no ownership. An unreadable or unsupported database stops planning.

The installation row stores the canonical checkout directory, sorted effective tags and a timestamp. A new install reserves the binding before applying changes so an interrupted deployment with owned files stays bound. Uninstall clears it once all records have been removed or released.

[Schema 3](https://github.com/furechan/dotsync/blob/main/cmd/dotsync/ledger_v3.sql) stores one pending override per destination separately from ownership so even an unmanaged path can be approved. The row records the destination path and a fingerprint of its ledger entry and current local state. Only install computes the desired state and decides whether to apply the override. SQLite triggers consume the override in the same statement that writes or deletes the ownership record.

**Schema migration.** A writer upgrades schema 1 or 2 to 3 transactionally. Earlier binaries cannot open the upgraded ledger. Old rows initially have no content snapshot. The next install backfills verified unchanged files. For a new or replaced file the same verified bytes supply staging and the ledger. The snapshot and file metadata are committed in one statement. Dotsync buffers one source file at a time for publication.

**Version compatibility.** v0.1.0 uses `state.db`. Version 0.2.0 reads that file in place during previews and renames it to `ledger.db` when opening the writer. It stops if both exist. Avoid running v0.1.0 on a migrated home because it cannot see the renamed ledger.

## Parent directory checks

For `a/b/file`, dotsync checks `a`, then `a/b`, then the file. Siblings share parent checks. Execution guards against a parent becoming a symlink after inspection.

Traversal requires search permission. Creation, replacement and deletion also require write permission on the immediate parent. Checking whether a directory is empty requires listing access. A read-only parent can still allow `KEEP`.

## Private staging

dotsync writes one file at a time to `<home>/.local/state/dotsync/tmp/pending`. The staging directory must belong to the current user and have mode `0700`. Staging and destination must share a filesystem.

Before publishing a copy, dotsync verifies its digest, sets permissions and flushes the file. It renames the staged file over an approved replacement. For a vacant path, it creates a hard link to the staged file and removes the staging name. This prevents overwriting a file that appeared after inspection. The installed copy remains independent of the source.

## Writing back to a source

`adopt` uses the source recorded in the ownership row. It opens the parent directories without following links, stages the new contents beside the existing source with its current mode, and rechecks both files. An atomic exchange requires the source to still exist. Filesystems without exchange support fail the operation. The old file is then removed from the temporary name. No Git or ledger update is performed.

## Interruption and recovery

Each completed operation survives a later failure. A type conversion commits removal before creation, so an interruption can leave the path missing. The next write run clears a leftover regular file at `tmp/pending`. A preview leaves it untouched.

The filesystem change and SQLite commit are separate. A crash between them can leave an unrecorded file. A retry fast-forwards the ledger if the regular file matches both desired contents and permissions. A replacement overwrites the previous snapshot and a deletion removes its record. There is no version history or automatic rollback.
