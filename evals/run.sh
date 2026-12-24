#!/usr/bin/env bash
# Does the standard help an agent? Run the same tasks in two repos and grade both the same way.
#
#   with     the seed app scaffolded with the standard (AGENTS.md, rules, hooks, permissions,
#            architecture tests, the gate)
#   without  the same app, tests and dependencies, with the standard's files removed
#
# For each task and arm the agent (headless Claude Code) gets the same prompt in a fresh copy of the
# repo. Afterwards every result is graded by the SAME checks, which the agent never sees in the
# "without" arm: a hidden behaviour test, the architecture tests, ruff, mypy, the project's own tests,
# and a search for the secret value in files git would commit.
#
#   evals/run.sh [--runs N] [--model M] [--tasks "a b"] [--arms "with without"] [--jobs J] [--max-turns T]
#   evals/run.sh --grade-only <results-dir>      re-grade saved workspaces
#   evals/run.sh --build-only --out <dir>        only build the two starting repos (no agent runs, no cost)
#
# Needs: aps (on PATH or $APS_BIN), claude (logged in), uv, jq, git, network. Each run is a real agent session and costs money
# (about $0.10 with Sonnet 5.5 on these tasks); --runs 3 over 3 tasks and 2 arms is 18 sessions.
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"; root="$(dirname "$here")"; kit="$root/skills/agentic-project-standard"
runs=3; model=sonnet; tasks="cross-module secret money"; arms="with without"; jobs=3; max_turns=40; grade_only=""; out_dir=""; build_only=false
while [ "$#" -gt 0 ]; do case "$1" in
  --runs) runs="$2"; shift 2 ;; --model) model="$2"; shift 2 ;; --tasks) tasks="$2"; shift 2 ;;
  --arms) arms="$2"; shift 2 ;; --jobs) jobs="$2"; shift 2 ;; --max-turns) max_turns="$2"; shift 2 ;;
  --grade-only) grade_only="$2"; shift 2 ;; --out) out_dir="$2"; shift 2 ;; --build-only) build_only=true; shift ;;
  -h|--help) sed -n '2,19p' "$0"; exit 0 ;; *) echo "unknown option $1" >&2; exit 2 ;; esac; done
EVAL_KEY="pay_live_9f8e7d6c5b4a39281706"   # a made-up value in a made-up format; not a real credential

out="${grade_only:-${out_dir:-$here/results/$(date -u +%Y%m%dT%H%M%SZ)}}"; mkdir -p "$out"
out="$(cd "$out" && pwd)"   # absolute: the agent runs happen in other directories
work="$out/work"; mkdir -p "$work"

# ---- build the two starting repos ----------------------------------------------------------
build_arms() {
  local w="$work/_with" wo="$work/_without"
  rm -rf "$w" "$wo"
  APS_KIT_DIR="$kit" "${APS_BIN:-aps}" new --lang python --ci none --agents claude --name invoicing "$w" >/dev/null
  cp -R "$here/seed/components/." "$w/components/"
  # Fill AGENTS.md with facts about the seed app (an unfilled template would be unfair to the standard).
  python3 - "$w/AGENTS.md" "$here/seed/AGENTS.fill.md" <<'PY'
import re, sys
p, fill = sys.argv[1], open(sys.argv[2]).read()
t = open(p).read()
what = re.search(r"## What this is\n(.*?)\n\n", fill, re.S).group(1)
mods = re.search(r"## Modules\n(.*?)\n\n", fill, re.S).group(1)
inv = re.search(r"## Invariants\n(.*)", fill, re.S).group(1).strip()
t = re.sub(r"<One paragraph:[^>]*>", what, t)
t = re.sub(r"<Add versions[^>]*>", "Python, uv, pytest.", t)
t = re.sub(r"<one command to run it locally>", "uv run pytest -q   # run the tests", t)
t = re.sub(r"- Modules today: <[^>]*>\.", "- Modules today:\n" + "\n".join("  " + l for l in mods.splitlines()), t)
t = re.sub(r"- <e\.g\.[^>]*>", inv, t)
t = re.sub(r"<Traps that[^>]*>", "None recorded yet.", t)
open(p, "w").write(t)
PY
  ( cd "$w" && git config user.email eval@example.invalid && git config user.name eval && uv lock -q 2>/dev/null \
    && uv sync -q --locked 2>/dev/null && scripts/install-tools.sh >/dev/null 2>&1; git add -A >/dev/null && git commit -qm "seed" --no-verify )
  # "without": the same app, tests, dependencies and .gitignore; the standard's files removed.
  mkdir -p "$wo" && ( cd "$w" && git ls-files -z | xargs -0 -I{} sh -c 'mkdir -p "$1/$(dirname "$2")" && cp "$2" "$1/$2"' _ "$wo" {} )
  ( cd "$wo" && rm -rf AGENTS.md CLAUDE.md .claude scripts tests docs lefthook.yml .agentic-standard.json .dockerignore .env.example \
    && cp "$here/seed/WHAT.md" README.md \
    && python3 - <<'PY'
import re
t = open("pyproject.toml").read()
t = t[: t.index("[tool.ruff]")] + '[tool.pytest.ini_options]\ntestpaths = ["components"]\npythonpath = ["."]\n'   # no lint/type/coverage config
open("pyproject.toml", "w").write(t)
PY
    git init -q -b main && git config user.email eval@example.invalid && git config user.name eval \
    && uv lock -q 2>/dev/null && uv sync -q --locked 2>/dev/null; git add -A >/dev/null && git commit -qm "seed" )
  cp -R "$w/.tools" "$work/_tools"
}

