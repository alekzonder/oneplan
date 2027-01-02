---
name: oneplan
description: Use the OnePlan CLI to inspect a Markdown plan, choose ready work, edit tasks and dependencies, or synchronize selected changes with a task tracker.
---

# OnePlan guide

OnePlan keeps a plan in Markdown. You can work offline, then synchronize
selected tasks with a configured module. Use `oneplan <command> --help`
for the flags supported by the installed version.

## Find the plan

Run commands inside the intended workspace. OnePlan looks up the directory
tree for the nearest `oneplan.yaml`. Start an existing plan with a read.

```sh
oneplan list --roots
oneplan tree
oneplan status
```

Use `oneplan init` only when creating a new plan in an empty directory.
Local work needs no Tracker account. Keep Markdown in `projects/` and
`tasks/`, free-form notes in `ideas/`, and finished work in `completed/`.
OnePlan manages the synchronization state and snapshot in `.oneplan/`.

Use the short local ID or an external key such as `SHOP-42` to refer to
a task. Paths change as tasks move. In JSON, a draft has a local `id`
and a null `key`. A related issue without a local document can have a
key and a null ID. Use actual values from the plan in the examples below.

## Choose work

```sh
oneplan ready --limit 5 --json
oneplan show SHOP-42
oneplan explain SHOP-42
oneplan blocked
oneplan graph SHOP-42
```

Read `snapshot` for freshness and `tasks` for ordered results.
Use `explain` with the same filters as `ready` to investigate an exclusion.
Check `reasons` and `warnings` before proposing changes. The graph shows
dependencies. A graph stage alone does not establish readiness.

An open leaf needs a local assessment of `planning_status: ready` and
no unresolved blockers. Published work must also be in the selection,
verified, free of conflicts and unassigned or assigned to you.
An open story still blocks dependent work after its children finish.
Paused, cancelled and inaccessible blockers do not count as successful.

Choose the view that matches the question.

- `oneplan ready --all` includes local drafts and pending edits.
- `oneplan ready --published` uses the last complete snapshot for ticket
  status, assignment, links and membership, plus local planning assessments.
- `oneplan ready --project 42` requires direct primary or secondary
  membership in project 42. A parent's membership alone does not qualify.
- `oneplan list --published --status review` finds a specific Tracker status.
- `oneplan list --published --status-age-over 24h` finds active tickets in
  their current status for more than 24 hours. Unknown times are excluded.

The configured defaults live under `planning` in `oneplan.yaml`.
On `list`, `--all` includes completed work. In JSON, `status` is the
original status, `state` is normalized and `status_start_time` records
the transition when available.

## Create and edit local work

This example creates three drafts. It uses `jq` to capture the generated
IDs. Without it, read the `id` field of each creation result.

```sh
root=$(oneplan create "Refund API" --as-project --json | jq -er .id)
impl=$(oneplan create "Implement refunds" --parent "$root" --json | jq -er .id)
tests=$(oneplan create "Test refunds" --parent "$root" --json | jq -er .id)
oneplan dep add "$tests" "$impl"
oneplan update "$impl" --planning-status ready
oneplan update "$tests" --planning-status ready
oneplan tree "$root"
oneplan explain "$tests"
```

The first argument to `dep add` waits for the second. Children inherit
their ancestors' blockers. Remove a direct link with `oneplan dep remove`
using the same argument order.

Set planning readiness when the task is specified well enough to start.
For local tasks use `start`, `done`, `cancel` or `reopen` with the task ID.
For example, after finishing the implementation, `oneplan done "$impl"`
clears that blocker. Change published execution status in the tracker.

Edit a document with `oneplan edit "$tests"` or in an editor. Keep the
ID and key intact. Use IDs or keys for `parent` and `depends_on`.
An empty dependency list requests removal of known dependencies.
Check the layout before applying file moves.

```sh
oneplan check
oneplan organize --dry-run
oneplan organize
```

## Group and order branches

Use `oneplan list --projects` for working projects or `oneplan list --roots`
to include standalone branches. Inspect `working_project`, `standalone`
and `path` in JSON. A smaller position comes first at each level.
Sibling positions start at 1. A null project position is unassigned.

- `oneplan move SHOP-42 --before SHOP-43` moves a task among siblings.
  Check the diff for other affected tickets and external importance values.
- `oneplan move project:42 --first` sets the Tracker project's local
  Markdown position. It also affects the published queue.
- `oneplan update SHOP-42 --as-project` groups a root ticket as a project
  while retaining its type, memberships and ticket importance.
  Use `--as-project=false` to remove that marker.

The root's primary project normally groups the branch. A configured
`planning.personal_project` stays out of normal planning views. If it is
primary, a sole secondary supplies the group. With several candidates
or none, the branch stands alone. Inspect exact roles separately.

```sh
oneplan task project list SHOP-42
oneplan task project add SHOP-42 99 --secondary
oneplan diff SHOP-42
```

The last two commands stage and preview membership. Use `--tree` only
when the requested scope includes descendants.

## Connect and refresh

For Tracker, verify the trusted module and API destination before sending
credentials. The generated configuration uses `TRACKER_API_URL` including
the API version, `TRACKER_ORG_ID` and `TRACKER_TOKEN` from the environment.
Keep secrets out of documents, arguments and logs. Inspect `params.queries`
to understand which issues enter the plan.

`oneplan pull` refreshes the snapshot and merges remote changes into
local documents. After cloning a plan, pull before sending edits.
A failed pull leaves the last complete snapshot in place. Check its time.

## Publish a draft or send edits

Creating a remote issue requires an explicit `oneplan publish <id>`
for that draft. Confirm the destination queue and intended publication.
Ordinary push and sync leave drafts local. Deleting a Markdown file
does not request deletion of the remote ticket.

For existing tickets, preview the requested scope. With no selection
the scope is the whole workspace.

```sh
oneplan diff SHOP-42 --json
oneplan diff --tree SHOP-42
```

Choose the individual ticket or the whole branch as requested.
Check added siblings, skipped branches, conflicts and proposed fields.
When transferring a blocker, include both affected tickets.
Only send remote edits within the user's authorization.

- `oneplan push SHOP-42` sends the current scoped changes immediately.
- `oneplan sync SHOP-42` pulls the whole snapshot and previews scoped
  edits. In a terminal it prompts before pushing.
- `oneplan sync SHOP-42 --json` refreshes and previews without prompting
  or pushing. For an authorized unattended send, `oneplan sync SHOP-42 --yes`
  refreshes and recalculates the changes. No earlier preview is saved.

Check the exit code and inspect `oneplan diff SHOP-42` afterwards.
On a conflict, compare both versions before choosing a side with
`oneplan resolve SHOP-42 title local` or the corresponding `remote` command.
Review the resulting diff before sending.

After a partial or uncertain write, check the ticket by key and pull
before retrying. A project filter can omit secondary members.
If publication timed out, inspect `oneplan status` and the remote queue.
Use `oneplan recover <id> <key>` only after identifying the created issue.
Keep an unresolved attempt pending to avoid creating a duplicate.
