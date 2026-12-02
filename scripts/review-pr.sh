#!/usr/bin/env bash
# Agent review of one pull request.
#   - reviews the PR's head commit in its own git worktree (never the builder's checkout)
#   - posts the findings on the PR
#   - records the result as the commit status "agent-review" (a required check)
#
# Kept simple on purpose. Limits (see CONTRIBUTING.md):
#   - every run is one review round, even for a commit reviewed before
#   - a push that arrives while a review runs is not picked up; run it again
#
# Usage: scripts/review-pr.sh <pr-number>
#        MAX_ROUNDS=4 scripts/review-pr.sh <pr-number>   # the human allows one more round
set -euo pipefail

MAX_ROUNDS=${MAX_ROUNDS:-3}
CONTEXT="agent-review"
pr=${1:?usage: review-pr.sh <pr-number>}

root=$(git rev-parse --show-toplevel)
cd "$root"
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
owner=${repo%%/*}
head=$(gh pr view "$pr" --json headRefOid --jq .headRefOid)
base=$(gh pr view "$pr" --json baseRefName --jq .baseRefName)

status() { # state, description
  gh api -X POST "repos/$repo/statuses/$head" \
    -f state="$1" -f context="$CONTEXT" -f description="$2" >/dev/null
}

# One review per PR at a time. The lock is in the shared git dir so it also
# works from a linked worktree.
gitdir=$(cd "$(git rev-parse --git-common-dir)" && pwd)
lock="$gitdir/review-pr-$pr.lock"
if ! mkdir "$lock" 2>/dev/null; then
  echo "a review of PR #$pr is already running; run this again when it finishes" >&2
  exit 0
fi

work="$(dirname "$root")/$(basename "$root")-review-pr$pr"
out=$(mktemp)
created=0
cleanup() {
  # Only remove the worktree this run created.
  if [ "$created" = 1 ]; then
    git -C "$root" worktree remove --force "$work" >/dev/null 2>&1 || true
  fi
  rmdir "$lock" 2>/dev/null || true
}
trap 'status failure "review did not complete"; cleanup' ERR
trap cleanup EXIT

if [ -e "$work" ]; then
  status failure "review worktree path already exists"
  echo "$work already exists; remove it and run again" >&2
  exit 1
fi

# Earlier rounds: only reviews posted by the repo owner's account count.
earlier=$(gh api "repos/$repo/pulls/$pr/reviews" --paginate \
  --jq ".[] | select(.user.login == \"$owner\") | .body")
# Count only real marker lines, not findings that quote the marker text.
rounds=$(grep -c '^<!-- agent-review round=' <<<"$earlier" || true)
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
This is review round $round for pull request #$pr.
The change under review is: git diff origin/$base...HEAD
Pull request title and description:
$(gh pr view "$pr" --repo "$repo" --json title,body --jq '.title + "\n\n" + .body')
Earlier agent reviews on this pull request (re-check their Important findings first):
${earlier:-none}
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
  echo "**[agent review, round $round]** commit \`${head:0:7}\`"
  echo "<!-- agent-review round=$round sha=$head -->"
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
