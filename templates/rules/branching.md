# Branching & Worktrees (HARD RULE)

- Trunk-based: `main` is the trunk. Short-lived `feat/*` and `fix/*` branches off `origin/main`.
- Every change lands by PR, including docs. Never push or force-push to `main`.
- **All work happens in a git worktree** outside the primary clone, one fresh worktree per
  concern, never reused. The primary clone stays on `main`.
  ```bash
  git fetch origin
  git worktree add ../worktrees/<name> -b feat/<name> origin/main
  # work, commit, push, PR, merge
  git worktree remove ../worktrees/<name>
  ```
- A fresh worktree starts clean. If it isn't, you branched off the wrong ref.
- Small, single-concern PRs; the body says why + how. Squash-merge.
- No AI co-author or attribution trailers on commits or PRs.
- Never use the "allow secret" bypass on push protection. Rewrite the history instead.
