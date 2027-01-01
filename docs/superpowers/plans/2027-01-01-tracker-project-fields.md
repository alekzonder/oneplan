# Tracker project membership implementation plan

[Agreed design](../specs/2027-01-01-tracker-project-fields-design.md)

Use Go and loopback tests for the module. Provide a standalone Python 3 standard library probe for a machine with internal API access. Keep the normal demotion guard in place.

### Task 1: Request complete issue data

- [x] In `cmd/oneplan-yandex-tracker/main_test.go`, assert the exact fields on each result page, child GET, reference GET, preflight and verification. Return project only for correct requests. Verify both empty forms, all retained issue fields and pagination. Run `go test ./cmd/oneplan-yandex-tracker` and confirm the missing parameter fails.
- [x] In `read.go` use one issueFields constant on all query pages and a shared issue GET used by client.record and write.go checkRefs. Preserve page, perPage and version handling. Leave link and project endpoints alone.
- [x] Test absent and partial roles, stale roles with unchanged version, stale version, incomplete readback and repeat addition. Assert zero writes for stale inputs and repeats, one secondary-only PATCH for the first addition. Check local staging after pull with a temporary workspace in `cmd/oneplan/main_test.go`. Rerun both packages.

### Task 2: Isolate the API experiment

- [x] In `scripts/test_tracker_demote.py` use a loopback fixture. Run `python3 -m unittest discover -s scripts -p test_tracker_demote.py` before implementation. Cover preview, wrong queue, children, incomplete roles or links, changed version or roles, denial, ambiguous readback, repeat and success. Assert zero or one PATCH and no credential output.
- [x] Implement `scripts/tracker_demote.py --queue TEST TEST-1 30`. Use TRACKER_API_URL, TRACKER_TOKEN and organization settings, HTTPS except loopback, no redirects and finite timeouts. Read the issue and links, check the exact queue, key and primary. Print a preview with a digest of target, version and roles. Only `--apply DIGEST` matching a fresh preview permits one PATCH with the expected version. Verify null primary and the exact secondary set. Report unknown outcomes without retry or rollback.
- [x] In `docs/tracker.md` document the issue fields, explicit empty roles, preview and test-only mutation using loopback output. Run `make check`, `make build`, `make docs-build` and the probe tests. Keep live execution separate from automated tests.
