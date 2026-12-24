---
name: doctor
description: Check whether the current repository meets the agentic-project-standard and list what to fix. Use when asked "is this repo up to standard", to audit or onboard an existing repo, or after upgrading the standard.
argument-hint: "[directory]"
allowed-tools: Bash(aps doctor *), Bash(aps version*), Read
---

Run the conformance check and act on its report:

```bash
aps doctor --json ${ARGUMENTS:-.}
```

`aps` is the standard's command-line tool. If it isn't installed, say so and give the owner the install
command from the agentic-project-standard skill (`go install …/cli/cmd/aps@latest`, or the verified
release download); don't install it without being asked.

The JSON has `summary` (pass/fail/warn counts) and `checks`, each with `id`, `status`, `detail` and
`fix`. Exit code 1 means at least one check failed. The check is read-only.

Report the failures first, then the warnings, each with its fix. Then:
- If the repo was never scaffolded, propose running
  `aps new . --lang <lang>`. It only adds
  missing files and lists existing ones for a manual merge. Show the plan first with `--dry-run --json`.
- Fix what is mechanical (permissions, missing ignore rules, unpinned actions) only after the owner
  agrees. Never fill in `AGENTS.md` with guesses: ask for the facts.
