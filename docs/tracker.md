---
title: Yandex Tracker
---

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
Only [queries](https://yandex.ru/support/tracker/ru/user/query-filter)
select tasks. The optional `queue` supplies the destination for
`oneplan publish` when a draft has no `queue` of its own.

## What the module reads

The module combines [search results](https://yandex.ru/support/tracker/ru/api/issues/search-issues)
by key. It checks page counts and uses `page_size` for the number of tasks per page. Split
queries returning 10,000 or more tasks into smaller searches. A missing
page, an unstable count or a network failure prevents snapshot replacement.
The generated configuration requests 50 tasks per page and sets a
20-second timeout per request. Omit `page_size` or `language` to use
server defaults. Supported languages are `en` and `ru`. Without
`timeout` only the CLI operation deadline applies.

Previously published tasks remain linked after leaving the selection.
Parents, direct children of selected tasks, projects and blocker chains
can appear in the snapshot without becoming documents. Project references
use `project:<id>`. No rank is inferred for a project without `importance`.

The module matches the assignee against the current account and maps
[status types](https://yandex.ru/support/tracker/ru/api/admin/get-statuses)
`new`, `inProgress` and `done` to open, in progress and closed.
For a closed issue, resolutions such as `cancelled`, `duplicate`,
`invalid` and `wontfix` count as cancellation. A cancelled blocker
keeps dependent work out of [ready](/planning). Unrecognized types
remain unknown. Make status changes in Tracker and pull again.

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
| Status, priority, assignee, projects | Pulled from Tracker. Make changes in Tracker. |
| ID, slug, planning status and custom notes | Kept locally. |

HTTP 403 indicates denied access. HTTP 404 means the requested resource
could not be found. Neither confirms completion. After an interrupted
publication, inspect Tracker before retrying and follow the
[recovery steps](/sync).

Request examples and limits follow the public API documentation. The test
suite uses a local HTTP server. Check your organization's field definitions
and link directions in a test queue before enabling writes.
