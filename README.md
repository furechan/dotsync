# dotsync

Copy dotfiles from a checkout into your home directory. Each installed file is independent, so editing it leaves the checkout untouched. dotsync tracks the files it installs and asks before overwriting local edits.

## Install

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](docs/install.sh) downloads the latest binary from [GitHub Releases](https://github.com/furechan/dotsync/releases/latest), verifies its checksum and installs it in `~/.local/bin`. Add that directory to your `PATH`.

On macOS arm64 and Linux arm64 or amd64, the installer requires `curl` and either `sha256sum` or `shasum`. [Pin a release](docs/index.md#pin-a-release).

## Example dotfiles checkout

Git and Zsh go on every machine. Mac and Orb use different AWS settings. SOPS is optional.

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

Each source directory mirrors the layout under `$HOME`. For example, `shared/git/.config/git/config` becomes `~/.config/git/config`. The SOPS mapping uses `dest` to put `config.yaml` in `~/.config/sops/`.

### Preview and apply

**Each run defines the whole installation.** Dropping a tag can delete files. Keep the checkout separate from the files you deploy.

```sh
cd ~/dotfiles
dotsync --dry-run --tags mac,sops dotsync.json
```

Review the preview, especially deletions. To install Git, Zsh, Mac’s read-only AWS config, SSH and SOPS, run the same command without `--dry-run`.

```sh
dotsync --tags mac,sops dotsync.json
```

On Orb, use `--tags orb` for Git, Zsh and Orb’s AWS config. Choose only one of `mac` and `orb` because both supply `~/.aws/config`.

## Try it in a disposable home

From the same checkout, install into an empty directory and verify the next preview shows `KEEP`.

```sh
demo=$(mktemp -d)
dotsync --home "$demo" --tags mac,sops dotsync.json
dotsync --home "$demo" --tags mac,sops --dry-run --verbose dotsync.json
```

## Check for changes

The development build includes two [read-only reports](docs/cli.md#read-only-reports). Check `dotsync --help` for availability.

```sh
dotsync --home "$demo" --status
dotsync --home "$demo" --diff --tags mac,sops dotsync.json
```

Use `--status` to find local edits since the last sync, even without the checkout. Use `--diff` with your usual config and tags to see the proposed changes line by line. After a pull, status can be clean while diff shows incoming updates. Both commands return 2 for differences, 0 for a clean report and 1 for errors.

## Remove managed files

The `--uninstall` flag requires dotsync v0.2.0 or later.

Preview removal in the same disposable home, then apply it.

```sh
dotsync --home "$demo" --uninstall --dry-run
dotsync --home "$demo" --uninstall
```

Without `--home`, this targets **all files dotsync manages in your own home**. Uninstall reads the ownership ledger and needs no checkout, config or tags. It asks before deleting local edits. See [uninstall options](docs/cli.md#uninstall).

## Documentation

- [CLI reference](docs/cli.md) for flags, configuration and scripting
- [Behavior](docs/behavior.md) for conflicts, ownership and cleanup
- [Design](docs/design.md) for planning, file replacement and recovery

## Builds

Run `make test` for tests, `make build` for a local binary or `make dist` for all supported platforms.

## License

[MIT](LICENSE.txt). Releases include dependency notices in `licenses.txt`.
