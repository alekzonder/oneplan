---
title: Workspace and recovery
---

## Read the built-in guide

Run `oneplan guide` from any directory for a Markdown walkthrough of
local planning, task dependencies and synchronization. It works offline
without a workspace or module. The CLI embeds the body of the
[OnePlan skill](https://github.com/alekzonder/oneplan/blob/main/skills/oneplan/SKILL.md)
at build time, so the guide matches your installed version.

## Start a plan

Run `oneplan init` in a new empty directory. Version 0.4.0 has no
migration from older plans. Leave those workspaces in place. Commands
search upward for the nearest regular `oneplan.yaml`, so you can work
from any task directory. Repeating initialization preserves your settings.

| Path | Contents |
| --- | --- |
| `oneplan.yaml` | One module name and its parameters, including selection queries |
| `projects/` | Project directories and their descendants |
| `tasks/` | Standalone tasks and their descendants |
| `unresolved/` | Active branches under unavailable parent keys |
| `ideas/` | Free-form notes outside the task list |
| `completed/` | Finished and cancelled work by year |
| `.oneplan/state/` | Agreed values, file bindings, pending publication and reordering |
| `.oneplan/cache/` | Rebuildable data including the last complete snapshot |

Initialization adds the service directory to Git ignores and preserves
existing rules. Keep credentials in the environment and use variable
references in [Tracker configuration](/tracker). Review documents,
settings and notes for sensitive content before committing. After a
clone, [rebuild the baseline](/sync) before pushing.

For VS Code, initialization sets `"explorer.sortOrder": "mixed"` in
`.vscode/settings.json` if it can create the file. Add the setting yourself
if the file already exists. This interleaves files and folders by name.

## Read the tree

This sample project contains a story, two tasks and a design note.
The backup task has its own sequence.

```console
$ find projects tasks -type f | sort
projects/0001-payment-refunds-ez4l/0000-project.md
projects/0001-payment-refunds-ez4l/0001-refund-api-4m4f/0000-story.md
projects/0001-payment-refunds-ez4l/0001-refund-api-4m4f/0001-implement-refunds-n5uy.md
projects/0001-payment-refunds-ez4l/0001-refund-api-4m4f/0002-test-refunds-h6pr.md
projects/0001-payment-refunds-ez4l/0001-refund-api-4m4f/docs/api-design.md
tasks/0001-restore-a-backup-hr53.md
```

Each document has a permanent short `id`. Publishing adds a `key`
and keeps the ID. Use either for task arguments, including both ends
of a dependency and the sibling named by `move`. Paths cannot identify
tasks. A draft can be published only by ID.

A project always has a directory. A task, bug, story or epic starts as
a file. Adding its first child or running `oneplan expand <id>` creates
a directory with a `0000-<type>.md` document. Its position is on the
directory. It stays expanded after the last child leaves. Put notes
and attachments in a `docs/` subdirectory of the owner. Oneplan moves
them with the owner and skips them when reading tasks.

## Edit a document

The second task in the story depends on the first.

```markdown
---
depends_on:
    - n5uy
id: h6pr
importance: 2
parent: 4m4f
planning_status: ready
slug: test-refunds
status: open
title: Test refunds
type: task
---

Check that retrying a request refunds the payment only once.
```

Edit the description below the YAML. Keep `id` and any `key` intact.
Use `parent` for hierarchy and `depends_on` for blockers. Each link
accepts an ID or a key. Changing a filename alone cannot change a parent.
A parent known only to the snapshot can leave a branch under `tasks/`
with a warning until its document is available.

If Tracker explicitly returns 403 or 404 for a parent, Oneplan keeps
the link and places active children under `unresolved/<key>/`. The branch
returns when access is restored. An inaccessible blocker leaves the path
unchanged. Both block dependent work. Inspect `oneplan check` or
`oneplan explain <id>`. An unknown local ID remains a validation error.

Use `--slug` on create or update to give the path a short English name.
Otherwise Oneplan derives it from the title, using hyphens and
transliterating Russian. Supply a slug if no usable characters remain.
Changing the title preserves the slug. Keep path separators out of slugs.

## Change the order

Each working Tracker project has one document in
`projects/<slug>-<id>/0000-project.md`. Its stable key is `project:<number>`.
The directory initially has no number and the document has no
`importance`. Use `oneplan move project:20 --first` or the short ID to
number the projects from 1. Commit the Markdown and the accompanying
`docs/` files to keep positions, IDs and notes across fresh checkouts.
A pull refreshes the title and status. Moving this document stays local
and leaves ticket scores alone.

Use `oneplan update QA-1 --as-project` to group a root ticket and its
children as a project. The local YAML marker `as_project: true` survives
publication. The ticket keeps its own synchronized importance.
Use `oneplan update QA-1 --as-project=false` to remove the marker.
A previously imported project document stays on disk with its notes
when you later designate it as personal. It has no place in the plan.

Active siblings have consecutive `importance` values starting at 1.
Root projects and standalone tasks have separate sequences. Numbers use
at least four digits, widening together once a group exceeds 9,999 entries.

- Create without a position to append. Use `--importance 1` to insert
  first. A position beyond the end appends.
- Use `oneplan move <id> --first`, `--last`, `--before <sibling>` or
  `--after <sibling>`. Use `oneplan update <id> --parent <parent>` to
  change branches.
- In YAML, change just the task you want to move. For example, changing
  the third position to 1 moves it ahead of the first two tasks.

CLI edits organize the tree automatically. After direct edits, run
`oneplan check` and `oneplan organize --dry-run` to inspect discrepancies
and proposed changes. Apply with `oneplan organize`. Repeating it on an
unchanged tree does nothing. Resolve duplicate IDs, broken links, cycles
and file collisions before retrying. Review [synchronization](/sync)
before changing the order of published tasks.

## Find completed work

[Finishing or cancelling](/planning) moves the document into
`completed/<year>/` under its ancestor names without active position
prefixes. The year comes from `completed_at` in UTC. Oneplan uses a
provider timestamp when available and otherwise records when it first
observes completion. Within each group, completion time determines order,
with ID breaking ties. Different years can hold different parts of a
branch. Active children of a closed parent keep their place under its
directory. The parent document appears only in the archive.

## Recover a plan

- **Deleted draft or unsent changes.** Restore the file from Git or a
  backup. A snapshot cannot recover text that only existed locally.
- **Missing published file.** Run `oneplan pull` with access to the
  original task. Removing a file never requests remote deletion.
- **Missing snapshot.** Run `oneplan pull` before using the published
  queue. Preserve `.oneplan/state/` for the next comparison.
- **Missing baseline or interrupted publication.** Preserve a copy of the
  workspace. Inspect the remote card and `oneplan status` before retrying.
  Follow [synchronization and recovery](/sync) to reconcile differences.
- **Workspace busy.** Wait for the active writer to finish. Deleting a
  lock file while another command runs could allow conflicting writes.
