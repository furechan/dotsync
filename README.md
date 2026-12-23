# dotsync

Copy dotfiles from a checkout into your home directory. Each installed file is independent, so editing it leaves the checkout untouched. dotsync tracks the files it installs and asks before overwriting local edits.

## Install

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](docs/install.sh) downloads the latest binary from [GitHub Releases](https://github.com/furechan/dotsync/releases/latest), verifies its checksum and installs it in `~/.local/bin`. Add that directory to your `PATH`.

On macOS arm64 and Linux arm64 or amd64, the installer requires `curl` and either `sha256sum` or `shasum`. [Pin a release](docs/index.md#pin-a-release).

**Upgrading from [v0.2.0](https://github.com/furechan/dotsync/blob/v0.2.0/docs/cli.md)?** Version 0.3.0 requires a command. Replace `dotsync --tags mac dotsync.json` with `dotsync install --tags mac` in the checkout, and `dotsync --uninstall` with `dotsync uninstall`. Existing ownership records still work.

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

Run `dotsync install` inside the checkout or pass its directory after the options, as in `dotsync install --tags mac,sops ~/dotfiles`. The command looks for `dotsync.json` directly there. Running `dotsync` alone prints help.

**Each run defines the whole installation.** Dropping a tag can delete files. Keep the checkout separate from the files you deploy.

```sh
cd ~/dotfiles
dotsync install --dry-run --tags mac,sops
```

Review the preview, especially deletions. To install Git, Zsh, Mac’s read-only AWS config, SSH and SOPS, run the same command without `--dry-run`.

```sh
dotsync install --tags mac,sops
```

On Orb, use `--tags orb` for Git, Zsh and Orb’s AWS config. Choose only one of `mac` and `orb` because both supply `~/.aws/config`.

## Try it in a disposable home

From the same checkout, install into an empty directory and verify the next preview shows `KEEP`.

```sh
demo=$(mktemp -d)
dotsync install --home "$demo" --tags mac,sops
dotsync install --home "$demo" --tags mac,sops --dry-run --verbose
```

## Check for changes

Use the same disposable home for these [read-only reports](docs/cli.md#read-only-reports).

```sh
dotsync status --home "$demo"
dotsync diff --home "$demo"
dotsync install --home "$demo" --diff --tags mac,sops
```

`status` lists local changes since deployment. `diff` shows local edits when the recorded source still matches the deployed contents. After a pull, `install --diff` also shows incoming changes. Reports return 2 for differences, 0 when clean and 1 for errors.

## Remove managed files

Preview removal in the same disposable home, then apply it.

```sh
dotsync uninstall --home "$demo" --dry-run
dotsync uninstall --home "$demo"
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
