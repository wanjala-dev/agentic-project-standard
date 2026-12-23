---
description: Record a decision as the next numbered ADR in docs/adr/
argument-hint: "<the decision, in a few words>"
allowed-tools: Read, Write, Edit, Grep, Glob
---

Record this decision as an ADR: $ARGUMENTS

An ADR comes **before** the code for any decision that is contested or hard to undo (the hard-to-undo
list in `AGENTS.md`). If the code already exists, write the ADR anyway and say so in Context.

1. List `docs/adr/`. The number is the highest `NNNN-*.md` plus one, four digits. The file is
   `docs/adr/NNNN-<decision-in-kebab-case>.md`.
2. Copy `docs/adr/template.md` into it and keep its headings.
3. Fill it in from the conversation:
   - **Title:** the decision as a short statement.
   - **Status:** `Proposed`. Only the human accepts it.
   - **Relates to:** grep `docs/adr/` for ADRs on the same subject and link each one by file name.
     If this one replaces an ADR, set that ADR's status to `Superseded by ADR NNNN`.
   - **Enforced by:** the test file, hook or CI step that fails when the decision is broken. If none
     does, write `review only`, and list the missing check under Consequences.
   - **Context, Decision, Consequences, Alternatives considered:** each decision (D1, D2…) bound
     tightly enough that a reviewer can say whether code complies; each alternative with why not.
   - **Research:** what was checked and what it changed, or "none".
4. Where the conversation didn't settle something, write `TODO: <question>`. Don't invent context
   or alternatives.
5. Stop: show the ADR and ask the human to accept it before writing code that depends on it.

Don't:
- change the substance of an accepted ADR: write a new one that supersedes it.
- reuse or skip a number.
- name a check under "Enforced by" that doesn't exist, or write just "CI" without the step.
