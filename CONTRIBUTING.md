# Contributing

## Branching strategy
Trunk-based development.
- `main` always works. Nobody pushes to it directly.
- One short-lived branch per task, cut from `main`, merged the same day.
- One small pull request per branch.
- Squash merge with a Conventional Commit title, so `main` has one commit per change and `git revert` undoes exactly one change.
- All commits are GPG-signed.

## Life of a change
1. Human approves the task.
2. Builder agent implements it on a branch and runs `make ci`.
3. Builder opens a PR with the evidence.
4. A hook starts the reviewer agent in a separate window. It reviews the PR's head commit in its own worktree and posts its findings on the PR.
5. CI runs.
6. Two required checks must be green on the latest commit: `ci` and `agent-review`.
7. The human reads the change (depth by risk, below) and merges.

PR labels show the state: `agent-review` (review running or findings open), `ready-for-human-review` (agent passed; human reads and merges), `needs-human-decision` (rounds used up). Each agent review ends with a "For the human" table: verdict, risk tier, size, evidence, how to revert, open questions, CI.

Run the review by hand if the hook did not fire: `make review PR=<number>`.

## Risk tiers
| Tier | Paths | Human review |
|---|---|---|
| Low | README, wording | Skim |
| Standard | Controller logic, tests, simulator | Read the diff and evidence |
| Sensitive | `.github/`, `config/`, `Dockerfile`, `scripts/`, `.claude/`, `AGENTS.md`, `REVIEW.md`, `docs/adr/`, `docs/design.md` | Line by line |

## Review rounds
- At most 3 agent review rounds per PR. After that the human decides, and can allow one more with `MAX_ROUNDS=4 make review PR=<number>`.
- Only Important findings block.
- A finding that comes back twice becomes a test, a lint rule or a line in `REVIEW.md`.

## Limits of the review script
Kept simple on purpose, for a single maintainer.
- Every run is one round, even for a commit that was already reviewed.
- Updating a branch with `main` does not need a new review. If the PR's diff is exactly the same as at the last review, the script carries that verdict over to the new commit. If `main` changed a file the PR also changes, a normal review runs.
- A push that arrives while a review is running is not picked up. Run `make review` again.
- Only reviews posted by the repo owner's account count as rounds.

## Limits of this setup
Everything runs under one GitHub account. Agent reviews are posted from that account and labelled as agent reviews. This is a human-controlled workflow, not independent approval.
