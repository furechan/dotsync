# dotsync

dotsync copies dotfiles from a Git checkout into your home directory. Edit the installed files freely. Your checkout stays unchanged until you explicitly copy an edit back with `dotsync adopt`.

Before each install, dotsync compares your checkout and home with the last installed version. By default, a conflict stops the entire install before anything is written.

## Install

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](docs/install.sh) downloads the latest [GitHub release](https://github.com/furechan/dotsync/releases/latest), checks its SHA-256 digest and installs `~/.local/bin/dotsync`. Make sure `~/.local/bin` is on your `PATH`.

Supports macOS arm64 and Linux arm64 or amd64. Requires `curl` and either `sha256sum` or `shasum`.

[Try a sync in a temporary home](https://furechan.github.io/dotsync/#try-a-sync) · [Pin a version](docs/index.md#pin-a-release) · [Upgrade notes](docs/cli.md#upgrading)

## Example dotfiles checkout

Suppose every machine needs Git and Zsh settings. Your Mac and OrbStack VM use different AWS configurations, and only the Mac needs SSH and SOPS.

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

<details>
<summary>Show the same configuration using [[mappings]] tables</summary>

```toml
tags_file = "dotsync.tags"
exclude = [".DS_Store", "*.zwc", ".zsh_history"]

# All hosts
[[mappings]]
src = "shared/*"

[[mappings]]
src = "optional/sops"
dest = ".config/sops"
tags = ["sops"]

# Host-specific files
[[mappings]]
src = "mac/aws"
tags = ["mac"]
readonly = true

[[mappings]]
src = "mac/ssh"
tags = ["mac"]

[[mappings]]
src = "orb/aws"
tags = ["orb"]
readonly = true
```

</details>

Each mapping copies the **contents** of a directory. `shared/*` treats `git` and `zsh` as separate packages, so `shared/zsh/.zshenv` lands at `~/.zshenv`. The SOPS mapping puts `config.yaml` under `~/.config/sops/`.

### Choose files for this machine

Keep `dotsync.tags` out of Git so each machine can have its own selection. On the Mac, put these two lines in `~/dotfiles/dotsync.tags`.

```text
mac
sops
```

On the VM, use a single line containing `orb`. Choose only one of `mac` and `orb` because both supply `~/.aws/config`. Untagged mappings always apply.

### Preview and apply

```sh
cd ~/dotfiles
dotsync install --dry-run
```

**Each install replaces the previous selection.** Review `DELETE` entries before proceeding. For example, removing `sops` from the tag file schedules the previously installed SOPS config for deletion. A `FAST-FORWARD` means dotsync will start tracking an already matching file without rewriting it.

To apply the plan, run the command again without `--dry-run`.

```sh
dotsync install
```

Each home uses one checkout. The private ledger in `~/.local/state/dotsync/` stores the last installed contents in plaintext. Protect its backups as you would the files themselves.

## Check for changes

| What do you want to know? | Command |
| --- | --- |
| Which installed files changed? | `dotsync status` |
| What did I edit locally? | `dotsync diff` |
| What changed in the checkout? | `dotsync diff --source` |
| What would the next install do? | `dotsync install -n` |

Run the last two commands from the checkout or pass its path after the options. If an install stops, [resolve the conflicting files](docs/resolution.md) and preview again.

## Remove managed files

```sh
dotsync uninstall -n
```

Review the plan before running `dotsync uninstall`. It covers **all managed paths across all tags**. Local edits stop removal by default. The checkout and dotsync executable stay in place.

## Documentation

- [Configuration](docs/configuration.md) covers mappings, tags and file filters.
- [CLI reference](docs/cli.md) lists commands, options, JSON fields and exit codes.
- [Behavior](docs/behavior.md) explains preview actions and ownership.
- [Design](docs/design.md) describes the ledger and how interrupted installs recover.

## Builds

Run `make test` for tests, `make build` for a local binary or `make dist` for all supported platforms.

## License

dotsync uses the [MIT License](LICENSE.txt). Release packages include dependency notices in `THIRD-PARTY-NOTICES.txt`.
