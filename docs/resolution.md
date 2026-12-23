---
layout: default
title: Resolving conflicts · dotsync
---

# Resolving conflicts

Use this workflow when a strict install stops. Inspect the whole plan, decide what to keep for each path, then preview the entire deployment again. Start with read-only commands. Get the user's decision when the intended contents or the consequences of deletion are unclear.

## 1. Capture the plan

Run from the checkout. Use the same `--home`, checkout and tag selection as the intended installation. If the config declares `tags_file`, omit `--tags`. A different selection can propose deletions.

```sh
dotsync install -n --json
```

Capture stdout, stderr and the exit status separately. This preview exits 0 with no unresolved conflicts, 2 with conflicts, or 1 on error. **Exit 0 can still include copies, replacements, deletions and pending overrides.** On error, read stderr first. Invalid configuration, for example, can stop planning before JSON exists.

For a compact view, apply this jq filter to the JSON array. It includes pending approvals and planned removals so they stay visible even when strict mode would proceed.

```jq
.[] | select((.conflicts | length) > 0 or .action == "DELETE")
| {path, action, conflicts, source_changed, destination_changed, override}
```

Use the [JSON fields](cli.md#json-output) for decisions. The singular `conflict` string is for people. An absent `override` means there is no matching approval. A matching approval keeps the original reasons in `conflicts`.

## 2. Identify what changed

Compare each side with `owned`, the last deployment. `desired` includes the selected source path and permissions after applying `readonly`. `actual` describes the destination. A missing object has an empty `kind`. JSON modes are numeric, so decimal 420 means octal 0644.

| Source changed | Destination changed | What to investigate |
| --- | --- | --- |
| false | false | Usually `KEEP`. Check for access or parent blockers. |
| true | false | Incoming change. Review removals, tag selection and moved mappings. |
| false | true | Local change. Decide whether to keep it. A missing destination normally produces `COPY`. |
| true | true | Compare both changes. `FAST-FORWARD` means the desired and installed files already agree. |
| null | null | Usually no ledger baseline. Check `owned.kind`, the proposed action and any blocker. |

A null flag means the comparison is unavailable. Local reports and uninstall do not inspect the source. A blocked parent can hide the destination. Never treat null as false.

```sh
dotsync status --json
dotsync diff --json
dotsync install --source-diff --json
```

`status` lists managed paths. `diff` compares deployed bytes with local bytes. `install --source-diff` compares the same deployed bytes with the selected sources. Use the same tags and checkout as the preview. Only the install plan shows how the two sides reconcile. These read-only reports exit 2 on differences. Diffs may contain secrets. Keep them local and inspect only the relevant entries. For missing or abbreviated diffs, check object types, digests, modes and `detail`.

## 3. Choose a resolution per file

Use the absolute destination from `path`. Each file command supports `-n` for preview. Run only the operation that matches the decision.

| Finding or intent | Next step |
| --- | --- |
| `BLOCK` or `CONFLICT` action | Investigate the parent, access, directory contents or object type first. Neither force nor override bypasses a blocker. |
| `unmanaged` | Compare the existing file with the proposed source. Preserve anything needed before replacement. An identical file with matching permissions becomes managed automatically. |
| Keep local edits in the checkout | Preview `dotsync adopt -n "$path"`. Verify the recorded source, then use `dotsync adopt "$path"` and review the source diff. |
| Both sides edited | Merge deliberately. Review the combined content and deployed mode. If both sides now agree, install will fast-forward. |
| Discard local edits | `dotsync restore "$path"` restores the last deployed contents and mode. A subsequent install may apply newer source changes. |
| Keep only the local contents | `dotsync restore --mode "$path"` restores the recorded mode. Review any remaining content change. |
| Keep only the local mode | `dotsync restore --content "$path"` restores the recorded bytes. Review any remaining mode change. |
| Allow the next install to overwrite local changes | `dotsync override "$path"` approves the observed local state once. Source and tag changes can switch a replacement to a deletion. Verify the action with `install -n`. |
| Keep an obsolete file outside dotsync | `dotsync forget "$path"` removes ownership and the snapshot. Confirm the file is no longer requested. |
| `FAST-FORWARD` | Review ownership. Installing records the matching file without rewriting it. It then becomes eligible for cleanup. |

**Adoption uses the recorded source path**, even if mappings have moved. Compare `owned.source` with `desired.source` before writing. Other destinations can share that source. If source contents diverged, review or merge them before considering `adopt --force`. It overwrites the existing source contents. Never use a blanket `install --force` to resolve a single path.

## 4. Example with a read-only mapping

Suppose the ledger has A at 0444. The source still contains A at 0644 and the deployed copy now contains B at 0644. The user wants B in the checkout and the deployed copy should remain read-only.

```sh
path="$HOME/.zshrc"
dotsync adopt -n "$path"
dotsync adopt "$path"
git diff
dotsync install -n --json
```

After adoption, both sides contain B. The conflict can still list `content` and `mode` because both differ from the ledger. Compare `actual.digest` with `desired.digest` to confirm that the contents now agree. Verify that the recorded mode is still the desired mode, then run the following.

```sh
dotsync restore --mode "$path"
dotsync install -n --json
```

Expect `FAST-FORWARD`. A full restore at this point would discard the local edit.

## 5. Verify and apply

Inspect `dotsync override --list` and remove any unwanted approval with `dotsync override --clear "$path"`. Review the full preview again, including deletions and changes to other paths. Only apply the deployment when authorized.

```sh
dotsync install
dotsync status --json
dotsync install -n --json
```

Check for a clean status and no unexpected actions in the final preview. If execution failed, inspect stderr and any JSON `result` and `error` fields. An aborted plan wrote nothing. A failed operation can leave earlier changes in place. Rebuild the plan before retrying.
