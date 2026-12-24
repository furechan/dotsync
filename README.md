# dotsync

Copy dotfiles from a checkout into your home directory. Each installed file is independent, so editing it leaves the checkout untouched. dotsync tracks the files it installs and stops before writing if it detects a conflict.

## Install

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](docs/install.sh) downloads the latest binary from [GitHub Releases](https://github.com/furechan/dotsync/releases/latest), verifies its checksum and installs it in `~/.local/bin`. Add that directory to your `PATH`.

On macOS arm64 and Linux arm64 or amd64, the installer requires `curl` and either `sha256sum` or `shasum`. [Pin a release](docs/index.md#pin-a-release).

**Upgrading from v0.5.0?** Remove `#` comments from tag files. Replace `install --diff` with `diff --source` to compare the checkout with the last deployment. Use `install --dry-run` to preview actions and conflicts.

**Upgrading from v0.3.0?** Convert your JSON mappings to `dotsync.toml` and run the first install from the original checkout. See the [migration guide](docs/cli.md#upgrading-from-v030).

## Example dotfiles checkout

Git and Zsh go on every machine. Mac and Orb use different AWS settings. SOPS is optional.

```text
~/dotfiles/
├── dotsync.toml
├── dotsync.tags   # Local selection
├── shared/
│   ├── git/
│   │   └── .config/git/
│   │       ├── config
│   │       └── ignore
│   └── zsh/.zshenv
├── optional/sops/config.yaml
├── mac/
│   ├── aws/.aws/config
│   └── ssh/.ssh/config
└── orb/
    └── aws/.aws/config
```

Save this as `~/dotfiles/dotsync.toml` alongside the source directories.

```toml
tags_file = "dotsync.tags"
exclude = [".DS_Store", "*.zwc", ".zsh_history"]

mappings = [
  # All hosts
  { src = "shared/*" },
  { src = "optional/sops", dest = ".config/sops", tags = ["sops"] },

  # Host-specific files
  { src = "mac/aws", tags = ["mac"], readonly = true },
  { src = "mac/ssh", tags = ["mac"] },
  { src = "orb/aws", tags = ["orb"], readonly = true },
]
```

Create `dotsync.tags` alongside `dotsync.toml` and add it to `.gitignore` for a shared checkout. Separate tags with whitespace and omit comments. This Mac example writes one tag per line. To use `--tags` instead, remove the `tags_file` setting.

```sh
cd ~/dotfiles
printf '%s\n' mac sops > dotsync.tags
```

`shared/*` expands to one mapping per immediate, non-hidden package directory, here `shared/git` and `shared/zsh`. Keep packages with separate tags or destinations outside the wildcard. See [directory wildcards](docs/cli.md#directory-wildcards).

Each source directory mirrors the layout under `$HOME`. For example, `shared/git/.config/git/config` becomes `~/.config/git/config`. The SOPS mapping uses `dest` to put `config.yaml` in `~/.config/sops/`.

Use [`include`](docs/cli.md#file-selection) on a mapping to select files, for example `{ src = "optional/sops", dest = ".config/sops", include = ["*.yaml"] }`. Global [exclusions](docs/cli.md#exclusions) take precedence. Preview filter changes with `dotsync install -n` because dotsync cleans up obsolete copies.

### Preview and apply

Run `dotsync install` inside the checkout or pass its directory after the options, as in `dotsync install ~/dotfiles`. The command looks for `dotsync.toml` directly there. Running `dotsync` alone prints help.

**Each run defines the whole installation.** Dropping a tag can delete files. Keep the checkout separate from the files you deploy.

```sh
cd ~/dotfiles
dotsync install --dry-run
```

Review the preview, especially deletions. To install Git, Zsh, Mac’s read-only AWS config, SSH and SOPS, run the same command without `--dry-run`.

```sh
dotsync install
```

**Strict mode is the default.** A planning conflict stops the whole install and prints the conflicting paths. Review actions with `dotsync install --dry-run` or use `dotsync install --interactive` to decide file by file. For automation, see [JSON diagnostics](docs/cli.md#json-output).

On Orb, put `orb` in `dotsync.tags` and run `dotsync install` for Git, Zsh and Orb’s AWS config. Choose only one of `mac` and `orb` because both supply `~/.aws/config`.

## Resolve one file

Suppose you edited the installed `~/.zshenv` and want the checkout version back. From the checkout, inspect the proposed change first.

```sh
dotsync diff
dotsync diff --source
dotsync install -n
```

If the preview shows a `REPLACE` conflict for `~/.zshenv` and you want to discard its local edits, approve just that path. Skip this step on a clean install.

```sh
dotsync override ~/.zshenv
dotsync install -n
dotsync install
```

`override` checks the local path against the ledger without reading configuration or tags. **The next install can replace or delete that path**, even if the source or mappings change after approval. Preview the install to verify the action. Other conflicts still stop a strict install.

All [file commands](docs/cli.md#file-commands) resolve relative paths from the current working directory. They use the ledger without reading configuration or tags.

| Command | Effect |
| --- | --- |
| `dotsync restore ~/.zshenv` | Discard local edits and restore deployed contents and permissions |
| `dotsync restore --mode ~/.zshenv` | Restore deployed permissions and keep local contents |
| `dotsync restore --content ~/.zshenv` | Restore deployed contents and keep local permissions |
| `dotsync adopt ~/.zshenv` | Copy local contents back to the recorded source, preserving source permissions |
| `dotsync forget ~/.zshenv` | Remove ownership and the snapshot while leaving the file untouched |

**Only `adopt` writes to the source.** Preview the recorded path with `dotsync adopt -n ~/.zshenv`. Review the change in Git and run `dotsync install` to update the ledger.

When a regular file matches both desired contents and permissions but the ledger entry is missing or out of date, install reports `FAST-FORWARD` and records it without rewriting it. A fully synchronized file reports `KEEP` in verbose mode. This includes unmanaged files, which then become eligible for cleanup and uninstall.

## Try it in a disposable home

From the same checkout, install into an empty directory and verify the next preview shows `KEEP`.

```sh
demo=$(mktemp -d)
dotsync install --home "$demo"
dotsync install --home "$demo" --dry-run --verbose
```

## Check for changes

Use the same disposable home for these [read-only reports](docs/cli.md#read-only-reports).

```sh
dotsync status --home "$demo"
dotsync diff --home "$demo"
dotsync diff --source --home "$demo"
```

Both diffs use the last deployment as their starting point. Like `install`, `diff --source` defaults to the current directory and accepts a checkout path and tags. Plain `diff` works without the checkout. **The ledger stores plaintext copies of managed files.**

| Command | Question |
| --- | --- |
| `dotsync status` | Which installed paths changed locally? |
| `dotsync diff` | What did I edit locally? |
| `dotsync diff --source` | What changed in the selected sources since deployment? |
| `dotsync install --dry-run` | What would dotsync do, and which paths conflict? |

For either diff, redirect stdout to save a [unified text patch](docs/cli.md#read-only-reports). Diagnostics go to stderr. `status` and both diffs return 2 for differences, 0 when clean and 1 for errors. A dry run returns 2 for unresolved conflicts and can return 0 even when it proposes changes.

## Remove managed files

Preview removal in the same disposable home, then apply it.

```sh
dotsync uninstall --home "$demo" --dry-run
dotsync uninstall --home "$demo"
```

Uninstall before switching to a different source directory. Without `--home`, this targets **all files dotsync manages in your own home**. Uninstall reads the ownership ledger and needs no checkout, config or tags. It stops on local edits by default. Use `--interactive` to review deletions individually. See [uninstall options](docs/cli.md#uninstall).

## Documentation

- [Resolving conflicts](docs/resolution.md) for agents and interactive troubleshooting
- [CLI reference](docs/cli.md) for flags, configuration and scripting
- [Behavior](docs/behavior.md) for conflicts, ownership and cleanup
- [Design](docs/design.md) for planning, file replacement and recovery

## Builds

Run `make test` for tests, `make build` for a local binary or `make dist` for all supported platforms.

## License

dotsync uses the [MIT License](LICENSE.txt). Release packages include dependency notices in `THIRD-PARTY-NOTICES.txt`.
