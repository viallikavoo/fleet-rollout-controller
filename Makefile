.PHONY: ci review

# Checks run locally and in CI. Grows as the project does.
ci:
	shellcheck scripts/*.sh scripts/hooks/*.sh
	@test -f docs/requirements.md && test -f docs/assumptions.md && test -f REVIEW.md
	@echo "ci: ok"

# Run the agent review by hand: make review PR=12
review:
	@test -n "$(PR)" || (echo "usage: make review PR=<number>" && exit 1)
	scripts/review-pr.sh $(PR)
