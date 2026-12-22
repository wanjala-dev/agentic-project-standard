# ADR 0001 — Record architecture decisions

Status: Accepted

## Context
Decisions get made in chat and in heads, then forgotten or re-litigated. Agents working in this
repo need the *why* behind the structure, not just the structure.

## Decision
**D1.** Significant or contested decisions are recorded as ADRs in `docs/adr/NNNN-title.md`,
using the template from the `agentic-project-standard` skill, **before** the code that implements them.

**D2.** An ADR that makes a binding rule names how it is enforced (architecture test, CI check,
hook), or says plainly "enforced by review only".

**D3.** ADRs are immutable once accepted; a change of mind is a new ADR that supersedes the old.

## Consequences
- Reviewers and agents can check code against a written decision.
- Slightly more writing up front. That's the point.
