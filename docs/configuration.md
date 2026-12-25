---
layout: default
title: Configuration · dotsync
---

# Configuration

Create `dotsync.toml` in your checkout. Each mapping copies the contents of a source directory into your home. For example, to install `git/config` as `~/.config/git/config`, choose either of these equivalent TOML forms.

**Inline tables** keep short mappings on one line.

```toml
mappings = [
  { src = "git", dest = ".config/git" },
]
```

**An array of tables** gives each field its own line. Repeat `[[mappings]]` for each additional mapping.

```toml
[[mappings]]
src = "git"
dest = ".config/git"
```

Use one form per file. Put top-level settings such as `tags_file` and `exclude` before the first `[[mappings]]` header.

Run `dotsync install -n` from the checkout to check the destination. The [example checkout](https://github.com/furechan/dotsync#example-dotfiles-checkout) shows how to combine several packages.

## Mapping fields

| Field | Meaning | Default |
| --- | --- | --- |
| `src` | Source directory or [directory wildcard](#directory-wildcards), relative to the config file or absolute | Required |
| `dest` | Destination inside the selected home, relative to it or absolute | `"."` |
| `tags` | Include this mapping if any listed tag is selected | `[]` (always included) |
| `include` | [File patterns](#file-selection) for this mapping | All files passing global exclusions |
| `readonly` | Remove all write bits from deployed files | `false` (preserve source permissions) |

Relative sources start at the directory containing `dotsync.toml`. Relative destinations start at the selected home. Dotsync copies regular files recursively, skips source symlinks and creates the destination even for an empty source directory.

## Choose packages with tags

Untagged mappings apply everywhere. A tagged mapping applies when **any** of its tags is selected. Here, every machine gets Git. Selecting `mac` adds SSH and selecting `sops` adds SOPS independently.

```toml
tags_file = "dotsync.tags"

mappings = [
  { src = "git", dest = ".config/git" },
  { src = "ssh", dest = ".ssh", tags = ["mac"] },
  { src = "sops", dest = ".config/sops", tags = ["sops"] },
]
```

### Save the selection on each machine

For a Mac with SOPS, create `dotsync.tags` next to the config and keep it out of Git.

```text
mac
sops
```

Separate tags with whitespace. An empty file selects only untagged mappings. Duplicates are ignored. Comments, quotes and comma-separated lists are unsupported. The declared file must be readable. Its path can be absolute or relative to the checkout.

### Pass tags from a script

Remove the `tags_file` line to supply tags on the command line. Dotsync ignores undeclared tag files and rejects `--tags` when a file is declared.

```sh
dotsync install -n --tags mac,sops
dotsync install --tags mac,sops
```

`-t mac -t sops` works too. **Supply the full selection every time**, including for `diff --source`. Dotsync never reuses tags from the ledger. Dropping `sops` can delete the installed SOPS files.

## Directory wildcards

```toml
mappings = [{ src = "shared/*" }]
```

Each immediate directory under `shared/` becomes a package with the same mapping options. For example, `shared/git/.gitconfig` becomes `~/.gitconfig` and `shared/zsh/.zshrc` becomes `~/.zshrc`.

Only a final `*` path component expands. Discovery skips hidden package directories, symlinks and loose files. Dotfiles inside packages are included. Keep packages that need different settings outside the wildcard.

## File selection

Use `include` to select files within one mapping and `exclude` to skip files or directories across all mappings.

```toml
exclude = [".DS_Store", "drafts", "*.tmp"]

[[mappings]]
src = "shared/*"

[[mappings]]
src = "sops-vault"
dest = ".local/share/sops-vault"
include = ["*.sops.env", "*.sops.json"]
readonly = true
```

The vault mapping selects files by name. It does not verify encryption. The shared packages include all regular files that pass the global exclusions.

| Pattern | Matches |
| --- | --- |
| `*.sops.env` | A filename at any depth |
| `keys/*.json` | JSON files directly under `keys/` in each source or package root |
| `drafts` in `exclude` | Any file or directory named `drafts`, including its entire subtree |

Exclusions win. Dotsync searches inside directories for included files unless the directory itself is excluded. Patterns use case-sensitive Go filepath globs. `*` and `?` stay within one path component. `[abc]` matches one listed character. There is no recursive `**` operator. Empty, absolute or malformed patterns are invalid.

**Check for removals before narrowing a filter.** An empty `include = []` is invalid, but a valid pattern can match zero files. Dotsync still creates the mapped destination. Previously managed files that fall out of the selection are removed if unchanged. Local edits trigger conflicts.

```sh
dotsync diff --source
dotsync install -n
```

## Configuration errors

Dotsync requires a `mappings` array and rejects unknown fields, unknown tags and selections with no active mappings. Each active source directory must exist and each active wildcard must match at least one package.

Two mappings can share a directory, but they cannot supply the same destination file. Mapping order gives no priority. Destinations inside the checkout or an active source directory are forbidden even with `--force`.
