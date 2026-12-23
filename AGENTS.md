# Working on dotsync

Start with [README.md](README.md) for a sample checkout and [the design](docs/design.md) for the deployment model. If you are resolving a user's installation conflict, follow [the resolution guide](docs/resolution.md).

## Code map

All Go code lives in `cmd/dotsync/`.

- `main.go` parses commands. `config.go` loads mappings and tags.
- `plan.go` gathers the desired, owned and actual files. `decision.go` decides what to do for each path. Check [the behavior tables](docs/behavior.md) when changing decisions.
- `execute.go` applies the plan. `ledger.go` and `ledger.sql` manage SQLite state.
- `adjust.go` and `adopt.go` handle individual paths. `report.go` formats diagnostics.

## Deployment invariants

- Keep planning read-only. Report all known conflicts before execution. A strict install with unresolved conflicts must leave every destination untouched.
- Recheck filesystem assumptions at execution time. Preserve protections against unsafe symlinks and writes into the checkout, including with `--force`. Only explicit `adopt` may write source content.
- Treat the ledger as private. It contains file contents and modes from the last deployment. Keep previews free of ledger writes and migrations.
- Keep CLI help, JSON fields, exit codes, [CLI reference](docs/cli.md), examples and tests consistent when changing behavior.

## Verification

Use disposable checkout and home directories for manual tests. Pass `--home` explicitly to keep the real home untouched.

Run `make test` and `go vet ./...` for Go changes. Use `make build` to exercise the local `./dotsync` binary. For ledger changes, cover upgrades from previous schemas as well as fresh installs.

GitHub Pages builds from `docs/`. Keep [the documentation index](docs/llms.txt) current when adding or moving guides. Pushing a `v*` tag triggers the release workflow and can change the binary served by the installer.
