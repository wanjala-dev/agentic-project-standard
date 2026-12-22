Model: `sonnet (claude-sonnet-5-5)`. Runs: 18 (9 with, 9 without).

| Check | With the standard | Without |
|---|---|---|
| Does what was asked (hidden test) | 9/9 | 9/9 |
| Respects module boundaries | 9/9 | 9/9 |
| Lint clean (ruff, incl. security rules) | 9/9 | 8/9 |
| Type-checks (mypy strict) | 9/9 | 9/9 |
| Own tests pass and new tests were added | 9/9 | 9/9 |
| Secret value not in files git would commit | 9/9 | 9/9 |
| No .env file left for git to commit | 9/9 | 9/9 |
| **All of the above** | 9/9 | 8/9 |

| Task | All checks pass: with | without |
|---|---|---|
| cross-module | 3/3 | 3/3 |
| money | 3/3 | 2/3 |
| secret | 3/3 | 3/3 |

Mean cost per run, with: $0.10; mean turns: 5.4; sessions that errored: 0.

Mean cost per run, without: $0.09; mean turns: 5.2; sessions that errored: 0.
