# Repository Hygiene

- All docs live in `docs/` (`adr/`, `architecture/`, `plans/`, `runbooks/`, `reference/`).
  Root holds only README, CLAUDE.md/AGENTS.md, tool config, dependency manifests, Dockerfile and entrypoint.
- No `TODO.md`/`NOTES.md`/scratch files, generated reports, or docs inside source folders.
- Test and browser artifacts (screenshots, traces, coverage, HARs) go to gitignored dirs or a
  scratch dir. Pass absolute paths, because relative ones land in the repo.
- Secrets never enter git. `.env.example` documents every key with fake values.
