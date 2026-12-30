# oneplan

Which tasks can you start today? `oneplan ready` ranks local Markdown
tasks alongside issues from your last [Yandex Tracker](https://tracker.yandex.com/)
snapshot. If a task you expected
is missing, `oneplan explain` tells you what's holding it up. Both commands
work offline.

```console
$ oneplan ready
snapshot 2026-12-30T08:30:00Z
SHOP-43 Count failed payments open planning=ready [ready] [97]
SHOP-44 Document payment errors open planning=ready [ready] [96]

$ oneplan explain SHOP-42
snapshot 2026-12-30T08:30:00Z
SHOP-42 Implement refunds open planning=ready [98] -> SHOP-41 | SHOP-42 waits for SHOP-41 (in_progress)
```

SHOP-42 ranks above both tasks in the queue. Its description is ready,
but the refund API is still in progress. Once SHOP-41 closes and you run
`oneplan pull`, SHOP-42 moves to the front without anyone changing its rank.

## How it works

- **One Markdown file per task.** `oneplan pull` fetches the issues matching
  your queries and writes them to `.oneplan/tasks/`. Edit a file in your
  usual editor. A draft stays local until you publish it. The same file
  then holds its Tracker key and any edits you make later.
- **Readiness and priority are separate.** You decide when a task is
  well specified. Oneplan checks its execution status, assignee, subtasks
  and blockers, including blockers inherited from parents. It ranks the
  remaining tasks by `importance` from the root down. `oneplan graph` shows
  which branches can run in parallel.
- **Changes travel both ways.** `oneplan sync` pulls and then pushes changes
  to published tasks. If you edit the description while a teammate changes
  the priority, both changes survive. If you both rewrite the description,
  Oneplan flags the conflict and continues with independent tasks.
- **Oneplan plans, modules synchronize.** Each workspace uses one module.
  The bundled `oneplan-yandex-tracker` executable talks to Tracker and
  declares which fields it can read and write. The CLI handles Markdown,
  comparisons and planning. Nothing runs in the background.

## Quick start

On Linux or macOS (amd64 or arm64), install the latest
[release](https://github.com/alekzonder/oneplan/releases/latest) and the
bundled Tracker module.

```sh
curl -fsSL https://raw.githubusercontent.com/alekzonder/oneplan/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"

mkdir -p ~/my-plan
cd ~/my-plan
oneplan init
oneplan create "Count failed payments" --importance 97
oneplan show tasks/count-failed-payments.md
```

Each task gets a short ID. Run `oneplan list` to find it, then use
`oneplan update <id> --planning-status ready` to put an unblocked draft
in the local queue. You can work on that draft without an account. To connect Tracker, set
`TRACKER_TOKEN` and `TRACKER_ORG_ID` in your environment using your
[Tracker credentials](https://alekzonder.github.io/oneplan/tracker).
Edit `.oneplan/config.yaml`, replacing `SHOP` with your queue.

```yaml
module: yandex-tracker
params:
  token: ${TRACKER_TOKEN}
  organization: ${TRACKER_ORG_ID}
  queue: SHOP
  queries:
    - 'Queue: SHOP'
```

```sh
# Read from Tracker and pick a task to review.
oneplan pull
oneplan list

# Replace SHOP-42 with a key from your list.
oneplan show SHOP-42
oneplan update SHOP-42 --planning-status ready
oneplan ready
oneplan explain SHOP-42
```

New imports start with `planning_status: unknown`. Your assessment stays
local. When you want to create a Tracker issue from the draft, run
`oneplan publish tasks/count-failed-payments.md`.

**`oneplan sync` writes to Tracker.** To review changes first, run
`oneplan pull`, then `oneplan diff`, then `oneplan push`.

## Documentation

The documentation is published at <https://alekzonder.github.io/oneplan/>.

| Guide | What it covers |
| --- | --- |
| [Installation and updates](https://alekzonder.github.io/oneplan/installation) | Install the CLI and modules, pin a version, update or roll back |
| [Workspace](https://alekzonder.github.io/oneplan/workspace) | Markdown, relative links, local state and file recovery |
| [Yandex Tracker](https://alekzonder.github.io/oneplan/tracker) | Authentication, queries, queue settings and writable fields |
| [Planning](https://alekzonder.github.io/oneplan/planning) | Readiness, ranking, dependencies, parallel work and JSON output |
| [Synchronization](https://alekzonder.github.io/oneplan/sync) | Publish drafts, review changes, resolve conflicts and recover interrupted writes |
| [Module protocol](https://alekzonder.github.io/oneplan/protocol) | Write a task module using the JSON protocol or Go SDK |
| [Development](https://alekzonder.github.io/oneplan/development) | Build, test and release Oneplan |

Run `oneplan --help` or `oneplan <command> --help` for commands and flags.

## Build from source

```sh
make build       # dist/oneplan and dist/modules/oneplan-yandex-tracker
make check       # gofmt, go vet, golangci-lint and tests with the race detector
make docs-build  # check links and build the Blume site in docs/dist
```
