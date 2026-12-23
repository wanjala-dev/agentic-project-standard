---
description: Check the current branch, commit it and open a draft pull request
argument-hint: "[what the change is for]"
allowed-tools: Bash(scripts/check.sh *), Bash(git status *), Bash(git diff *), Bash(git log *), Bash(git branch --show-current), Read, Grep
---

Open a draft pull request for the current branch. Context from the user, if any: $ARGUMENTS

1. Run `git branch --show-current`. If it is `main` (or the integration branch `AGENTS.md` names),
   stop: say so and suggest `scripts/wt.sh new <name>` for a worktree on a `feat/` branch.
2. Run `git fetch origin`, `git status` and `git diff --stat origin/main...HEAD`. If the change mixes
   concerns (a feature plus an unrelated refactor, dependency bumps or formatting churn), stop and
   propose how to split it into separate branches.
3. Run `scripts/check.sh`. If it fails, stop and report what failed. Do not open the PR.
4. Read the AI-attribution line under "Hard rules" in `AGENTS.md`. If it says no AI attribution, the
   commit and the PR body get no `Co-Authored-By` trailer and no "Generated with" line. If it allows
   it, keep your tool's default. Don't assume either way.
5. Commit anything uncommitted, staging files by name. Subject: imperative, under ~70 characters.
   Body: why, then how.
6. Write the PR body, in a temporary file outside the repo, with these sections:
   - **Why:** the problem or goal.
   - **How:** the approach, and any alternative you dropped that a reviewer would ask about.
   - **Impact:** on other modules and services: public APIs, events, schema, config, deploys. "None" if none.
   - **Verified:** what you ran and saw (`scripts/check.sh` passing, the path you exercised end to end).
   - **Not verified:** what you didn't run or couldn't check. Never leave this section out.
   Link the ADR in `docs/adr/` or the plan in `docs/plans/` if there is one.
7. Push with `git push -u origin HEAD`. If `git remote get-url origin` is on GitHub, run
   `gh pr create --draft --base main --title "<subject>" --body-file <file>` (base: the integration
   branch instead, if `AGENTS.md` names one). On another host, or if
   `gh` is not installed or logged in, print the title and body and tell the user to open a draft
   pull (merge) request with them on their host.
8. Report the PR URL and suggest `/review` before marking it ready.

Don't:
- push to `main`, force-push, or pass `--no-verify` to get past a hook.
- stage with `git add -A` or `git add .`: it picks up stray files.
- mark the PR ready, or merge it.
- write "Verified" for anything you didn't run in this session.
