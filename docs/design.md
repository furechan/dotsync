# dotsync design

dotsync deploys independent copies of regular files from a checkout to one machine. Changes never flow back into the checkout. The proposed Go CLI updates a machine-local ownership inventory after each operation.

See the [README](../README.md) for a disposable installation example.

## CLI

```text
dotsync [options] <config>
```

| Option | Behavior |
| --- | --- |
| `--ignore-case=BOOL` | Override automatic case detection for the selected home. |
| `--home DIR` | Use DIR for relative destinations and the ownership manifest. Defaults to `$HOME`. |
| `-t, --tags LIST` | Enable comma-separated extras. Repeated flags combine their tags. |
| `-i, --interactive` | Ask about each conflict (default). |
| `-l, --lazy` | Skip conflicts and release ownership of skipped files. |
| `-f, --force` | Approve all proposed file actions, including deletions. |
| `-n, --dry-run` | Preview the plan without prompting or writing. |
| `--json` | Write machine-readable output to stdout and diagnostics to stderr. |
| `-v, --verbose` | Include unchanged files in human-readable output. |
| `-q, --quiet` | Suppress normal output while preserving errors. |
| `-h, --help` | Show help. |
| `--version` | Show the version. |

The three conflict modes are mutually exclusive. Interactive input is read from stdin. Missing input at a prompt cancels execution. Exit status 2 signals skipped files or conflicts in a dry run. Errors return 1. For a complete machine-readable plan, including conflicts and proposed actions, use `--dry-run --json`. For example, preview a staged installation with the following command.

```sh
dotsync --home /tmp/test-home --dry-run --json --tags mac dotsync.json
```

This reads ownership from `/tmp/test-home/.local/state/dotsync/`. The checkout and configuration file stay in place. Relative sources still resolve from the configuration directory.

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

Each active mapping requires its destination directory, even when the source is empty. Create missing parents, share directory entries across mappings and leave existing unmanaged directories unowned. The home itself is implicit. Only explicit mapping destinations and parents of desired paths are required. Obsolete owned files remain subject to normal cleanup.

## Source symlinks

Walk real directories and include only regular files. Ignore source symlinks, including broken links and links to directories. Never copy a link, read its target through the link or descend into a linked directory.

If a regular file becomes a symlink and no other mapping supplies its destination, the old owned copy becomes a cleanup candidate. The usual digest and mode checks still protect local edits.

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

Query the open home directory once, without writing a probe. On macOS use `_PC_CASE_SENSITIVE` and assume case-insensitive lookup if unavailable. On Linux use the directory’s `FS_CASEFOLD_FL` flag where supported and otherwise assume case-sensitive lookup. Normalize lookup keys to Unicode NFC on macOS and when folding case on Linux. Case-insensitive comparison uses Go lowercasing. Ordinary Linux paths retain their original bytes.

For example, `/Users/frederic/.config/Git/config` retains that spelling in `path`. On a case-insensitive volume its key is `/users/frederic/.config/git/config`. Two desired files with the same key are a configuration error. Report both sources before either can overwrite the other in the dictionary.

## Ownership inventory

The manifest lists the objects dotsync currently owns. Store it under `<home>/.local/state/dotsync/`. The planner and writer use `state.db` with the [version 1 schema](../cmd/dotsync/inventory.sql). The writer commits each change separately. Inventory infrastructure is unmanaged. An exclusive advisory lock on the selected home covers planning through execution. Dry runs use a shared lock and read closed databases without creating sidecars. A missing inventory starts an empty installation. Reject unreadable or unsupported state and duplicate normalized keys before execution.

| Object | Recorded fields | Ownership rule |
| --- | --- | --- |
| Regular file | Absolute path, absolute source, digest, mode | Record after successful deployment or explicit adoption |
| Directory | Absolute path | Record only when dotsync creates the directory for deployment |

Directory identity uses only path and type. Ignore inode and permission changes when comparing directories. Create missing parents one level at a time and commit each creation before proceeding. Existing unmanaged directories stay unmanaged. Owning a directory grants no rights over its contents. After file operations, consider obsolete owned directories deepest first. Remove only empty directories, never the home itself. When unrelated or skipped children will remain, release ownership in SQLite without attempting removal. After conflict resolution, recheck parent write and search permissions for any newly empty directories before execution. If an unexpected child prevents removal at execution time, preserve the directory and release ownership. Never follow a replacement symlink during cleanup.

