---
layout: default
title: Acceptance scenarios · dotsync
---

# Acceptance scenarios

Start with table-driven Go tests for the in-memory merge and file decisions. Then test discovery, ledger loading and destination inspection with a temporary checkout, home and ledger. Verify that dry runs leave the home and ledger unchanged before implementing writes.

## Reconciliation matrix

Read each row as the desired type and the recorded ownership type. Choose the column by inspecting the actual path without following links. A dash means absent. “Other” covers objects such as sockets and FIFOs. An inspection error always stops planning. A linked parent blocks the whole plan even with `--force`, regardless of the cell for that path.

| Desired | Owned | Missing | Regular file | Directory | Symlink | Other |
| --- | --- | --- | --- | --- | --- | --- |
| — | — | Ignore | Ignore | Ignore | Ignore | Ignore |
| — | File | Forget | Delete if matching | Conflict | Conflict | Conflict |
| — | Directory | Forget | Conflict | Clean up | Conflict | Conflict |
| File | — | Copy | Conflict | Conflict | Conflict | Conflict |
| File | File | Copy | Compare | Conflict | Conflict | Conflict |
| File | Directory | Copy | Conflict | Convert if empty | Conflict | Conflict |
| Directory | — | Create | Conflict | Keep unmanaged | Block | Conflict |
| Directory | File | Create | Convert if matching | Conflict | Block | Conflict |
| Directory | Directory | Create | Conflict | Keep owned | Block | Conflict |

