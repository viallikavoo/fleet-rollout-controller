#!/usr/bin/env bash
# Claude Code PostToolUse hook. After `gh pr create` or `git push`, start the
# agent review for the current branch's PR in a separate tmux window.
# It never blocks the builder: all failures exit 0.
set -u

cmd=$(python3 -c 'import json,sys; print(json.load(sys.stdin).get("tool_input",{}).get("command",""))' 2>/dev/null || true)
case "$cmd" in
  *"gh pr create"*|*"git push"*) ;;
  *) exit 0 ;;
esac

root=$(git rev-parse --show-toplevel 2>/dev/null) || exit 0
cd "$root" || exit 0
pr=$(gh pr view --json number --jq .number 2>/dev/null) || exit 0
[ -n "$pr" ] || exit 0

run="cd '$root' && scripts/review-pr.sh $pr; echo; echo '[review finished, press enter]'; read -r _"
if tmux has-session -t review 2>/dev/null; then
  tmux new-window -d -t review -n "pr-$pr" "$run"
else
  tmux new-session -d -s review -n "pr-$pr" "$run"
fi
echo "agent review for PR #$pr started: tmux attach -t review" >&2
exit 0
