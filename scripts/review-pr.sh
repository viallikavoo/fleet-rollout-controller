#!/usr/bin/env bash
# Agent review of one pull request.
#   - reviews the PR's head commit in its own git worktree (never the builder's checkout)
#   - posts the findings on the PR
#   - records the result as the commit status "agent-review" (a required check)
#
# Kept simple on purpose. Limits (see CONTRIBUTING.md):
#   - every run is one review round, even for a commit reviewed before
#   - a push that arrives while a review runs is not picked up; run it again
#   - a branch update that only brings in the base branch keeps the last verdict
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

# PR labels show where the PR is: with the agent, or ready for the human.
gh label create agent-review --color FBCA04 --description "Agent review running or findings open" --force >/dev/null
gh label create ready-for-human-review --color 0E8A16 --description "Agent review passed; human reads and merges" --force >/dev/null
gh label create needs-human-decision --color D93F0B --description "Review rounds used up; human decides" --force >/dev/null
label() { # label to set; the other two are removed
  local all="agent-review ready-for-human-review needs-human-decision" l
  for l in $all; do
    if [ "$l" = "$1" ]; then gh pr edit "$pr" --add-label "$l" >/dev/null
    else gh pr edit "$pr" --remove-label "$l" >/dev/null 2>&1 || true; fi
  done
}
section() { # text of a "## <name>" section of the PR body, without HTML comments
  gh pr view "$pr" --json body --jq .body | awk -v h="## $1" '$0==h{f=1;next} /^## /{f=0} f' |
    sed 's/<!--.*-->//' | grep -v '^[[:space:]]*$' || true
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
# If only the base branch moved and this PR's own change is the same as at the
# last review, carry that verdict over: no new review, no round used.
last_body=$(gh api "repos/$repo/pulls/$pr/reviews?per_page=100" \
  --jq "[.[] | select(.user.login == \"$owner\") | select(.body | test(\"<!-- agent-review round=\"))] | last | .body // \"\"")
last_sha=$(grep -o '^<!-- agent-review round=[0-9]* sha=[0-9a-f]*' <<<"$last_body" | sed 's/.*sha=//' || true)
if [ -n "$last_sha" ] && [ "$last_sha" != "$head" ]; then
  git fetch -q origin "$base" "pull/$pr/head"
  # Exact content of the change, whitespace and binary files included.
  # Only blob ids and hunk line numbers are dropped.
  own_change() {
    git diff --binary "$(git merge-base "origin/$base" "$1")" "$1" |
      sed -E -e '/^index [0-9a-f]+\.\.[0-9a-f]+/d' -e 's/^@@ [^@]* @@/@@/' | shasum -a 256 | cut -d' ' -f1
  }
  if [ "$(own_change "$last_sha")" = "$(own_change "$head")" ]; then
    if grep -q '^## 🟢 PASS' <<<"$last_body"; then
      status success "carried over: only the base branch changed"
      label ready-for-human-review
    else
      status failure "carried over: findings still open"
    fi
    echo "PR #$pr: own change unchanged since ${last_sha:0:7}; verdict carried over"
    exit 0
  fi
fi

# Count only real marker lines, not findings that quote the marker text.
rounds=$(grep -c '^<!-- agent-review round=' <<<"$earlier" || true)
round=$((rounds + 1))
if [ "$round" -gt "$MAX_ROUNDS" ]; then
  status failure "$MAX_ROUNDS rounds used: human decision needed"
  label needs-human-decision
  echo "PR #$pr has used $MAX_ROUNDS review rounds; the human decides" >&2
  exit 1
fi

status pending "round $round running"
label agent-review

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

# Signals the human uses to decide (shown at the end of the review).
files=$(git diff --name-only "origin/$base...HEAD")
if grep -qE '^(\.github/|\.claude/|scripts/|config/|Dockerfile|AGENTS\.md|REVIEW\.md|docs/adr/|docs/design\.md)' <<<"$files"; then
  tier="🔴 Sensitive: read line by line"
elif ! grep -qvE '\.md$' <<<"$files"; then
  tier="🟢 Low: skim"
else
  tier="🟡 Standard: read the diff and evidence"
fi
size=$(git diff --shortstat "origin/$base...HEAD" | sed 's/^ *//')
important=$(grep -c '^- \[Important\]' "$out" || true)
yes_no() { if [ -n "$1" ]; then echo "🟢 present"; else echo "🔴 missing"; fi; }
questions=$(section "Assumptions and questions")
if [ -z "$questions" ] || grep -qix 'none\.\?' <<<"$questions"; then questions="🟢 none"; else questions="🟡 yes, see the PR description"; fi
ci=$(gh api "repos/$repo/commits/$head/check-runs" --jq '.check_runs[] | select(.name=="ci") | .conclusion // .status' | head -1)
case "$ci" in success) ci="🟢 passed" ;; ""|queued|in_progress|pending) ci="⚪ not finished" ;; *) ci="🔴 $ci" ;; esac
if [ "$verdict" = "VERDICT: PASS" ]; then mark="🟢 PASS"; else mark="🔴 FAIL ($important Important)"; fi

body=$(mktemp)
{
  echo "## $mark · agent review, round $round · \`${head:0:7}\`"
  echo "<!-- agent-review round=$round sha=$head -->"
  echo
  sed -e 's/^- \[Important\]/- 🔴 **Important**/' -e 's/^- \[Nit\]/- 🟡 **Nit**/' \
    -e 's/^- \[Pre-existing\]/- ⚪ **Pre-existing**/' -e '/^VERDICT: /d' "$out"
  echo
  echo "### For the human"
  echo "| Signal | |"
  echo "|---|---|"
  echo "| Agent verdict | $mark |"
  echo "| Risk tier | $tier |"
  echo "| Size | $size |"
  echo "| Evidence in the PR | $(yes_no "$(section Evidence)") |"
  echo "| How to revert | $(yes_no "$(section "How to revert")") |"
  echo "| Questions from the builder | $questions |"
  echo "| CI | $ci |"
  echo "| Review round | $round of $MAX_ROUNDS |"
} >"$body"
gh pr review "$pr" --repo "$repo" --comment --body-file "$body"

if [ "$verdict" = "VERDICT: PASS" ]; then
  status success "round $round: no Important findings"
  label ready-for-human-review
else
  status failure "round $round: Important findings open"
  if [ "$round" -ge "$MAX_ROUNDS" ]; then label needs-human-decision; fi
fi
echo "$verdict"