- **Ignore** means no ownership action. Unrelated paths are never scanned. Intermediate parents still require traversal checks.
- **Forget** removes a stale record. **Copy** and **Create** record the new file or directory after success, replacing any stale record.
- **Compare** first checks the actual digest and mode against the ownership record. A mismatch conflicts even when the actual file matches the desired file. Otherwise keep if both attributes match the desired file, or replace if either differs.
- **Delete if matching** and **Convert if matching** require the same digest and mode check. A mismatch conflicts. A matching owned file can be removed before creating the desired directory.
- **Clean up** checks an obsolete owned directory after processing its children. Remove it if empty. Otherwise leave it in place and release ownership.
- **Convert if empty** requires the owned directory to be empty after planned child removals. If anything remains, the conversion is blocked. Never recursively delete contents.
- **Conflict** prevents automatic changes. Apply the [conflict modes](design.md#conflict-modes) for regular file conflicts and [destination symlinks](design.md#destination-symlinks) at desired file paths. An obsolete leaf symlink may be removed with approval. Unresolved directory type conflicts and special files block execution. **Block** prevents execution in every mode.

## File scenarios

| Scenario | Plan before conflict resolution | Approved or forced outcome |
| --- | --- | --- |
| First install into an empty target | Copy and record | Same |
| Repeat with unchanged files | No writes | Same |
| Unowned file matches desired contents and mode | Conflict | Record ownership without copying |
| Retry after first copy succeeded but ownership was never committed | Conflict | Record ownership without copying |
| Unowned file at a desired path, different contents | Conflict | Replace and record |
| Source changed, installed file matches last install | Replace and record | Same |
| Owned file missing, still desired | Restore | Same |
| Owned file locally edited, desired version differs from disk | Conflict | Replace and record |
| Source removed, installed file unchanged | Delete and forget | Same |
| Source removed, installed file locally edited | Conflict | Delete and forget |
| Source and installed file both gone | Forget | Same |
| Unrelated file next to a stale owned file | Leave unrelated file alone | Same |
| Different source, same owned destination, unchanged contents and mode | Update source path only | Same |
| Extra omitted, owned file unchanged and no longer desired | Delete and forget | Same |
| Extra omitted, owned file locally edited and no longer desired | Conflict | Delete and forget |

## Empty mappings

Map an empty source to the home with no ledger. Expect an empty plan and no writes. Map the same source twice to one missing destination below an existing directory. Expect one creation and ownership of only the new directory. Repeat and expect no changes.

## Source symlinks

- Include a regular file, a link to it, a broken link, a link to an external directory and a directory link back to an ancestor. Verify only the regular file at its original path enters the desired tree. No link produces a copy or ownership record.
- Keep a second regular file in the fixture and replace a previously deployed source file with a symlink. Verify the unchanged owned copy is scheduled for deletion. Repeat with a locally edited copy and expect a conflict. Leave the link and its target untouched.

## Parent directory checks

- Plan `a/b/ccc.txt` and `a/b/ddd.txt`. Verify one entry each for `a` and `a/b`, in that order before either file. Exclude the selected home. Pre-existing unmanaged parents remain unowned.
- Replace `a` or `a/b` with a symlink in separate fixtures. Include an unrelated safe creation. In every mode, including `--force`, report the blocking parent before inspecting descendants or performing any writes. Repeat with an obsolete owned file as the only path beneath the link.
- Swap a checked parent for a symlink between planning and execution. Verify the operation fails without writing through the link.

## Directory permissions

Run as an unprivileged user. Keep an unchanged file under a `0555` parent. Then change the source and verify a blocking conflict identifies the parent before any unrelated writes. Repeat for a missing subdirectory and an obsolete owned directory. Confirm `--force` cannot override these conflicts. With mode `0600`, block traversal. With mode `0300`, allow replacement of a known file without listing the parent. Preserve existing directory modes in every case.

## Symlink at a desired file destination

Repeat each case with a link to the source file, a link to an unrelated file, a link to a directory and a dangling link. Verify the referent remains unchanged or absent.

- Interactive mode reports a conflict and asks before replacing the link. Declining leaves the link intact and unowned.
- `--lazy` leaves the link intact without prompting and releases any previous ownership.
- Approval or `--force` replaces the link itself with an independent regular file. Verify its contents, mode and ownership record.
- `--dry-run` reports the conflict without touching the link or ledger.

## Permission changes

Start each case with an owned file recorded as `0644`. Keep the contents unchanged throughout.

| Actual mode | Desired mode | Expected plan |
| --- | --- | --- |
| `0644` | `0644` | `KEEP` |
| `0644` | `0444` | `REPLACE` and record `0444` |
| `0444` | `0644` | Conflict, report local mode change from `0644` to `0444` |
| `0444` | `0444` | Conflict even though the desired mode matches disk |
| `0444` | File removed from source | Conflict before deletion |

Verify that `COPY` and `REPLACE` each apply the desired mode without a separate plan action. A failed permission change must never be reported as a successful installation.

## Read-only copies

Use one mapping containing regular files with these source modes. All modes below are octal.

| Source | Omitted or `false` | `readonly: true` |
| --- | --- | --- |
| `0644` | `0644` | `0444` |
| `0755` | `0755` | `0555` |
| `0600` | `0600` | `0400` |
| `0666` | `0666` | `0444` |
| `0444` | `0444` | `0444` |

1. Install with `readonly` omitted, then enable it without changing the source files. Verify the deployed modes and the ledger agree with the table. Check that source and existing directory permissions stay unchanged.
2. Repeat with `readonly` enabled. Expect no conflicts or writes.
3. Set `readonly` to `false`. Verify the copies and ledger return to the source modes, including the originally read-only file.

## Conflict modes

Use a single plan containing a safe creation, an unmanaged identical file, a locally edited file due for replacement and a locally edited file due for deletion.

- **Interactive (default)** — Ask about each conflict. Approve adoption and replacement, decline deletion. Verify the safe creation and approved actions succeed and the declined file stays on disk but disappears from the ledger.
- **`--lazy`** — Apply the safe creation without prompting. Leave all three conflicting files untouched. Verify only the safe creation has a file record.
- **`--force`** — Apply the safe creation and all three proposed actions without prompting. Verify adoption leaves the identical file untouched.

Force applies only to targeted file conflicts. Never recursively delete a destination directory. A dry run should leave both the filesystem and ledger unchanged.

## Ownership after a skip

Install two files, edit one locally and leave the other unchanged. Run again with the same sources. Test both declining replacement interactively and using `--lazy`.

1. Verify neither file was rewritten. Only the unchanged file has a file record.
2. Repeat with the edited path still desired. Expect an unmanaged-file conflict. Skip again.
3. Drop the edited path from the configuration. Verify dotsync plans no action for it, even with `--force`.
4. Repeat from the initial installation with a dry run only. Verify the preview leaves both ownership entries intact.

## Base and extras

Use the [example mappings](design.md#base-installation-and-extras) with one distinct file per source. Run these steps in sequence against the same installation.

| Arguments | Expected result |
| --- | --- |
| `dotsync.json` | Install Git and Zsh only |
| `--tags mac,sops dotsync.json` | Add iTerm and SOPS, keep the base |
| `-t mac --tags sops dotsync.json` | Keep the same installation without writes |
| `--dry-run --tags mac dotsync.json` | Preview deletion of the SOPS file, leave files and ledger unchanged |
| `--tags mac dotsync.json` | Delete the unchanged SOPS file and forget it |
| `--tags orb,ec2 dotsync.json` | Remove the unchanged iTerm file and install tmux once |
| `--tags orb dotsync.json` | Keep tmux through the remaining match, no writes |
| `dotsync.json` | Remove the unchanged tmux file, keep the base |

## Directory ownership and interruption

- Place an obsolete owned directory under a read-only parent. Leave an unrelated file inside. Verify the managed child is removed and directory ownership is released without requiring parent write permission.
- Approve a child deletion that would empty several nested directories. If the resulting cleanup lacks permission, verify no writes occur. Skipping the child instead preserves it and releases obsolete directory ownership.
- Add an unrelated child after planning an empty directory removal. Verify the failed removal preserves the child and releases the directory.

- Create two missing directories beneath an existing unmanaged parent, then copy two files. Stop after each commit in separate runs. Reopen the ledger and verify exactly the completed operations are recorded. Replan and finish without repeating completed work.
- Fail the next directory creation. Verify earlier commits survive, the failed directory has no record and unattempted paths retain their previous ownership.
- Stop after a replacement, deletion, adoption or explicit skip. Verify each change is durable before the next operation starts.
- Remove the mapping and verify empty owned directories are removed deepest first. Preserve the unmanaged parent. Repeat with an unrelated file inside an obsolete directory and verify the directory survives and becomes unmanaged.
- Fail the ledger commit after a successful file copy. Verify execution stops and reports the affected path. Simulate a crash at the same boundary and verify the unrecorded file conflicts on retry.
- Run a dry run without an existing ledger. Verify no database, directories or other files are created.

## Ledger upgrade

- Start with a v0.1.0 `state.db`. Preview and cancel a run without renaming it. Complete a sync and verify `ledger.db` retains all ownership records.
- If both names exist or a sidecar has no matching database, stop before deployment even with `--force`.

## Staging and JSON previews

- Compare plans for `{"src": "shared/git"}` and `{"src": "shared/git", "dest": "."}` in separate runs. Both must map `shared/git/.gitconfig` to `<home>/.gitconfig` with and without `--home`.
- Set `$HOME` to one temporary directory and pass a second to `--home`. Give each a distinct valid ledger. Verify the plan uses only the second ledger and resolves relative destinations there. Relative sources still come from the configuration directory.
- Run `--dry-run --json` with a pending creation, a deletion and a conflict. Parse stdout as one JSON document and verify it reports all three paths, proposed actions and the conflict reason. Expect no prompt and no changes in either home.
- Apply the plan with `--home` and verify only the selected home and its `.local/state/dotsync/` change. Omit `--home` on a subsequent preview and verify it uses the first ledger again.

## Filename identity

- Compare the default collision check for `Upper` and `upper` against the temporary home’s actual lookup behavior. Verify explicit overrides still work.
- Install `café`, then change the source spelling from composed to decomposed Unicode. On a normalization-insensitive home, expect a single `KEEP` for that path. On a byte-sensitive home, expect distinct paths. Verify the desired file survives and the next sync is clean in all three conflict modes.

## Additional checks

- Reject zero or multiple configuration operands before any writes.
- Make two active mappings produce the same destination. Reject both mapping orders, even with `--force`. Test differently cased names under both filesystem policies.
- Remove the desired mapping after skipping an identical-file conflict. Verify the unmanaged file survives. Repeat after approved or forced adoption and verify the unchanged file is deleted.
- Verify that a failed copy never records the desired version as installed.
- Reject a missing active source, a corrupt ledger, an unsupported version or duplicate keys before scheduling destructive changes.
- Change a mapping’s `dest` and verify that the old destination is checked for local edits independently of the new copy.
- Reopen the ledger and rebuild keys from absolute paths. Changing discovery order must preserve the same ownership records.
- Rehearse [migration from Stow](design.md#migration-from-stow) in a disposable home. Compare regular-file destinations, account for skipped source symlinks and verify that editing a deployed file leaves the checkout untouched.

## Distribution checks

- Build all three [target binaries](design.md#cross-compilation-and-distribution) from a clean checkout and verify the OS and architecture embedded in each artifact with `go version -m`.
- Stage the binaries in a disposable dotfiles checkout. On each matching platform, run `--version` and a JSON dry run through the launcher without Go on the runtime path. Verify argument forwarding and exit status.
- Test a missing binary and an unsupported platform. Both should fail before touching the home or ledger.

## Linux arm64 runtime check

The 29 Go tests passed on Ubuntu 26.04.1 arm64 under OrbStack, using disposable homes on Btrfs. The standalone binary preserved distinct `Tool` and `tool` names, produced independent copies with modes `0555`, `0444` and `0400`, and rejected a second writer while the first was awaiting confirmation.

In a separate test, send `SIGKILL` during a 200-file addition to a home with three owned files. Inspect the next run for unrecorded files and temporary names. The exact interruption point varies.

Before centralized staging, 50 new files were visible and a rollback journal remained. A `--lazy` retry copied 150 files and skipped one unrecorded file. The preview identified that file as an identical unmanaged copy. After approved adoption, all 203 files matched, SQLite passed `integrity_check` and the next sync reported no changes. One untracked `.dotsync-*` staging name remained. Do not assume a clean repeat proves that no staging files survived a crash.

With private staging, interrupt a 64 MiB replacement after `tmp/pending` becomes nonempty. Verify the original destination is intact, a dry run preserves the partial copy, and the next write run cleans the staging slot and installs the complete replacement. Verify the repeat sync is clean. On Linux, also test a conversion using a separate staging filesystem and confirm the destination directory survives the error.
