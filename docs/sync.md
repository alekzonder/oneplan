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

Use `pull` to read remote changes. Use `push` to send edits to existing
tasks. **Running sync automatically writes to the remote system.** It
pulls and then pushes independent changes. For a review step, run
`pull`, inspect `diff`, then use `push`. The diff uses the last available
snapshot. A task that leaves a query remains linked while accessible.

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
`pull` for read-only refresh and reserve `publish` and `sync` for
authorized writes.
