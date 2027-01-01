---
title: Yandex Tracker
---

## Upgrading from 0.3

Install the CLI and module together. Version 0.4 uses protocol 3 and
stores primary and secondary projects separately. Older Markdown lists
such as `projects: [project:10]` do not identify the roles. Keep the old
workspace intact, initialize a separate directory, configure the API URL
and run `oneplan pull`. Compare and reapply local edits, drafts and planning
statuses before switching directories. There is no automatic conversion.

## Connect a workspace

Get an [OAuth token and organization ID](https://yandex.ru/support/tracker/ru/api/access)
for an account with access to the queues you plan to use. Set
`TRACKER_TOKEN` in your environment. Put the following in
`oneplan.yaml`, replacing the organization ID and queue key.

```yaml
module: yandex-tracker
params:
  api_url: ${TRACKER_API_URL}
  timeout: 20s
  page_size: 50
  language: en
  token: ${TRACKER_TOKEN}
  organization: "1234567"
  queue: SHOP
  queries:
    - 'Queue: SHOP'
```

Set `TRACKER_API_URL` to the full API root, including its version path.
For the public service use `https://api.tracker.yandex.net/v3`. You can
also put the URL directly in `params.api_url`. It is required for remote
operations, including in existing workspaces. Check the destination before
using a shared workspace because it receives your OAuth token. Use HTTPS.
HTTP is accepted only on loopback. Redirects are disabled.

Keep the organization ID quoted. For a Yandex Cloud organization,
add `cloud: true` under `params` to send `X-Cloud-Org-ID`. The default
header is `X-Org-ID` for Yandex 360. The module uses OAuth with the
configured Tracker v3-compatible API. IAM tokens are unsupported.

Run `oneplan pull` to check read access without publishing anything.
The [queries](https://yandex.ru/support/tracker/ru/user/query-filter)
select roots and all of their descendants. The optional `queue` supplies the destination for
`oneplan publish` when a draft has no `queue` of its own.

## What the module reads

Every issue query page and individual issue read requests the same fields,
including before and after membership edits. This lets Tracker return
explicitly empty membership while retaining the other issue data.

```text
fields=project,summary,description,type,priority,assignee,status,statusType,statusStartTime,resolution,resolvedAt,importance,parent
```

The module combines query results
by key. It checks page counts and uses `page_size` for the number of tasks per page. Split
queries returning 10,000 or more tasks into smaller queries. A missing
page, an unstable count or a network failure prevents snapshot replacement.
The generated configuration requests 50 tasks per page and sets a
20-second timeout per request. Omit `page_size` or `language` to use
server defaults. Supported languages are `en` and `ru`. Without
`timeout` only the CLI operation deadline applies.

Previously published tasks remain linked after leaving the selection.
Every available descendant becomes a regular document. Parents, projects
and blocker chains outside these branches stay in the snapshot as context.
Following a parent or blocker does not open its other branches.
Project references use `project:<shortId>`. The snapshot keeps the project
status as supplied by Tracker, using the key or, if absent, the ID for a
status object. Project importance is read-only. No rank is inferred for
a project without `importance`. If Tracker denies access or cannot find
a project, the issue keeps its project IDs. A temporary service failure
leaves the previous complete snapshot in place.

The snapshot records when an issue entered its current status only if
Tracker supplies a valid `statusStartTime` with a time zone. The module
keeps the offset in `status_start_time` and omits this field from Markdown.
An issue update or resolution time cannot supply a missing start time.

The assignee ID must match your login exactly or equal your numeric
Tracker UID in decimal form. A matching nonempty Cloud UID also works.
Display names do not count.

The module keeps the issue’s original status key and maps
[status types](https://yandex.ru/support/tracker/ru/api/admin/get-statuses)
`new`, `inProgress`, `paused` and `done` to open, in progress, paused and
closed. Paused issues stay active and block dependent work.
For a closed issue, resolutions such as `cancelled`, `duplicate`,
`invalid` and `wontfix` count as cancellation. A cancelled blocker
keeps dependent work out of [ready](/planning). Unrecognized types
remain unknown. Make status changes in Tracker and pull again.

A recognized `statusType.key` on the issue takes precedence, followed by
`statusType.id`. An empty `statusType: {}` also counts as absent.
If the type is absent, Oneplan looks up the status key
in a local cache for this API root, organization ID and organization kind.
It reads pages of `/statuses` until it finds the needed types or reaches
the last page. Entries without a type count toward the page totals.
If no source supplies a type, Oneplan keeps the original key and marks
the task `unknown`. It cannot enter the ready queue or satisfy a dependency.
Known mappings have no expiry. A type missing from the complete directory
is checked again after 24 hours. An issue can supply a type at any time.

Use `oneplan pull --refresh-cache` to rebuild the whole directory, for
example after a workflow change. An interrupted read leaves the previous
cache and complete snapshot in place.

## Order issues

The module treats larger external `importance` values as earlier in the
queue, in the range 0 through 110. With external values 15, 7 and 3,
a pull can display positions 1, 2 and 3 in that order. If your queries
select only the first and last issues, swapping them can exchange 15
and 3 while leaving 7 alone. Review the external values in
`oneplan diff` before [pushing](/sync). Tracker Priority is separate.

## Write permissions and limits

| Operation | Behavior |
| --- | --- |
| [Publish](https://yandex.ru/support/tracker/ru/api/issues/create-issue) | Checks queue requirements and referenced tasks. A queue requiring unsupported fields can block creation. Dependencies are sent separately after the key is known. |
| [Edit](https://yandex.ru/support/tracker/ru/api/issues/patch-issue) | Sends approved changes to title, description, type, parent and importance with the server version. Pull again after a version conflict. |
| Importance | Requires a writable global field with ID `importance`. A missing or read-only field blocks the write. Priority stays separate. |
| [Dependencies](https://yandex.ru/support/tracker/ru/api/issues/link-issue) | Checks the issue version and link IDs, confirms additions before removals and deletes only known link IDs. Link endpoints have no documented atomic version check. Concurrent changes can still occur between requests. |
| Status, priority, assignee | Pulled from Tracker. Make changes in Tracker. |
| ID, slug, planning status and custom notes | Kept locally. |

## Project membership

Use `oneplan task project list <key>` to compare local roles with the snapshot.
The [v3 edit API](https://yandex.ru/support/tracker/ru/api/issues/patch-issue)
accepts numeric project `shortId` values. Set the API root to end in
`/v3` for membership writes. Add a project after publishing the issue.
Tracker supports one primary and up to 39 secondary projects.

The module reads the issue again before writing. It checks the version,
primary and full secondary set, then sends only the roles that changed. It reads back both roles to
confirm the result. An omitted project field blocks edits. Explicit
`project: null` indicates no membership. A null primary with secondary
IDs keeps those memberships without promoting any of them. A project
object with the primary field omitted makes the read incomplete.

For writes, both the preflight and the confirmation require explicit
roles with a secondary array or an explicit `project: null`.

You can add, replace or remove secondary projects while the primary
stays unchanged, even if the issue has no primary. Removing the last
secondary sends an empty list. To move the primary into the secondary
set, use `oneplan task project demote SHOP-42 10` with the current primary
number. The issue must have no children. With `cloud: true` this move
remains disabled because support is unverified.

Oneplan sends one versioned PATCH with `primary: null` and the complete
secondary list including the previous primary. Clearing the primary alone,
dropping another membership or adding an unrelated project in the same
move is blocked. The resulting set may contain up to 39 projects.

Oneplan confirms project edits by reading the ticket directly by key.
It requires both expected roles and a higher version. A project query
can omit secondary members even after a successful move. Use
`oneplan task project list SHOP-42` to inspect the saved roles.
If a PATCH response is lost, Oneplan reads the ticket before reporting
the outcome and never repeats the PATCH automatically. For a conflict
or an unconfirmed change, pull again before retrying.

[Tracker project moves](https://yandex.ru/support/tracker/ru/manager/create-project.html)
can include children. The API does not guarantee that a primary change
leaves children alone, so Oneplan blocks that change on any parent,
even with `--tree`. Secondary changes leave the primary field out.

## Test primary demotion on a disposable ticket

The standalone Python 3 script in the source repository checks one
deployment. It never enables demotion in Oneplan. Use a disposable
ticket without children and test projects. A successful test **changes
the ticket** and leaves it in the new projects. There is no automatic undo.

Set `TRACKER_API_URL` to your trusted HTTPS test API root ending in `/v3`,
`TRACKER_TOKEN` to the OAuth token and `TRACKER_ORG_ID` to your organization.
Set `TRACKER_CLOUD=true` for a Cloud organization. The script reads these
environment variables directly and ignores workspace files.

From the repository root, preview the request with the queue key, ticket
key and current primary project number. This command only reads data.

```sh
python3 scripts/tracker_demote.py --queue TEST TEST-1 30
```

With secondary projects 10 and 20 the local test server received this body.

```json
{"project": {"primary": null, "secondary": [10, 20, 30]}}
```

Check the API address, ticket and complete set of projects. To apply,
repeat the command with the printed `--apply DIGEST` argument. The script
checks the target, version, roles and child links again. It sends at most
one versioned PATCH and reads both roles back. The test server confirmed

```text
verified primary=null secondary=[10, 20, 30]
```

If confirmation fails, inspect the ticket in Tracker before taking any
further action. A timeout can occur after Tracker has accepted a change.
A successful test on one server does not establish support elsewhere.

## Unavailable records

HTTP 403 indicates denied access. HTTP 404 means the requested resource
could not be found. Neither confirms completion. After an interrupted
publication, inspect Tracker before retrying and follow the
[recovery steps](/sync).

Request examples and limits follow the public API documentation. The test
suite uses a local HTTP server. Check your organization's field definitions
and link directions in a test queue before enabling writes.
