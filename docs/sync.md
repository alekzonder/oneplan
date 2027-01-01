---
title: Synchronization and recovery
---

## Daily workflow

```bash
oneplan pull
oneplan status
oneplan list
oneplan diff
```

Use `status` for a summary of changed fields, pending publications and
local drafts. Use `diff` to compare each changed field with its base.
Conflicts show the base, local and remote values. Drafts appear as a
count in the diff because they require explicit publication.

Set [the queue and credentials](/tracker) before publication. Set `EDITOR`
to an executable to use `oneplan edit <id>`, or edit documents in place
and run `oneplan organize`. Publish parents and required local dependencies
first. Run `oneplan publish <id>` once for each draft you want to share.
Publication adds a key and preserves the ID. Oneplan translates references
to external keys before sending links. Unpublished targets block the write.
The ID, slug and planning status stay local.

Use `pull` to refresh the snapshot. A task that leaves a query stays
linked while accessible. `diff` uses the last available snapshot.

## Choose what to send

```sh
oneplan diff SHOP-42 SHOP-43
oneplan push SHOP-42 SHOP-43
oneplan sync --tree SHOP-42
```

A list selects exactly those IDs or keys. Without arguments the scope is
the whole workspace. A tree includes the root and descendants in either
the local tree or the last snapshot. Moving a task makes it visible from
both branches. The scope limits writes. A sync still refreshes the whole
snapshot first.

- `push` sends the current changes immediately. It needs no previous diff.
- `sync` pulls and previews changes. In a terminal it asks
  `Push changes? [y/N]`. Enter, EOF and a negative reply leave the
  preview unsent. Redirecting input or output or using `--json` disables the prompt.
- `sync --yes` or `sync -y` authorizes sending after the pull even in scripts.
  A second invocation recalculates the changes. No preview is stored.
- If the selection or data changes during confirmation, review the new
  preview before trying again. Always check the exit code.
- A tree with inaccessible descendants stops the operation. Only
  `--skip-unavailable` permits skipping those branches, which are listed
  in the output. This also applies to project commands. `--yes` alone
  never permits a skip.

When moving a dependency between tasks, select both ends of the transfer.
If SHOP-42 drops a blocker that SHOP-43 needs to add, `push SHOP-42`
stops before writing. Select both to confirm the new link first.

For a reorder the preview identifies extra siblings and sends only their
necessary importance updates. Independent moves stay pending. An ambiguous
partial reorder requires selecting the affected tasks together.

Send a parent change separately before reordering its new siblings.
Equal external scores are allowed until you move tasks. Use `oneplan check`
to see affected siblings. If a selected move needs duplicate, missing or
invalid scores, Oneplan keeps the local order and stops the entire send
before writing anything, even with `--yes`. Fix the scores in Tracker,
pull and inspect the new diff. You can still push an independent selection.
The JSON field `order_diagnostics` includes the group, affected keys, local
positions, external values and whether an order change is pending.

## Edit project membership

Starting with 0.5 use `task project` in place of the old `project` group.
Each command accepts a task ID or key. Use `--tree` to include descendants.

```sh
oneplan task project list SHOP-42
oneplan task project set SHOP-42 10
oneplan task project add SHOP-42 20 --secondary --tree
oneplan diff --tree SHOP-42
```

Set replaces the primary. The previous primary leaves the set. Other
secondary projects stay in place, except that a promoted project appears
only once. Use `remove SHOP-42 20 --secondary` under the same command group
to remove a secondary. Use `oneplan task project remove SHOP-42 10` to clear
a matching primary without promoting a secondary. A module may refuse to
publish the proposed roles. Repeating an edit is harmless. Drafts are skipped.

To include a branch in your personal project, use
`oneplan task project add SHOP-42 99 --secondary --tree` with your own
project number. Review `oneplan diff --tree SHOP-42`. Configuring
`planning.personal_project` alone never changes membership.