## Private staging

The exclusive home lock and sequential writes allow one reserved staging file, `<home>/.local/state/dotsync/tmp/pending`. Open the staging directory without following links and require current-user ownership and mode `0700`. At the start of execution, remove only a leftover regular file at that exact path. Refuse a symlink or other unexpected object. Leave unrelated files untouched.

Check that the staging and destination directories share a device before staging or removing an owned directory for conversion to a file. Verify the copied digest, set permissions and flush the file before publication. Rename over an approved replacement or hard-link the staged inode into a vacant destination and unlink the staging name. A hard link avoids overwriting a file created since inspection. The staged inode is independent of the source.

## Interruption and recovery

Commit each ownership change before starting the next operation. A clean stop between operations leaves the inventory current. On restart, build a new plan from the committed records and actual filesystem. An execution error preserves earlier commits. A conversion has two steps, so removal may already have committed if creation fails. An explicit skip is a completed decision that releases ownership.

A filesystem change and its database commit can fail independently. If recording a successful change fails, stop and report the affected path. A crash in this interval can leave an unrecorded change. Never infer ownership from matching bytes alone.

The inventory answers what dotsync owns now. Undo would also require a record of prior states and recoverable copies of overwritten or deleted contents. A digest alone cannot restore a file.

## File decisions

For an existing owned file, compare the actual digest and mode with the manifest first. A difference in either is a conflict, even if the file already matches the desired state or is due for deletion. Report which attributes changed, including expected and actual modes for a permission change.

If the file matches the manifest and is still desired, use `KEEP` only when both digest and mode also match the desired state. Otherwise use `REPLACE`, including when only the desired mode changed. A source path change alone updates provenance on `KEEP`.

Both `COPY` and `REPLACE` apply the desired permissions as part of the operation. The plan has no separate `CHMOD` action. Record success only after the desired contents and mode are in place.

## Parent directory checks

Add one plan entry per distinct parent directory below the selected home, including parents needed only to inspect obsolete inventory paths. The home itself is the starting point and has no entry. For `a/b/ccc.txt`, inspect `a`, then `a/b`, then the file. Siblings share the same parent entries. Existing unmanaged directories participate in these checks without becoming owned.

Inspect each component without following symlinks. A symlink in any parent position is a hard error in every mode, including `--force`. Stop before inspecting descendants or executing the plan. Report the blocking path so the caller can resolve it. During execution, guard against parents replaced by symlinks since inspection. Create missing parents only for desired paths.

Check effective search permission on existing parents before inspecting their children. Require write and search permission on the immediate parent for creation, replacement, conversion and deletion. An existing directory can satisfy a `KEEP` without being writable. Listing permission is needed when checking whether an owned directory can be removed.

Treat insufficient directory access as a blocking conflict. Preview identifies the path and required access. All execution modes stop before deploying files. Never change existing directory permissions to bypass a conflict. Access can still change between planning and execution.

## Destination symlinks

When a desired regular file’s destination is itself a symlink, report a conflict even if the link is broken or points to the source. Inspect the link itself without following it. Interactive mode asks whether to replace the link with an independent regular file. `--lazy` skips it and releases any ownership. With approval or `--force`, replace only the link, apply the desired mode and record the installed file. Never modify the referent.

## Conflict modes

An existing regular file at a desired destination with no manifest entry is a conflict, even when its contents and mode match exactly. The same rule applies when a first install copied the file but stopped before recording ownership.

Resolve each file conflict independently. All three modes proceed with safe operations.

| Mode | When a file conflicts |
| --- | --- |
| Interactive (default) | Ask whether to perform the proposed action or skip this file. Show the path and action, including when the only change is taking ownership. |
| `--lazy` | Skip the file without prompting. Leave the file untouched and remove any ownership entry. |
| `--force` | Perform the proposed action without prompting. Replace a differing file, adopt an identical unmanaged file without rewriting it, or delete an obsolete owned file even if locally edited. |

