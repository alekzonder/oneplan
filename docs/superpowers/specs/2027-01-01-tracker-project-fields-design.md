# Tracker project membership

## Goal

After a pull, a ticket with explicitly empty membership accepts its first secondary project. Unknown roles must never authorize replacement. Keep the module protocol, CLI, configuration and saved data formats unchanged.

## Approaches

Use the same explicit fields on every issue page and individual read. Refetching each missing project would add requests and still need explicit fields. Asking for project alone would omit data needed for planning and version checks.

The selected approach separates the read fix from a manual experiment on one disposable issue. A mock can verify the request but cannot establish support in a particular Tracker deployment. Keep primary removal disabled in OnePlan until the experiment confirms the operation and a subsequent change is reviewed.

## Contract

Request `project,summary,description,type,priority,assignee,status,statusType,statusStartTime,resolution,resolvedAt,importance,parent`. Require the returned key and version. Preserve paging and existing issue data. Treat explicit null and a null primary with an empty secondary array as empty. Incomplete roles cannot authorize or confirm a write. Preserve version and membership checks and verify writes by reading both roles again.

The separate probe defaults to preview. A deliberate apply may send one versioned PATCH for one childless test issue, assigning null primary and all existing secondary IDs plus the old primary. Verify by reading the issue again. Never remove first, retry a write, or process a batch. Do not send credentials or issue contents to logs.
