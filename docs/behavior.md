---
layout: default
title: Behavior · dotsync
---

# Behavior

Run `dotsync install --dry-run --verbose` to see every decision, including unchanged paths. Add the same tags and `--home` you plan to use for the sync.

## Choosing a report

The [read-only reports](cli.md#read-only-reports) compare different states.

| Change since sync | `status` | `diff` | `install --diff` with the same mappings |
| --- | --- | --- | --- |
| Only the source changed | Clean | Clean | Incoming edits |
| Only the installed file changed | Modified | Local edits | Proposed replacement with conflict |
| Both files changed differently | Modified | Local edits against the snapshot | Current files compared with conflict |
| An installed file disappeared | Missing | Deleted lines from the snapshot | Copy from the source |
| A source file disappeared | Clean | Clean | Delete the managed copy |

## Reconciliation matrix

dotsync compares each destination with the requested installation and its last ownership record. For files, a match requires **both contents and permissions**.

| What changed? | Proposed action |
| --- | --- |
| A requested file is missing | `COPY` the file, even if you deleted it locally |
| The installed file and source still match the record | `KEEP` the file |
| A regular file matches the desired contents and mode but has a different or missing record | `FAST-FORWARD` the ledger without rewriting the file |
| Only the source path changed | `KEEP` the file and update its recorded source |
| Only the source contents or requested permissions changed | `REPLACE` the file |
| A file is no longer requested and still matches its record | `DELETE` the file |
| A previously owned path is gone and no longer requested | `FORGET` the record |
| A required directory is missing | `CREATE` it and record ownership |
| A required directory already exists | `KEEP` its current ownership |
| An obsolete owned directory is empty | `DELETE` it |
| An obsolete owned directory still contains files | `RELEASE` ownership and leave it in place |

## Fast-forward and conflicts

When the destination already matches the desired contents and mode, install can record it automatically, even if the ledger has an older version or no record. **An unmanaged file that fast-forwards becomes eligible for deletion during cleanup and uninstall.**

A mode mismatch prevents fast-forwarding. Unmanaged files that differ and local changes that disagree with the desired file still trigger conflicts. The preview shows `CONFLICT` and the proposed action.

| If you approve | What happens |
| --- | --- |
| `REPLACE` | Install the requested copy over the existing file or symlink. |
| `DELETE` | Remove an obsolete file or link at a previously owned path. |

Declining or using `--lazy` leaves the file untouched. If the configuration still requests the file, dotsync keeps its prior ownership and snapshot. For example, if you deployed A, edited the installed copy to B and changed the source to C, skipping the update keeps A in the ledger. `dotsync diff` shows A to B and `dotsync install --diff` previews B to C.

A skipped unmanaged file stays unmanaged. Skipping deletion of an obsolete file releases ownership, including during uninstall. A dry run never changes ownership.

## Switching checkouts

The first install records the canonical source directory. Future installs and their previews reject a different directory even with `--force`. [Uninstall](cli.md#uninstall) before changing checkouts. Changes to the tags or mappings within that directory are allowed.

## Dropping a tag

Suppose your config omits `tags_file`. You installed with `--tags mac,sops` and now run with only `--tags mac`. If no other mapping supplies the SOPS file, dotsync deletes the unchanged copy. A local edit triggers a conflict. **`--force` approves that deletion.**

Removing a source file, changing its destination or replacing it with a source symlink has the same effect on the old path. A missing source directory stops the run. An empty source directory is valid and can trigger cleanup.

## Uninstalling managed files

[`dotsync uninstall`](cli.md#uninstall) treats every owned path in the selected home as obsolete. The ledger determines what dotsync can remove, even if the original checkout is gone.

For example, suppose you edited a managed `~/.config/tool/settings` and created an unrelated `~/.config/tool/notes`. With `--lazy`, dotsync keeps both files, releases ownership of `settings` and leaves the directory in place. The command exits with status `2` because it skipped an edited file. A later uninstall, even with `--force`, leaves that released file alone.

## Permission changes

Suppose dotsync installed a file as `0644`. Enabling `readonly` changes the desired mode to `0444`, so dotsync replaces the copy. If you already ran `chmod 0444` locally and the contents match, the file fast-forwards to the new mode.

Read-only copies retain execute bits. A `0755` script becomes `0555`. Source and existing directory permissions stay unchanged.

## Directories and symlinks

dotsync creates missing parents and removes only empty directories it created. Cleanup runs deepest first. A skipped file or unrelated child keeps its directory in place.

`CONVERT` changes an owned file into a directory if the file still matches its record. The reverse requires an owned directory that will be empty after child removals. dotsync never deletes a directory recursively.

A symlink at a requested file path can be replaced with approval. Its target stays untouched. A symlink anywhere in a parent path stops the sync.

## What stops a sync

Even `--force` cannot bypass a linked parent, insufficient directory access, a special file such as a socket, or an unsafe type change. Resolve the blocking path and preview again.

See the [CLI reference](cli.md#conflict-modes) for conflict options and [Design](design.md) for how dotsync checks and applies a plan.
