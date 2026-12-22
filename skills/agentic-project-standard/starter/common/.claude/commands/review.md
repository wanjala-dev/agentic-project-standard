---
description: Independent review of the current branch against this repo's rules, by a fresh-context reviewer
argument-hint: "[what to focus on]"
---

Use the `reviewer` subagent to review the current branch against `main`. Give it only the branch
name and this focus, if any: $ARGUMENTS

Do not tell it what the change is supposed to do or that you think it is correct: it should work
that out from the code. When it reports, relay the verdict and the must-fix findings, then fix the
must-fix items and run `scripts/check.sh` again.