For a single issue without children, `oneplan task project demote SHOP-42 10`
moves project 10 from primary to secondary in the local plan. Inspect
`oneplan diff SHOP-42` and use `oneplan push SHOP-42` to send the change.
Tracker v3 receives both roles in one versioned request. Keep all existing
secondary projects unchanged. See [Tracker limits](/tracker).

Review the local changes and use `push` or confirm a sync to share them.
The published queue uses confirmed roles until the server accepts the edit.
Definitively rejected project edits stay pending and independent jobs can
continue. Review the error report and pull before retrying an uncertain
write or a partially applied group.

The local YAML below describes direct membership in two projects.

```yaml
projects:
  primary: 10
  secondary: [20]
```

Review [Tracker limitations](/tracker) before changing a primary project
on a parent task. A module can reject an unsafe operation.

## Merge fields and links

Oneplan compares each value with its last agreed base. Different fields
can change on both sides. A conflicting field blocks the task until
you inspect both versions with `oneplan diff` and choose one.

```bash
oneplan resolve SHOP-42 title remote
oneplan resolve SHOP-42 description local
oneplan push
```

For a manual merge, edit the file before choosing local. If the
remote value changed again, pull and review the new conflict.
Keep the remote value for read-only fields. A changed description or
title can need another review even if the task was already marked ready.
Confirm the evaluation with `oneplan update SHOP-42 --planning-status ready`.

To clear a parent, use `oneplan update SHOP-42 --parent ''`.
Published execution status always comes from the provider. Use
`oneplan check` to find local discrepancies.

An absent `depends_on` leaves dependencies alone. An empty list
removes previously known dependencies. Concurrent additions are preserved.
Oneplan adds replacement links before removing old ones and stops removals
if the earlier steps fail. Multiple writes can succeed independently.
If reparenting would temporarily create a cycle, move the old child first
and push that change separately.
Pull again and inspect remaining differences after a partial operation.

## Share order safely

Importing, renumbering and archiving tasks can change local positions
without generating remote edits. An explicit `move`, an update with
`--importance` or a change to the YAML position requests a reorder.
After a manual edit, run `oneplan organize`. Oneplan keeps the request in
`.oneplan/state/` until it can reconcile it.

Review `oneplan diff` for each affected issue and its proposed external
value. Oneplan reuses the visible siblings’ occupied values in the order
declared by the module. It checks selection and values again before writing.
If a safe mapping is unavailable, for example because values repeat or
the module cannot guarantee independent writes, inspect the diagnostic
in the diff. The local order remains available.

Concurrent changes to a group can conflict. Inspect the group, then use
`oneplan resolve SHOP-42 importance local` to keep local order or substitute
`remote` to follow the provider. Review the resulting diff before pushing.

## After a Git clone

Set credentials and run `oneplan pull` before sending edits. A checkout
without `.oneplan/state/` has no agreed base. Matching values establish
the base. For order, Oneplan compares relative order among common
siblings. Review disagreements with `oneplan diff` and explicitly choose
a side. A document with a key already identifies an existing issue.

## Recover a publication

If creation times out, check `oneplan status` and inspect the remote queue
before any new publication. Keep the original document and ID.
Once you confirm the created key and matching title, run
`oneplan recover <id> SHOP-42`. If pull already imported
a separate file for the same key, back up both files and move the duplicate
outside the workspace before recovery. If interrupted after the key
was saved, repeat the same recovery command. Recovery links the local file
without sending edits. Review `oneplan diff` before pushing.

If you have verified that no issue was created and no key was returned,
run `oneplan recover <id> --not-created` to clear the
pending attempt. Publish again explicitly when ready. An incorrect
confirmation can create a duplicate on retry. Never assume a failed lookup
proves creation failed. Preserve the workspace and investigate an unknown
outcome before clearing any state. Use [workspace recovery](/workspace)
for lost files or snapshots.

## Automation

Run `oneplan status --json`, `oneplan ready --json` and
`oneplan explain SHOP-42 --json` for structured output. Check exit status
and snapshot time before assigning work. A nonzero exit can mean some
tasks succeeded while others need review. A planning agent should run
`pull` for read-only refresh and reserve `publish`, `push` and `sync --yes` for
authorized writes.
