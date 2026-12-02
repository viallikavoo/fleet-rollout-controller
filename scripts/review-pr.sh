#!/usr/bin/env bash
# Agent review of one pull request.
#   - reviews the PR's head commit in its own git worktree (never the builder's checkout)
#   - posts the findings on the PR
#   - records the result as the commit status "agent-review" (a required check)
# Usage: scripts/review-pr.sh <pr-number>
set -euo pipefail

MAX_ROUNDS=3
CONTEXT="agent-review"
pr=${1:?usage: review-pr.sh <pr-number>}

root=$(git rev-parse --show-toplevel)
cd "$root"
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
head=$(gh pr view "$pr" --json headRefOid --jq .headRefOid)
base=$(gh pr view "$pr" --json baseRefName --jq .baseRefName)

status() { # state, description
  gh api -X POST "repos/$repo/statuses/$head" \
    -f state="$1" -f context="$CONTEXT" -f description="$2" >/dev/null
}

# One review per PR at a time. The lock lives in the shared git dir, so it
# also works when this script is run from a linked worktree.
gitdir=$(cd "$(git rev-parse --git-common-dir)" && pwd)
lock="$gitdir/review-pr-$pr.lock"
if ! mkdir "$lock" 2>/dev/null; then
  echo "a review of PR #$pr is already running; it re-checks the head when it finishes" >&2
  exit 0
fi

work="$(dirname "$root")/$(basename "$root")-review-pr$pr"
out=$(mktemp)
created=0
cleanup() {
  # Only remove the worktree this run created.
  if [ "$created" = 1 ]; then
    git -C "$root" worktree remove --force "$work" >/dev/null 2>&1 || true
    created=0
  fi
  rmdir "$lock" 2>/dev/null || true
}
trap 'status failure "review did not complete"; cleanup' ERR
trap cleanup EXIT

# Read the review history only while holding the lock.
# Each earlier round left a marker: round, commit and verdict.
marks=$(gh api "repos/$repo/pulls/$pr/reviews" --paginate --jq '.[].body' | grep -o 'agent-review round=[0-9]* sha=[0-9a-f]* verdict=[A-Z]*' || true)

# A commit is reviewed once. A repeated trigger uses no round; it only
# restores the commit status from the recorded verdict.
done_mark=$(grep "sha=$head" <<<"$marks" | tail -1 || true)
if [ -n "$done_mark" ]; then
  if [[ "$done_mark" == *"verdict=PASS" ]]; then
    status success "no Important findings"
  else
    status failure "Important findings open"
  fi
  echo "commit ${head:0:7} of PR #$pr already reviewed: $done_mark"
  exit 0
fi

if [ -e "$work" ]; then
  status failure "review worktree path already exists"
  echo "$work already exists; remove it and run again" >&2
  exit 1
fi

rounds=$(grep -c 'agent-review round=' <<<"$marks" || true)
round=$((rounds + 1))
if [ "$round" -gt "$MAX_ROUNDS" ]; then
  status failure "$MAX_ROUNDS rounds used: human decision needed"
  echo "PR #$pr has used $MAX_ROUNDS review rounds; the human decides" >&2
  exit 1
fi

status pending "round $round running"

git fetch -q origin "$base" "pull/$pr/head"
git worktree add -q --detach "$work" "$head"
created=1
cd "$work"

prompt="You are the reviewer agent for this repository. Follow REVIEW.md exactly.
This is review round $round of at most $MAX_ROUNDS for pull request #$pr.
The change under review is: git diff origin/$base...HEAD
Pull request title and description:
$(gh pr view "$pr" --repo "$repo" --json title,body --jq '.title + "\n\n" + .body')
Earlier agent reviews on this pull request (re-check their Important findings first):
$(gh api "repos/$repo/pulls/$pr/reviews" --paginate --jq '.[].body' | grep -A200 'agent-review round=' || echo none)
Read the diff and any file you need. Do not modify anything. Output only the review in the format REVIEW.md defines."

codex exec --sandbox read-only -o "$out" - <<<"$prompt"

verdict=$(grep -E '^VERDICT: (PASS|FAIL)$' "$out" | tail -1 || true)
if [ -z "$verdict" ]; then
  status failure "review produced no verdict"
  echo "no VERDICT line in review output" >&2
  exit 1
fi

body=$(mktemp)
{
  echo "**[agent review, round $round of $MAX_ROUNDS]** commit \`${head:0:7}\`"
  echo "<!-- agent-review round=$round sha=$head verdict=${verdict#VERDICT: } -->"
  echo
  cat "$out"
} >"$body"
gh pr review "$pr" --repo "$repo" --comment --body-file "$body"

if [ "$verdict" = "VERDICT: PASS" ]; then
  status success "round $round: no Important findings"
else
  status failure "round $round: Important findings open"
fi
echo "$verdict"

# Release the lock first, then look at the PR head again. A push that
# arrived during this review is picked up here; one that arrives after the
# lock is gone starts its own review.
cd "$root"
trap - ERR EXIT
cleanup
latest=$(gh pr view "$pr" --json headRefOid --jq .headRefOid)
if [ "$latest" != "$head" ]; then
  exec "$0" "$pr"
fi
