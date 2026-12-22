# dotsync

dotsync deploys independent copies of regular files from a checkout to a home directory. It compares the desired tree, the ownership ledger and the actual filesystem.

**Early release.** Use `--dry-run` to preview without prompting or writing. Without it, dotsync applies the complete installation and removes obsolete owned files. Use a disposable `--home` for testing. The default is `$HOME`.

## Install

Run the installer to download the latest dotsync binary from [GitHub Releases](https://github.com/furechan/dotsync/releases/latest).

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](docs/install.sh) detects macOS arm64, Linux arm64 or Linux amd64 and verifies the download before replacing `~/.local/bin/dotsync`. It requires curl and either sha256sum or shasum. You can also [download binaries and checksums](https://github.com/furechan/dotsync/releases/latest) directly.

To pin both the script and binary to v0.1.0, use the original installer path from that tag.

```sh
curl -fsSLo install-release.sh https://raw.githubusercontent.com/furechan/dotsync/v0.1.0/install-release.sh
sh install-release.sh v0.1.0
~/.local/bin/dotsync --version
```

Omit the version argument to install the latest release. For a local build, clone the repository and run `make build`.

## Example dotfiles checkout

Suppose you keep Git and Zsh settings on every machine, use different AWS configurations on Mac and Orb, and optionally install a SOPS configuration.

```text
~/dotfiles/
├── dotsync.json
├── shared/
│   ├── git/
│   │   └── .config/git/
│   │       ├── config
│   │       └── ignore
│   ├── zsh/.zshenv
│   └── sops/config.yaml
├── mac/
│   ├── aws/.aws/config
│   └── ssh/.ssh/config
└── orb/
    └── aws/.aws/config
```

Save this as `~/dotfiles/dotsync.json` alongside the three source directories.

```json
[
  {"src": "shared/git"},
  {"src": "shared/zsh"},
  {"src": "shared/sops", "dest": ".config/sops", "tags": ["sops"]},
  {"src": "mac/aws", "tags": ["mac"], "readonly": true},
  {"src": "mac/ssh", "tags": ["mac"]},
  {"src": "orb/aws", "tags": ["orb"], "readonly": true}
]
```

Each `src` is relative to the configuration file. Its contents go directly under the selected home unless you specify `dest`. For example, `shared/git/.config/git/config` lands at `~/.config/git/config`. Source symlinks are skipped.

### Preview and apply

With `~/.local/bin` on your `PATH`, preview the Mac installation with SOPS, then apply the same selection.

```sh
cd ~/dotfiles
dotsync --dry-run --tags mac,sops dotsync.json
dotsync --tags mac,sops dotsync.json
```

| Selection | Files installed |
| --- | --- |
| Base (always included) | `~/.config/git/config`, `~/.config/git/ignore`, `~/.zshenv` |
| `mac` | `~/.aws/config` from `mac/aws` and `~/.ssh/config` |
| `sops` | `~/.config/sops/config.yaml` |

On Orb, use `dotsync --tags orb dotsync.json` for the base files and Orb’s AWS configuration. Both AWS mappings remove write permissions from the deployed copy. Select only one of `mac` and `orb` because they target the same file.

**Supply every extra you want on each run.** Tags add to the base within one invocation. Running with just `--tags mac` after `--tags mac,sops` schedules the previously installed SOPS file for removal. Use `-t mac -t sops` as a shorthand for `--tags mac,sops`.

## Try it in a disposable home

Run from the dotsync source repository root with Go installed. This example creates a temporary checkout and an empty home.

```sh
make test
go build -o dotsync ./cmd/dotsync
demo=$(mktemp -d)
mkdir -p "$demo/shared/git" "$demo/home"
printf '%s\n' '[core]' > "$demo/shared/git/.gitconfig"
printf '%s\n' '[{"src":"shared/git"}]' > "$demo/dotsync.json"
./dotsync --dry-run --home "$demo/home" "$demo/dotsync.json"
```

The preview should show one `COPY`. Apply it to the same temporary home, then verify that the next preview shows `KEEP`.

```sh
./dotsync --home "$demo/home" "$demo/dotsync.json"
./dotsync -n -v --home "$demo/home" "$demo/dotsync.json"
```

## Documentation

- [CLI reference](docs/cli.md) covers flags, configuration, conflict modes, JSON output, exit codes and recovery.
- [Design](docs/design.md) explains reconciliation, the SQLite ownership ledger and safe file replacement.
- [Behavior](docs/behavior.md) shows what happens to existing files, local edits, symlinks and obsolete directories.

**Before syncing**, keep your checkout separate from mapped destinations. Skipping a conflict leaves the file in place and releases ownership. `--force` can delete locally edited files. There is no automatic rollback.

## Builds

`make dist` cross-compiles standalone macOS arm64, Linux arm64 and Linux amd64 binaries in `dist/` with CGO disabled. The arm64 CLI and Go test suite have run on Ubuntu 26.04 under OrbStack. See the [interruption test](docs/behavior.md#linux-arm64-runtime-check) for recovery limits.

## Website

GitHub Pages publishes [the site](https://furechan.github.io/dotsync/) directly from `docs/` on `main`. Edit [index.md](docs/index.md) for the landing page and [the shared Jekyll layout](docs/_layouts/default.html) for navigation. GitHub serves [docs/install.sh](docs/install.sh) unchanged at `/dotsync/install.sh`. Keep the script free of Jekyll front matter and check it with `sh -n docs/install.sh`.

## License

[MIT](LICENSE.txt). Releases include the dependency notices in `licenses.txt`.
