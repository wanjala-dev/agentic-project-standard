# Pin Versions (HARD RULE)

Reproducible builds and a smaller supply-chain attack surface: what runs is exactly what was reviewed.

- **Applications commit a lockfile** (`uv.lock`, `package-lock.json`/`pnpm-lock.yaml`, …) that
  pins every direct and transitive dependency. Manifests (`pyproject.toml`, `package.json`) carry
  ranges. CI installs strictly from the lock (`uv sync --locked`, `npm ci`), so drift fails the
  build instead of quietly re-resolving.
- **Libraries** keep ranges in the manifest (consumers resolve them) and still commit a lock for their own CI.
- **CI actions are pinned by full commit SHA** with a version comment: `uses: org/action@<sha> # v1.2.3`.
  A tag can be moved; a SHA can't. Run `zizmor` on workflows in CI.
- **Container images:** never `:latest` or a bare name. Pin a tag, and **by digest**
  (`name:tag@sha256:…`) for base images and anything that executes untrusted work.
- **Pins need an update bot.** Pinning without updates rots into known CVEs. Dependabot or
  Renovate proposes bumps as PRs, with a cooldown of a few days on brand-new releases. CI must pass;
  review the changelog for majors.
- A manual bump is its own visible change: old → new + reason in the commit.
- `:latest` is acceptable only in a throwaway local probe, never in committed code or defaults.
