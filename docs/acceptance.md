# Acceptance scenarios

Proposed tests for regular files. Use a temporary checkout, installation root and manifest. Run the merge and decision tests separately with in-memory fixtures.

| Scenario | Default outcome | Forced outcome |
| --- | --- | --- |
| First install into an empty target | Copy and record | Same |
| Repeat with unchanged files | No writes | Same |
| Unowned file at a desired path, different contents | Conflict | Replace and record |
| Source changed, installed file matches last install | Replace and record | Same |
| Owned file missing, still desired | Restore | Same |
| Owned file locally edited, desired version differs from disk | Conflict | Replace and record |
| Source removed, installed file unchanged | Delete and forget | Same |
| Source removed, installed file locally edited | Conflict | Delete and forget |
| Source and installed file both gone | Forget | Same |
| Unrelated file next to a stale owned file | Leave unrelated file alone | Same |

Also test switching mac to orb with a shared destination, moving ownership to a dedicated git package, rejecting duplicate destinations, and matching differently cased names under both filesystem policies. Verify that a failed copy never records the desired version as installed.

Force applies only to targeted file conflicts. Never recursively delete a destination directory. A dry run should leave both the filesystem and manifest unchanged.

## Additional checks

- With no tags, select only unconditional packages. With `--tags orb,dev`, include packages tagged with either value exactly once.
- Reject a missing active source, a corrupt manifest, an unsupported version or duplicate keys before scheduling destructive changes.
- Change a package target and verify that the old destination is checked for local edits independently of the new copy.
- Round-trip the JSON snapshot and rebuild keys from absolute paths. Changing discovery order must leave serialized file order unchanged.
- Simulate failure before the final rename. Verify the previous manifest remains readable and identify any files already changed on disk.
- Rehearse [migration from Stow](design.md#migration-from-stow) in a disposable home. Compare destination sets and verify that editing a deployed file leaves the checkout untouched.
