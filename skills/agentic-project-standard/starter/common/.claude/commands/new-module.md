---
description: Create a new module (bounded context) that already passes the architecture tests
argument-hint: "<module-name> [--domain]"
allowed-tools: Bash(scripts/new-module.sh *), Bash(scripts/check.sh *), Read, Edit
---

Create the module: run `scripts/new-module.sh $ARGUMENTS`.

Use `--domain` only if the module has real business rules to protect; a module that mostly stores
and returns data doesn't need a domain layer.

Then:
1. Add the module, with one line on what it owns, to the module list in `AGENTS.md`.
2. Run `scripts/check.sh arch` to confirm the architecture tests pass.
3. Report the files created and ask what the first use case should be.
