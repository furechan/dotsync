# Acceptance scenarios

Start with table-driven Go tests for the in-memory merge and file decisions. Then test discovery, manifest loading and destination inspection with a temporary checkout, home and manifest. Verify that dry runs leave the home and manifest unchanged before implementing writes.

| Scenario | Plan before conflict resolution | Approved or forced outcome |
| --- | --- | --- |
| First install into an empty target | Copy and record | Same |
| Repeat with unchanged files | No writes | Same |
| Unowned file matches desired contents and mode | Conflict | Record ownership without copying |
| Retry after first copy succeeded but manifest was never published | Conflict | Record ownership without copying |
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

1. Install with `readonly` omitted, then enable it without changing the source files. Verify the deployed modes and the manifest agree with the table. Check that source and existing directory permissions stay unchanged.
2. Repeat with `readonly` enabled. Expect no conflicts or writes.
3. Set `readonly` to `false`. Verify the copies and manifest return to the source modes, including the originally read-only file.

## Conflict modes

Use a single plan containing a safe creation, an unmanaged identical file, a locally edited file due for replacement and a locally edited file due for deletion.

- **Interactive (default)** — Ask about each conflict. Approve adoption and replacement, decline deletion. Verify the safe creation and approved actions succeed and the declined file stays on disk but disappears from the manifest.
- **`--lazy`** — Apply the safe creation without prompting. Leave all three conflicting files untouched. Verify the new manifest contains only the safe creation.
- **`--force`** — Apply the safe creation and all three proposed actions without prompting. Verify adoption leaves the identical file untouched.

Force applies only to targeted file conflicts. Never recursively delete a destination directory. A dry run should leave both the filesystem and manifest unchanged.

## Ownership after a skip

Install two files, edit one locally and leave the other unchanged. Run again with the same sources. Test both declining replacement interactively and using `--lazy`.

1. Verify neither file was rewritten. The new manifest contains only the unchanged file.
2. Repeat with the edited path still desired. Expect an unmanaged-file conflict. Skip again.
3. Drop the edited path from the configuration. Verify dotsync plans no action for it, even with `--force`.
4. Repeat from the initial installation with a dry run only. Verify the preview leaves both ownership entries intact.

## Base and extras

Use the [example mappings](design.md#base-installation-and-extras) with one distinct file per source. Run these steps in sequence against the same installation.

| Arguments | Expected result |
| --- | --- |
| `dotsync.json` | Install Git and Zsh only |
| `--tags mac,sops dotsync.json` | Add iTerm and SOPS, keep the base |
| `--dry-run --tags mac dotsync.json` | Preview deletion of the SOPS file, leave files and manifest unchanged |
| `--tags mac dotsync.json` | Delete the unchanged SOPS file and forget it |
| `--tags orb,ec2 dotsync.json` | Remove the unchanged iTerm file and install tmux once |
| `--tags orb dotsync.json` | Keep tmux through the remaining match, no writes |
| `dotsync.json` | Remove the unchanged tmux file, keep the base |

## Staging and JSON previews

- Compare plans for `{"src": "shared/git"}` and `{"src": "shared/git", "dest": "."}` in separate runs. Both must map `shared/git/.gitconfig` to `<home>/.gitconfig` with and without `--home`.
- Set `$HOME` to one temporary directory and pass a second to `--home`. Give each a distinct valid manifest. Verify the plan uses only the second inventory and resolves relative destinations there. Relative sources still come from the configuration directory.
- Run `--dry-run --json` with a pending creation, a deletion and a conflict. Parse stdout as one JSON document and verify it reports all three paths, proposed actions and the conflict reason. Expect no prompt and no changes in either home.
- Apply the plan with `--home` and verify only the selected home and its `.local/state/dotsync/manifest.json` change. Omit `--home` on a subsequent preview and verify it uses the first inventory again.

## Additional checks

- Reject zero or multiple configuration operands before any writes.
- Make two active mappings produce the same destination. Reject both mapping orders, even with `--force`. Test differently cased names under both filesystem policies.
- Remove the desired mapping after skipping an identical-file conflict. Verify the unmanaged file survives. Repeat after approved or forced adoption and verify the unchanged file is deleted.
- Verify that a failed copy never records the desired version as installed.
- Reject a missing active source, a corrupt manifest, an unsupported version or duplicate keys before scheduling destructive changes.
- Change a mapping’s `dest` and verify that the old destination is checked for local edits independently of the new copy.
- Round-trip the JSON snapshot and rebuild keys from absolute paths. Changing discovery order must leave serialized file order unchanged.
- Simulate failure before the final rename. Verify the previous manifest remains readable and identify any files already changed on disk.
- Rehearse [migration from Stow](design.md#migration-from-stow) in a disposable home. Compare destination sets and verify that editing a deployed file leaves the checkout untouched.
