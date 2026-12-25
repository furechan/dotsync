---
layout: default
title: Resolving conflicts · dotsync
---

# Resolving conflicts

A strict install that stops at a conflict has written nothing. First check which version you want to keep. Run these from your checkout with the same home and tag selection you used for the install.

```sh
dotsync diff
dotsync diff --source
dotsync install -n
```

The first diff shows your local edits. The second shows incoming changes. Both start from the last installed version. The preview shows what would happen if you approved the change. **Look for `REPLACE` or `DELETE` before approving anything.**

## Keep a local edit

Suppose you added `editor = vim` to the installed `.gitconfig` and want that setting on your other machines. First check where `adopt` would write. It uses the source path from the last install, even if you have moved the mapping since then.

```sh
dotsync adopt -n ~/.gitconfig
```

If the source path is correct, copy your edit into the checkout and review it.

```sh
dotsync adopt ~/.gitconfig
git diff
dotsync install -n
```

If the contents and permissions now agree, expect `FAST-FORWARD`. The next install records the new version without rewriting your file. Adopt itself leaves the ledger unchanged.

## Choose another outcome

Each file command below supports `-n` for a preview. Substitute the destination shown in your plan.

| What you want | What to do |
| --- | --- |
| Discard local edits and return to the last install | `dotsync restore ~/.gitconfig` restores contents and permissions. A later install may bring newer changes. |
| Keep the contents and reset permissions | `dotsync restore --mode ~/.gitconfig` |
| Keep the permissions and reset contents | `dotsync restore --content ~/.gitconfig` |
| Let the next install replace or delete this file once | `dotsync override ~/.gitconfig` then check `dotsync install -n`. The approval can still apply if you change tags or sources. |
| Keep an obsolete file outside dotsync | `dotsync forget ~/.gitconfig` drops the snapshot. Remove it from the selection too, or the next install will request it again. |
| Review several conflicts in one pass | `dotsync install -i` asks about each one before writing. Press Enter to skip a file. |

**If both sides changed**, merge the edits manually. `adopt --force` overwrites divergent source contents. `install --force` approves all resolvable conflicts, including deletions.

**If the file was read-only**, adopting your edits can leave a permission conflict. Check whether the last installed permissions are still correct. If they are, use `restore --mode` to keep the new contents.

## Resolve a blocked path

For an unmanaged file, compare the existing copy with the proposed source and save anything you need before approving replacement. An exact match, including permissions, becomes managed on install and can be removed later.

For a blocker, inspect the parent directories first. A linked parent, insufficient access or a nonempty directory in the way of a file can [stop every mode](behavior.md#what-stops-a-sync). Fix the underlying problem and preview again.

## Verify the result

Check `dotsync override --list` for pending approvals. Revoke an unwanted one with `dotsync override --clear ~/.gitconfig`. Preview the full selection again, including deletions. When the plan looks right, run the install with the same arguments and check `dotsync status`.

If execution failed after it started, some changes may already be in place. [Preview again before retrying](cli.md#recovery).

## Diagnose conflicts with JSON

For scripts and agents, start with `dotsync install -n --json`. Capture stdout, stderr and exit status separately. Exit `2` means the preview found conflicts. Exit `1` can mean planning failed before producing JSON. Exit `0` can still include deletions and pending approvals.

Apply this jq filter to the plan to see conflicts and deletions.

```jq
.[] | select((.conflicts | length) > 0 or .action == "DELETE")
| {path, action, conflicts, source_changed, destination_changed, override}
```

Use the [JSON fields](cli.md#json-output) for decisions. The singular `conflict` string is for people. An absent `override` means there is no matching approval. A matching approval keeps the original reasons in `conflicts`.

Compare each side with `owned`, the last deployment. `desired` includes the selected source path and permissions after applying `readonly`. `actual` describes the destination. A missing object has an empty `kind`. JSON modes are numeric, so decimal 420 means octal 0644.

| Source changed | Destination changed | What to investigate |
| --- | --- | --- |
| false | false | Usually `KEEP`. Check for access or parent blockers. |
| true | false | Incoming change. Review removals, tag selection and moved mappings. |
| false | true | Local change. Decide whether to keep it. A missing destination normally produces `COPY`. |
| true | true | Compare both changes. `FAST-FORWARD` means the desired and installed files already agree. |
| null | null | Usually no ledger baseline. Check `owned.kind`, the proposed action and any blocker. |

A null flag means the comparison is unavailable. Local reports and uninstall do not inspect the source. A blocked parent can hide the destination. Never treat null as false.

Inspect `dotsync diff --json` and `dotsync diff --source --json` locally. Diffs may contain secrets. When a hunk is missing, check the digests, modes, types and `detail`. Before adopting, compare `owned.source` with `desired.source`. Ask the user before writing if the intended contents or consequences of deletion are unclear.
