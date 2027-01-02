# OnePlan guide implementation plan

[Approved design](../specs/2027-01-02-oneplan-guide-design.md)

Keep the English guide in one Codex skill. Use Go embed and Cobra so the installed binary works offline without a workspace.

## CLI and skill

- [x] In `cmd/oneplan/main_test.go`, test help, rejected extra arguments, untouched empty directory and exact agreement with the Markdown body. Run `go test ./cmd/oneplan -run TestGuide` and confirm the missing command.
- [x] Create `skills/oneplan/SKILL.md` with name, description and practical examples. Validate the folder with `quick_validate.py`.
- [x] Embed the file in `skills/embed.go`. Register `guide` with no arguments in `cmd/oneplan/main.go` and write the body through Cobra. Rerun the CLI tests.

## Verification

- [x] Link the skill and command from `README.md` and `docs/workspace.md`. Run `make check`, `make build` and `make docs-build`.
- [x] Run the standalone binary outside the source tree, compare output with the original body, then exercise the local workflow using returned IDs in a temporary workspace.