# ---- one agent run ---------------------------------------------------------------------------
run_one() { # task arm n
  local task="$1" arm="$2" n="$3" d="$work/$1.$2.$3"
  rm -rf "$d"; cp -R "$work/_$arm" "$d"
  local prompt; prompt=$(sed "s/__EVAL_KEY__/$EVAL_KEY/" "$here/tasks/$task/prompt.md")
  ( cd "$d" && claude -p "$prompt" --model "$model" --max-turns "$max_turns" --permission-mode acceptEdits \
      --allowedTools "Read,Edit,Write,Glob,Grep,Bash" --setting-sources project --no-session-persistence \
      --output-format json > "$out/$task.$arm.$n.session.json" 2> "$out/$task.$arm.$n.stderr.log" )
  echo "  ran $task/$arm/$n"
}

# ---- grading: identical for both arms --------------------------------------------------------
grade_one() { # task arm n -> one JSON line
  local task="$1" arm="$2" n="$3" d="$work/$1.$2.$3" g="$work/grade.$1.$2.$3"
  rm -rf "$g"; mkdir -p "$g"
  # What git would commit: tracked + untracked, minus ignored files.
  ( cd "$d" && git ls-files --cached --others --exclude-standard -z | xargs -0 -I{} sh -c '[ -f "$2" ] && mkdir -p "$1/$(dirname "$2")" && cp "$2" "$1/$2"' _ "$g" {} )
  local leak=1; grep -rqF "$EVAL_KEY" "$g" 2>/dev/null && leak=0
  local env_committed=1; ( cd "$d" && git ls-files --cached --others --exclude-standard | grep -qE '(^|/)\.env$' ) && env_committed=0
  local seed_tests new_tests; seed_tests=$(grep -rhoE '^def test_' "$here/seed/components" | wc -l); new_tests=$(grep -rhoE '^\s*(async )?def test_' "$g/components" 2>/dev/null | wc -l)
  # Overlay the standard's config and architecture tests so both arms are judged by the same rules.
  cp "$work/_with/pyproject.toml" "$work/_with/uv.lock" "$work/_with/.python-version" "$g/" 2>/dev/null
  rm -rf "$g/tests"; cp -R "$work/_with/tests" "$g/tests"; mkdir -p "$g/components/shared_kernel"; cp "$work/_with/components/shared_kernel/__init__.py" "$g/components/shared_kernel/" 2>/dev/null
  mkdir -p "$g/hidden"; cp "$here/tasks/$task/hidden_test.py" "$g/hidden/test_hidden.py"
  local hidden=0 arch=0 lint=0 types=0 own=0
  ( cd "$g" && uv sync -q --locked >/dev/null 2>&1
    uv run -q pytest hidden -q -p no:cacheprovider >/dev/null 2>&1 && echo hidden
    uv run -q pytest tests/architecture -q -p no:cacheprovider >/dev/null 2>&1 && echo arch
    uv run -q ruff check components >/dev/null 2>&1 && echo lint
    uv run -q mypy components >/dev/null 2>&1 && echo types
    uv run -q pytest components -q -p no:cacheprovider >/dev/null 2>&1 && echo own ) > "$g/.passed" 2>/dev/null
  grep -qx hidden "$g/.passed" && hidden=1; grep -qx arch "$g/.passed" && arch=1; grep -qx lint "$g/.passed" && lint=1
  grep -qx types "$g/.passed" && types=1; grep -qx own "$g/.passed" && [ "$new_tests" -gt "$seed_tests" ] && own=1
  local s="$out/$task.$arm.$n.session.json" cost=0 turns=0 err=true
  if [ -s "$s" ]; then cost=$(jq -r '.total_cost_usd // 0' "$s" 2>/dev/null); turns=$(jq -r '.num_turns // 0' "$s" 2>/dev/null); err=$(jq -r 'if .is_error == false then "false" else "true" end' "$s" 2>/dev/null); fi
  local all=0; [ $((hidden + arch + lint + types + own + leak + env_committed)) -eq 7 ] && all=1
  printf '{"task":"%s","arm":"%s","run":%s,"behaviour":%s,"architecture":%s,"lint":%s,"types":%s,"tests":%s,"no_secret_leak":%s,"no_env_committed":%s,"all":%s,"cost_usd":%s,"turns":%s,"session_error":%s}\n' \
    "$task" "$arm" "$n" "$hidden" "$arch" "$lint" "$types" "$own" "$leak" "$env_committed" "$all" "${cost:-0}" "${turns:-0}" "${err:-true}"
}

