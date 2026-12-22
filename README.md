# dotsync

dotsync deploys independent copies of regular files from a checkout to a home directory. It compares the desired tree, the ownership ledger and the actual filesystem.

**Early release.** Use `--dry-run` to preview without prompting or writing. Without it, dotsync applies the complete installation and removes obsolete owned files. Use a disposable `--home` for testing. The default is `$HOME`.

## Install

Install the latest release from [GitHub Pages](https://furechan.github.io/dotsync/).

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh
```

The [installer](install-release.sh) detects macOS arm64, Linux arm64 or Linux amd64 and verifies the download before replacing `~/.local/bin/dotsync`. It requires curl and either sha256sum or shasum. You can also [download binaries and checksums](https://github.com/furechan/dotsync/releases/latest) directly.

To pin both the script and binary to a particular version, download the script from that tag.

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

## Conflicts and recovery

- Interactive mode asks about each file conflict before any changes. Answering no skips it. End of input cancels the run before execution.
- `--lazy` skips file conflicts. **Skipping releases ownership**, even for a previously managed file. Its contents stay untouched.
- `--force` approves file replacements, adoptions and deletions, including deletion of locally edited obsolete files. Linked parents, insufficient directory permissions and blocked type changes still stop the run.

Add `--json` for the complete plan, including conflicts. Successful executions also report the result of each entry. Use `-v` to include unchanged paths in text output. Exit status is 0 on success, 1 on error or 2 for conflicts in a preview or skipped files in a sync.

Each successful operation updates the [SQLite ledger](cmd/dotsync/ledger.sql) under `<home>/.local/state/dotsync/ledger.db`. A failure stops the run and preserves earlier commits. Preview again before retrying. An interruption between a filesystem change and its database commit may leave a conflict. There is no automatic rollback or undo.

**Upgrading from v0.1.0 to the development build.** A dry run reads the old `state.db` in place. The next sync that opens the writer renames it to `ledger.db` without changing the records. If both files exist, dotsync stops. Avoid running v0.1.0 against a migrated home because it only recognizes the old name.

## Safe copies

dotsync stages each file in `<home>/.local/state/dotsync/tmp/` (mode `0700`). Destinations must share a filesystem with that directory. The next write run cleans up an interrupted copy. Dry runs leave it untouched. There is no staging path override or cross-filesystem fallback.

## Limits

- Keep the source checkout and mapped destinations separate. Overlap can let cleanup delete a source before it is copied.
- Use an existing home directory. Destinations must stay within it. An empty source directory still requires its mapped destination to exist. Unknown tags and configurations with no active mappings are errors.
- dotsync checks case sensitivity once at the selected home. It assumes the same lookup rules throughout the tree. If automatic detection is unavailable, the default is case-insensitive on macOS and case-sensitive on Linux. Use `--ignore-case=true` or `--ignore-case=false` to override detection.
- Missing ledger means no ownership. Dry runs refuse SQLite journal or WAL sidecars. A normal run allows SQLite to recover an interrupted transaction. A home directory lock prevents overlapping dotsync writers.
- Only empty owned directories can be removed. Pre-existing directories and the ledger infrastructure remain unmanaged. The last directory cleanup decision depends on which child deletions were approved.
- See the [design](docs/design.md) and [acceptance scenarios](docs/acceptance.md) for the reconciliation matrix and remaining decisions.

## Builds

`make dist` cross-compiles standalone macOS arm64, Linux arm64 and Linux amd64 binaries in `dist/` with CGO disabled. The arm64 CLI and Go test suite have run on Ubuntu 26.04 under OrbStack. See the [interruption test](docs/acceptance.md#linux-arm64-runtime-check) for recovery limits.

## Preview the documentation

The [Pages workflow](.github/workflows/pages.yml) renders Markdown from `docs/` and copies the root installer to `install.sh` whenever the site sources change on `main`. Edit `install-release.sh` to update the public script. To preview locally, run these commands and open [localhost:8000](http://localhost:8000/).

```sh
python3 -m venv dist/docs-env
dist/docs-env/bin/pip install -r docs/requirements.txt
dist/docs-env/bin/python scripts/build_docs.py
python3 -m http.server 8000 --bind 127.0.0.1 --directory dist/pages
```

## License

[MIT](LICENSE). Releases include the dependency notices in `licenses.txt`.
