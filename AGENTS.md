# Agent rules

This repo is built by AI agents under human design and approval.

## Roles
- **Human (owner):** makes every design decision, approves ADRs, merges. Only the human merges.
- **Builder agent:** implements one task per branch and PR. Tests first.
- **Reviewer agent:** reviews each PR read-only against `REVIEW.md`, `docs/` and the PR description.

## Rules for the builder
- One task per PR, small (aim for about 100 changed lines; never mix refactors with behaviour).
- Do not add requirements, assumptions or design choices on your own. Put them in the PR under "Assumptions and questions" and wait.
- Before opening a PR: run `make ci` and paste the output in the PR as evidence.
- PR descriptions start with the human intent, say the requirement in words with a link, and link the ADR the change implements.
- Never push to `main`, merge, resolve review threads, or change repo settings or rulesets.
- Branch from `main` only. No stacked PRs.
- Keep code and comments short. No polishing beyond what the task needs.

## Git
- Branch names: `feat/…`, `fix/…`, `docs/…`, `ci/…`, `chore/…`.
- Conventional Commits: `type(scope): description`.
- Every commit GPG-signed with the repo's configured identity.
- No AI co-author trailers or "generated with" footers.

## Where things are
- `docs/requirements.md`: every requirement from the case, with status.
- `docs/assumptions.md`: assumptions confirmed by the human.
- `docs/adr/`: design decisions.
- `REVIEW.md`: what the reviewer checks.
- `CONTRIBUTING.md`: branching strategy and review flow.