**Skipping releases ownership.** Whether skipped interactively or with `--lazy`, the file stays on disk and has no ownership entry. If the path is still desired on the next run, the existing file conflicts as unmanaged, even if identical. If the path is no longer desired, dotsync leaves it alone. This also applies to a declined deletion.

Once adopted, a file is subject to normal cleanup. Configuration errors such as duplicate destinations stop the run in every mode. No mode permits recursive deletion of a destination directory.

## Reconciliation

1. **Discover** regular files in active mappings in memory. Fail on an unreadable or missing active source before inferring any deletions.
2. **Merge** manifest entries into the same tree by key. Each node now holds an optional desired entry and an optional expected entry. Planning leaves the inventory unchanged.
3. **Inspect** the combined tree in parent-first order, including intermediate directories. Record actual state, distinguishing a missing file from an inspection error.
4. **Resolve** conflicts against the selected policy. A separate pass lets the user review the whole plan before any writes.
5. **Execute and commit** one operation at a time. Insert or update ownership after creation, adoption, replacement or a change of provenance. Remove the record on deletion, confirmed absence of an obsolete object or explicit skip. An unchanged `KEEP` needs no write. A dry run stops before this step.

Use the [reconciliation matrix](acceptance.md#reconciliation-matrix) to decide each action from the desired type, ownership record and actual object. A type conversion requires a matching owned object for automatic replacement. Remove the old object and commit its removal before creating and recording the new one. Process a file-to-directory conversion before installing children and a directory-to-file conversion after removing obsolete children.

Only desired paths, inventory paths and their parents enter the plan. A move to a new destination creates two nodes. The old file still has to pass the deletion check.

See the [acceptance scenarios](acceptance.md) for the default and forced outcomes.

## Cross-compilation and distribution

Build all three standalone binaries from the same revision in one local build step. Set `CGO_ENABLED=0` and select each target with `GOOS` and `GOARCH`. The proposed output names use Go’s platform identifiers.

| GOOS | GOARCH | Artifact |
| --- | --- | --- |
| darwin | arm64 | `dist/dotsync-darwin-arm64` |
| linux | arm64 | `dist/dotsync-linux-arm64` |
| linux | amd64 | `dist/dotsync-linux-amd64` |

Run `make dist` to build all targets with the CGO-free `modernc.org/sqlite` driver. Keep build output in the ignored `dist/` directory. Distribution options include GitHub Releases or shipping the binaries outside mapped trees in the dotfiles checkout.

The proposed dotfiles launcher selects the binary by operating system and architecture, forwards the caller’s arguments and preserves the exit status. An unsupported platform or missing binary should produce a clear error before synchronization starts.

## Migration from Stow

Read `~/dotfiles/AGENTS.md` before working in the dotfiles repository. Compare planned regular-file destinations with those managed by Stow. For example, `shared/git/.config/git/config` must land at `~/.config/git/config`. Compare against the target tree in `~/dotfiles/docs/target-tree.md` and account for Stow ignore rules in `~/dotfiles/shared/.stowrc`, and folded directory links. List skipped source symlinks such as the shared Claude skills separately when reviewing migration gaps.

To include the shared skills without following symlinks, map `shared/agents/.agents/skills` directly to `.claude/skills` as well. This produces independent copies of every shared skill, including any future additions. Use individual skill mappings if Claude should receive only a subset.

Map existing Stow directories individually, verify destination parity, then unstow using the original layout before the first copy. Rehearse this in a disposable home. Verify that installed files are independent copies and that editing them leaves the checkout unchanged. Keep Stow-specific conversion out of routine reconciliation.

## Open decisions

- Where in dotfiles should the binaries and launcher live?
- How should we handle mixed filesystem policies below the home, filesystem-specific Unicode case mappings and spelling-only renames?
- Should more type conflicts be overridable? The current CLI allows removing an obsolete leaf symlink with approval. Directory type conflicts and special files block execution.
- Should we persist a pending operation before changing the filesystem to help diagnose interrupted writes?
- Should we support undo, and if so, how should we protect and expire backups of sensitive dotfiles?
