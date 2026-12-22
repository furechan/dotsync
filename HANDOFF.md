# dotsync handoff

Open `~/Projects/dotsync` in VS Code. **Resume with design and test cases.** Frédéric wants to agree on behavior before building the installer. The first implementation milestone is a read-only plan against disposable fixtures.

Start with the [design](docs/design.md) and [acceptance scenarios](docs/acceptance.md). The [README](README.md) gives the short overview.

## Where we left off

- Independent local Git repository on `main`, no remote configured. Commit `6333104` preserves the original Python/SQLite sketch. Commit `10439f3` supersedes it with the Go/JSON design.
- Go is now available at `/opt/homebrew/bin/go`. Verified `go version go1.27.4 darwin/arm64`. There is no Go module, source code, executable or automated test suite yet.
- The old sketch was removed from `~/dotfiles` in commit `b7f52a5`. GNU Stow still manages the live home directory. No migration has run.

## Design decisions and rationale

**One-way deployment.** Copy regular files into independent working copies. Track ownership per destination across the whole installation. A package is a recursive source-to-target mapping. Moving a file between packages at the same destination can update provenance without copying it again.

**Go, standard library only.** Go avoids bootstrapping Python or uv before shell configuration is available. Use Go for the prototype itself. Target macOS arm64 and Linux arm64/amd64, with Orb for Linux integration tests. Binary distribution is still undecided.

**JSON for both files.** The human-edited `dotsync.json` has named packages with explicit `src`, `target` and optional `tags`. The proposed CLI uses the same term, e.g. `dotsync --tags mac,dev --dry-run`. Untagged packages always participate. Any matching tag enables a tagged package. The selected set describes the whole desired installation.

**Merge in memory.** Build the desired tree first. Merge the previous manifest into it by destination key. Each node now says what we want and what we expect on disk. Only then inspect those destinations, derive actions and resolve conflicts. Keep execution separate so a preview can show the complete plan without writes.

**Absolute paths.** Preserve original spelling in `path` and keep `source` absolute too. Compute an absolute lookup key explicitly with `pathKey(path)` according to destination filesystem case behavior. Rebuild keys on load. Reject colliding desired entries before insertion can overwrite one.

**One snapshot per run.** SQLite offered little benefit because the merge consumes the entire manifest. Record successful outcomes in a versioned JSON snapshot, retain prior entries for skipped or failed operations, and replace the manifest atomically if changed. A crash between copying files and publishing the snapshot can leave them out of sync.

## Start the next discussion here

Walk through an installation made with `--tags mac`, followed by an invocation with no tags. Under the current model every Mac-only entry becomes a deletion candidate. Decide how to protect against accidental tag omission before settling the CLI.

Then extend the acceptance table with the unresolved cases.

1. If an unmanaged file already matches the desired bytes and mode, does dotsync acquire permission to delete it later? This also affects recovery after an interrupted first install.
2. If one path conflicts, should default mode abort before writes or continue with safe paths? Default protects unmanaged files and local edits. Force can replace or delete targeted files. Interactive resolution is an option.
3. How should case-only renames, Unicode equivalence, source links and linked destination parents behave? Define fixtures for both case policies.

## Path to the first prototype

Once the behavior is agreed, turn the acceptance table into Go table-driven tests for the in-memory merge and action decisions. Add discovery, manifest loading and destination inspection against temporary directories. Verify dry runs leave the target and manifest unchanged before implementing writes.

For Stow parity, compare planned destinations with `~/dotfiles/docs/target-tree.md` and review `~/dotfiles/shared/.stowrc`. Today's `shared/git/.gitconfig` must land at `~/.gitconfig`. The example configuration assumes flattened sources, so pointing it straight at today's checkout would insert an extra `git/` directory. Stage the conversion in a disposable home and check folded links and Claude skill links there. Read `~/dotfiles/AGENTS.md` before working in that repository.
