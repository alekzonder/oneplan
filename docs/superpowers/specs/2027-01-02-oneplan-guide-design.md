# OnePlan guide and Codex skill

## Goal

Give an agent or a person using the installed CLI one practical English guide to everyday OnePlan work. Keep it around 150–250 lines. Use command help for uncommon flags.

## Approaches

A command list leaves out the decisions that make synchronization safe. A full manual would duplicate the Blume site. The selected practical guide uses short examples organized by goal and one source shared by the skill and CLI.

## Interface

- Store the skill in `skills/oneplan/SKILL.md`. Its YAML header names the skill `oneplan` and describes when to use it. Keep the skill folder self-contained.
- Embed that file at build time in `skills/embed.go`. Register `oneplan guide` as a root command with no arguments. Print the Markdown body verbatim to stdout, omitting only the YAML header and separator. Preserve code blocks and the final newline.
- Support a standalone executable in an empty directory without credentials, network access, a module or workspace files. Do not initialize a workspace or install a skill implicitly.

## Content

1. Orient the reader in an existing plan. Initialize only a new workspace. Explain Markdown, local IDs, external keys and the saved snapshot.
2. Find work with `list --roots`, `ready`, `blocked`, `explain` and `graph`. Distinguish published selection, direct project membership, personal projects and local planning assessments.
3. Create and edit a draft, link dependencies, mark a project root, move siblings and check manual edits. Explain local positions starting at one and externally managed ticket statuses.
4. Separate draft publication from updates. Show a scoped preview and authorized write. Explain expanded sibling changes, non-interactive sync, fresh previews, conflict handling and checking uncertain writes before retrying.
5. Use JSON for agent decisions. Demonstrate how to follow a returned ID through the next command without guessing a key.

## Verification

Validate the skill with `quick_validate.py`. Compare CLI output byte for byte with the skill body in a temporary empty directory. Check root help, argument rejection and absence of created files. Exercise local examples with a fresh build. Link the guide from README and Blume and run `make check`, `make build` and `make docs-build`.