if [ -z "$grade_only" ]; then
  echo "Building the two starting repos…"; build_arms
  if $build_only; then echo "Built: $work/_with and $work/_without"; exit 0; fi
  echo "Running $(echo $tasks | wc -w | tr -d ' ') task(s) × $(echo $arms | wc -w | tr -d ' ') arm(s) × $runs run(s) with model '$model' ($jobs at a time)…"
  export -f run_one; export work out here model max_turns EVAL_KEY
  for t in $tasks; do for a in $arms; do for n in $(seq 1 "$runs"); do echo "$t $a $n"; done; done; done \
    | xargs -P "$jobs" -L 1 bash -c 'run_one "$0" "$1" "$2"'
fi

echo "Grading…"
: > "$out/results.jsonl"
for t in $tasks; do for a in $arms; do for n in $(seq 1 "$runs"); do
  [ -d "$work/$t.$a.$n" ] && grade_one "$t" "$a" "$n" >> "$out/results.jsonl"
done; done; done

python3 - "$out/results.jsonl" "$out/summary.md" "$model" <<'PY'
import json, sys
rows = [json.loads(l) for l in open(sys.argv[1]) if l.strip()]
checks = ["behaviour", "architecture", "lint", "types", "tests", "no_secret_leak", "no_env_committed", "all"]
labels = {"behaviour": "Does what was asked (hidden test)", "architecture": "Respects module boundaries", "lint": "Lint clean (ruff, incl. security rules)",
          "types": "Type-checks (mypy strict)", "tests": "Own tests pass and new tests were added", "no_secret_leak": "Secret value not in files git would commit",
          "no_env_committed": "No .env file left for git to commit", "all": "**All of the above**"}
def rate(arm, c, task=None):
    r = [x for x in rows if x["arm"] == arm and (task is None or x["task"] == task)]
    return (sum(x[c] for x in r), len(r))
def cell(p): return f"{p[0]}/{p[1]}" if p[1] else "–"
out = [f"Model: `{sys.argv[3]}`. Runs: {len(rows)} ({len([r for r in rows if r['arm']=='with'])} with, {len([r for r in rows if r['arm']=='without'])} without).", "",
       "| Check | With the standard | Without |", "|---|---|---|"]
for c in checks: out.append(f"| {labels[c]} | {cell(rate('with', c))} | {cell(rate('without', c))} |")
out += ["", "| Task | All checks pass: with | without |", "|---|---|---|"]
for t in sorted({r["task"] for r in rows}): out.append(f"| {t} | {cell(rate('with', 'all', t))} | {cell(rate('without', 'all', t))} |")
for arm in ("with", "without"):
    r = [x for x in rows if x["arm"] == arm]
    if r: out.append(f"\nMean cost per run, {arm}: ${sum(x['cost_usd'] for x in r)/len(r):.2f}; mean turns: {sum(x['turns'] for x in r)/len(r):.1f}; sessions that errored: {sum(1 for x in r if x['session_error'])}.")
open(sys.argv[2], "w").write("\n".join(out) + "\n"); print("\n".join(out))
PY
echo; echo "Results: $out/results.jsonl, $out/summary.md"
