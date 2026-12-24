---
layout: default
title: CLI reference · dotsync
---

# CLI reference

**Upgrading from v0.3.0?** Convert your JSON mappings to `dotsync.toml` and run the first install from the original checkout. See [Upgrading from v0.3.0](#upgrading-from-v030).

```text
dotsync install [options] [directory]
dotsync status [options]
dotsync diff [options]
dotsync diff --source [options] [directory]
dotsync uninstall [options]
dotsync restore [--mode | --content] [options] path
dotsync adopt [--force] [options] path
dotsync forget [options] path
dotsync override [options] path
dotsync override --list
dotsync override --clear path
```

A bare `dotsync` prints help. `install` and `diff --source` accept a checkout directory and tags. Place options before positional arguments. Both commands default to the current working directory (`.`) and require `dotsync.toml` there. The stored checkout path guards against switching repositories. From another directory, pass the checkout explicitly, for example `dotsync diff --source ~/dotfiles`. There is no parent search or explicit config file argument.

**Each install defines the whole deployment.** Include every tag you want to keep. Omitting a tag can delete previously installed files.

```sh
dotsync install --dry-run ~/dotfiles
dotsync install ~/dotfiles
```

## Options

| Option | Effect |
| --- | --- |
| `--source` | Compare the last deployment with the selected sources. Only valid with `diff`. |
| `-n, --dry-run` | Preview without prompting or writing. |
| `-t, --tags LIST` | Select tags when the config omits `tags_file`. `-t mac -t sops` equals `--tags mac,sops`. |
| `--home DIR` | Use an existing directory for files and ownership records. Defaults to `$HOME`. |
| `--ignore-case=BOOL` | Override case detection for the whole home with `true` or `false`. |
| `--strict` | Stop before writing if the plan contains any conflict (default). |
| `-i, --interactive` | Ask about each file conflict. |
| `-l, --lazy` | Skip conflicts without changing the files. |
| `-f, --force` | Approve resolvable conflicts during install or uninstall, including deletions. With `adopt`, allow overwriting divergent source contents. |
| `--mode`, `--content` | With `restore`, restore just the deployed permissions or just the deployed bytes. Choose one or omit both for a full restore. |
| `--json` | Print the complete plan and any results as JSON. |
| `-v, --verbose` | Include unchanged paths in text output. |
| `-q, --quiet` | Suppress normal output. Prompts and errors remain visible. |
| `--version` | Print the version. |
| `-h, --help` | Show help. |

The four conflict modes are mutually exclusive. `--quiet` is incompatible with `--verbose` and `--json`.

## Read-only reports

```sh
dotsync status
dotsync diff
dotsync diff --source ~/dotfiles
```

**Local changes.** `status` compares managed paths to their recorded hashes, permissions and types. It reports `MODIFIED`, `MISSING`, `TYPE` or `BLOCK`. Unmanaged files are ignored. An absent or empty ledger produces a clean local report.

**Two diffs, one baseline.** Lines beginning with `-` show the deployed snapshot. The command selects which version supplies the `+` lines.

- `dotsync diff` reads the installed files. It works without a checkout.
- `dotsync diff --source [directory]` reads the current configuration and sources without inspecting installed copies. Use the same checkout and tags you intend to install. This report includes additions, exclusions, removals, changed source paths and desired modes after applying `readonly`. Before the first installation, selected files appear as additions.

Source reports label changes `ADDED`, `REMOVED`, `MODIFIED` or `TYPE`. If a legacy record has no snapshot, a content difference gets a summary without a text hunk. Run `dotsync install --dry-run` to reconcile all three states and see conflicts, pending overrides and proposed actions. The former `install --diff` flag has been removed.

To save a unified diff for review, redirect stdout. Path summaries and diagnostics remain visible on stderr.

```sh
dotsync diff > local.patch
dotsync diff --source > incoming.patch
```

Both patches use `a/` and `b/` paths relative to the selected home. They describe changes from the last deployment, so they may no longer apply to a locally edited tree. Use dotsync to deploy so conflict checks run and the ledger stays current.

Mode changes, ownership updates, empty-file creation or deletion, and changes of object type have no text hunks. An empty patch can still accompany exit 2. Use `--json` for the full structured report on stdout.

Missing files use `/dev/null` in diff headers. Binary files, invalid UTF-8, escape bytes and files larger than 2 MiB get summaries. Diff output can contain sensitive contents.

Reports never write or prompt. Omit conflict modes. Use `--quiet` for exit code only, `--verbose` to include unchanged paths or `--json` for all entries. Reports return 0 when clean, 2 for differences or blocked actions and 1 for errors.

## Uninstall

```sh
dotsync uninstall --dry-run
dotsync uninstall
```

This targets **every path in the selected home’s ownership ledger**, across all tags. Use the same `--home DIR` for both commands to target another installation. Passing a directory or `--tags` is an error. The source checkout can be gone.

Dotsync deletes unchanged managed files and removes directories it created only when empty. It preserves unrelated files. By default any edited file stops the entire uninstall before deletion. Declining or using `--lazy` leaves edited files in place and releases ownership. **`--force` approves deletion of local edits.** The same [conflict rules](#conflict-modes), output flags and exit codes apply as for sync.

The dotsync executable and ledger infrastructure remain in place. Uninstall clears the source binding once no owned paths remain. Skipped edits stay on disk and lose ownership. A failed uninstall that leaves owned paths retains the binding.

## Configuration

Use a TOML document with a required `mappings` array. Unknown fields are rejected. JSON remains available as an output format.

```toml
tags_file = "dotsync.tags" # optional

mappings = [
  { src = "shared/*" },
  { src = "mac/aws", tags = ["mac"], readonly = true },
  { src = "optional/sops", dest = ".config/sops", tags = ["sops"] },
]
```

### Local tags

If declared, `tags_file` must be readable. Relative paths start at the configuration directory. Absolute paths work too. Omitting the setting disables file loading even when a file named `dotsync.tags` is present. Keep machine-specific files out of Git.

```text
mac
sops
```

Separate tags with whitespace. Writing `mac sops` on one line selects the same tags as the example above. Spaces, tabs and newlines can be mixed. Duplicate tags are ignored. Empty and whitespace-only files select no extra tags. Unknown tags are errors.

There is no quoting or comment syntax. Remove any `#` comments from older files before upgrading. Commas separate tags only on the command line.

**Use either `tags_file` or `--tags`.** Declaring `tags_file` makes any `--tags` or `-t` argument an error, even with an empty file. Without `tags_file`, repeated CLI tag lists combine. The ledger records the effective selection for diagnostics. Each install computes it afresh. Removing a tag can delete managed files.

### Directory wildcards

In v0.7.0 and later, use `src = "shared/*"` to deploy each immediate package directory into the same destination. For example, `shared/git/.gitconfig` and `shared/zsh/.zshrc` become `~/.gitconfig` and `~/.zshrc`. Dotsync applies `tags`, `dest`, `include` and `readonly` to each package. Exclusions start inside each package. The ledger records each concrete source path.

Only a final path component equal to `*` expands. Dotsync reads real directories in name order, skipping hidden package roots, symlinks and loose files. Dotfiles inside packages are included. An active wildcard without matches or with duplicate destination files fails before deployment. Inactive mappings skip discovery. A package that needs different options belongs outside the wildcard.

Adding or removing a directory changes the deployment on the next install. Preview with `dotsync install -n` and review source changes with `dotsync diff --source`.

### File selection

In v0.8.0 and later, set `include` on a mapping to copy regular files matching any listed pattern. For example, this configuration selects two filename patterns from the vault and leaves the other mapping unfiltered.

```toml
exclude = ["drafts", "*.tmp"]

mappings = [
  { src = "sops-vault", dest = ".local/share/sops-vault", include = ["*.sops.env", "*.sops.json"], readonly = true },
  { src = "shared/*" },
]
```

A pattern like `*.sops.env` matches filenames at any depth. A pattern like `keys/*.json` matches paths relative to the source root, or to each package root for `shared/*`. Dotsync searches inside directories even if their names do not match. Global `exclude` patterns always take precedence and can skip entire directories. Filename matching does not verify encryption.

Omit `include` to allow all regular files that pass exclusions. An explicit empty list is invalid. A valid list can match zero files. In that case dotsync still creates the mapped destination and treats previous copies as obsolete. Check `dotsync diff --source` and `dotsync install -n` before narrowing a mapping. Locally modified copies trigger conflicts.

### Exclusions

Set `exclude` at the top level to filter all mappings before planning.

```toml
exclude = [".DS_Store", "*.zwc", ".zsh_history", "cache", "docs/*.tmp"]
```

Patterns without a slash match file and directory names at any depth. Patterns with a slash match paths relative to each `src`. A matching directory skips its entire subtree. The source root itself is always included.

Both `include` and `exclude` use case-sensitive Go filepath globs. `*` and `?` stay within a single path component, and `[abc]` matches one listed character. There is no recursive `**` operator. Empty, absolute or malformed patterns stop the install.

**Excluding a previously managed file makes its destination obsolete** unless another mapping supplies it. Preview with `dotsync install -n`. Unchanged copies are deleted and local edits trigger a conflict.

### Mapping fields

| Field | Meaning | Default |
| --- | --- | --- |
| `src` | Source directory or [directory wildcard](#directory-wildcards), relative to the config file or absolute | Required |
| `dest` | Destination inside the selected home, relative to it or absolute | `"."` |
| `tags` | Include this mapping if any listed tag is selected | `[]` (always included) |
| `include` | [File patterns](#file-selection) for this mapping | All files passing global exclusions |
| `readonly` | Remove all write bits from deployed files | `false` (preserve source permissions) |

dotsync copies regular files recursively and skips source symlinks. It creates the mapped destination even for an empty source. Install rejects destinations inside the checkout or an active source directory, even with `--force`. Uninstall protects the checkout path recorded in the ledger.

Unknown tags, missing active sources, duplicate file destinations and an empty selection stop the run. Mapping order gives no priority.

[See a complete checkout and matching commands](https://github.com/furechan/dotsync#example-dotfiles-checkout).

## Upgrading from v0.3.0

1. Convert the JSON array to the TOML format [above](#configuration). Keep the same mappings and tags. Use `mappings = [ ... ]` and `=` between field names and values. Only `dotsync.toml` is loaded.
2. From the original checkout, run `dotsync install --dry-run` with your usual tags. Confirm the plan before running `dotsync install` with the same tags. Previews leave the database untouched.
3. The first install binds the home to that checkout and records snapshots for verified files, including unchanged ones. Older ledgers have no checkout root, so dotsync cannot verify the first choice. Avoid older binaries after migration.

One home can use one checkout at a time. A symlink to the same directory works. To switch after moving or replacing the checkout, preview with `dotsync uninstall -n`, then run `dotsync uninstall` and install from the new location. Even `--force` cannot bypass this check.

**The ledger contains plaintext file contents** under `~/.local/state/dotsync/`. Treat the ledger and backups as sensitive. Only the last deployed version is retained for each managed file.

## File commands

Each command acts on one file. Relative paths resolve from the current working directory. The resulting path must be inside the selected home. `--home` selects the management boundary and ledger without changing the working directory. File commands work without loading configuration or tags.

```sh
cd ~/.config/git
dotsync restore -n config
dotsync restore -n ./config
dotsync restore -n ~/.config/git/config
```

All three previews target the same file. To target a different home from any directory, use an absolute path such as `dotsync restore --home /tmp/demo /tmp/demo/.zshrc`. The TOML `dest` field still resolves relative to the selected home.

Use `-n` for a read-only preview, `--json` for an array of actions or `--quiet` to suppress normal output. These commands do not prompt. They reject `--verbose` and conflict modes except for `adopt --force`.

### Restore

`dotsync restore ~/.zshrc` **discards local edits** and restores the ledger snapshot and its recorded permission bits, even if the checkout has changed or disappeared. It recreates missing parents. A symlink at the destination is replaced without following it. A linked parent, directory at the file path or missing snapshot prevents restoration.

Use `restore --mode` to restore only the recorded permission bits while keeping local edits. Use `restore --content` to restore only the deployed bytes while keeping local permission bits. These mutually exclusive options require an existing regular file, reject symlinks and leave the ledger unchanged. Mode restoration refuses to change a hard-linked file because chmod would affect all of its names.

### Adopt

```sh
dotsync diff
dotsync adopt -n ~/.zshrc
dotsync adopt ~/.zshrc
git diff
dotsync install -n
dotsync install
```

**Adopt writes local contents to the source path recorded at the last deployment.** It preserves the current source permission bits. Preview the path first, especially after moving a mapping. The command reads no configuration or tags. It leaves the destination and ledger unchanged. Other destinations sharing this source may receive the change during a later install.

Both files must already exist and be regular files. Links at either file or in the parent path are refused. The current source contents must match the ledger digest. `adopt --force` bypasses only that digest comparison. It cannot create a missing source.

On the next install, `FAST-FORWARD` updates the ledger if the current mapping requests exactly the installed bytes and mode. For example, if a read-only deployment was made writable for editing, adoption preserves that local mode. Review the remaining conflict. Use `restore --mode` if the previously deployed permissions are still correct.

### Forget

`dotsync forget ~/.zshrc` removes ownership and the snapshot, even if the destination is already missing. It leaves the filesystem copy untouched. If the configuration still requests the file, a later install recreates a missing copy or fast-forwards a matching copy. A differing copy triggers an unmanaged-file conflict. Remove the mapping or exclude the file to stop deploying it permanently. Forgetting a path leaves the checkout binding intact.

### Override

```sh
dotsync install -n ~/dotfiles
dotsync override ~/.zshrc
dotsync override --list
dotsync install -n ~/dotfiles
dotsync install ~/dotfiles
```

`override` compares one existing destination with the ledger. It accepts a locally changed file, a symlink at the destination or an unmanaged file, including before the first install. It refuses missing paths, unchanged managed files, directories, special files and symlinked parents. It records a one-shot approval without deploying anything.

The approval matches the destination path, its ledger record and its current state. A new local edit, mode change or symlink target change invalidates the match. **The next install decides whether to replace or delete the path.** Source, configuration and tag changes do not invalidate an override. Check the actual action with `install -n` before applying. Blocking conflicts cannot be overridden. An install preview labels matches `OVERRIDE` and keeps the original conflict reason. A matching override alone does not cause `install -n` to exit 2.

`dotsync override --list` shows stored approvals without consulting the checkout. Use `dotsync install -n` to check which still match. Revoke one with `dotsync override --clear ~/.zshrc`. A full restore or forget also clears the override. Partial restores leave stored overrides untouched.

Previews and aborted plans preserve approvals. Each successfully committed file consumes its override even if a later operation fails. A completed install clears leftover stale approvals. Uninstall never applies overrides and clears them on completion.

## Conflict modes

Both install and uninstall default to `--strict`. They never prompt in this mode. A conflict stops the entire plan before any writes, including unrelated changes. Text diagnostics list the paths, reasons and proposed actions on stderr. Use `--interactive` to review individual conflicts.

All modes stop on blocking conflicts. An execution error can occur after some changes have been applied. There is no automatic rollback.

Interactive mode collects answers before writing. Answer `y` to approve or press Enter to skip. End of input cancels the run.

Skipping an update preserves the previous ownership record and snapshot. Skipping an unmanaged file leaves it unmanaged. Skipping deletion releases ownership. With `--force`, dotsync can replace a differing one or delete an obsolete one. [Some conflicts block every mode](behavior.md#what-stops-a-sync).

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

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Clean report, conflict-free preview or completed operation without skips |
| `1` | Blocking conflict, error or canceled prompt |
| `2` | Report differences, preview conflicts, strict refusal of resolvable conflicts or skipped files |

## Recovery

Destinations must share a filesystem with `<home>/.local/state/dotsync/tmp/`. After an error, repeat the same command with `--dry-run`. Keep the same home and, for syncs, the same tags. Completed operations remain in effect. There is no automatic rollback. See [interruption and recovery](design.md#interruption-and-recovery) for ledger and staging details.
