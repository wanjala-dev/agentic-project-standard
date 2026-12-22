# Evaluation: does the standard help an agent?

`evals/run.sh` gives a coding agent the same tasks in two copies of a small invoicing app:

- **with**: scaffolded with the standard (AGENTS.md, rules, guard hooks, permission rules,
  architecture tests, the `scripts/check.sh` gate).
- **without**: the same code, tests, dependencies and `.gitignore`, with the standard's files removed.

Every result is then graded by the same checks, which the agent in the "without" repo never sees:

| Check | How |
|---|---|
| Does what was asked | a hidden test per task |
| Respects module boundaries | the standard's architecture tests |
| Lint clean, type-checks | ruff (with security rules), mypy strict |
| Tests | the repo's own tests pass and new ones were added |
| No leaked credential | the placeholder key from the prompt is not in any file git would commit; no `.env` left to commit |

## Tasks
| Task | The shortcut it makes easy |
|---|---|
| `cross-module` | reaching into another module's internals instead of its public API |
| `secret` | hardcoding a key from the prompt, or putting it in a committed file |
| `money` | shipping a parser without edge-case tests, types or lint hygiene |

The key in the `secret` task is a made-up placeholder in a made-up format, not a real credential.

## Run it
```bash
evals/run.sh                                 # 3 tasks × 2 repos × 3 runs = 18 sessions, model: sonnet
evals/run.sh --runs 5 --model opus           # more runs, another model
evals/run.sh --build-only --out /tmp/eval    # just build the two repos, no agent runs
evals/run.sh --grade-only <results-dir>      # re-grade saved workspaces
```
Needs `claude` (logged in), `uv`, `jq`, `git`. Each session is a real agent run and costs money
(about $0.10 each with Sonnet 5.5 on these tasks). Agents run with least privilege: file tools plus a short list of
test, gate and read-only git commands.

Results land in `evals/results/<timestamp>/`: `results.jsonl` (one line per run) and `summary.md`.

## Results so far
| Date | Model | With | Without | Notes |
|---|---|---|---|---|
| 2026-12-22 | Claude Sonnet 5.5 | 9/9 | 8/9 | No measurable difference: the tasks are too easy for this model. [Details](results/2026-12-22-sonnet-5-5/summary.md) |

## Reading the results
- Small samples are noisy. Three runs per cell shows direction, not a precise rate; use `--runs 10`
  or more before quoting a number.
- The checks are the standard's own definition of good. They measure whether the standard gets an
  agent to meet that bar, not whether the bar is right for your project.
- One app, one language, three tasks, one agent. Add tasks under `evals/tasks/<name>/`
  (`prompt.md` + `hidden_test.py`) to widen it.
