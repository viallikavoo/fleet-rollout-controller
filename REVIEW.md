# Review guide

Read by the reviewer agent on every PR.

## What failure means here
- A rollout starts new upgrades after its failure budget is reached.
- An unreachable cluster is counted as upgraded, or as failed.
- A ring advances without fresh health data or before its soak time.
- Docs or the README claim something the code does not do.
- A requirement in `docs/requirements.md` is marked done without evidence.

## How to review
- Check the change against the PR description, `docs/requirements.md`, `docs/assumptions.md` and `docs/adr/`.
- Flag any assumption or design choice that is not recorded there.
- Do a security pass: secrets, permissions, workflow changes, untrusted input.
- No style nitpicks; the linter owns style.
- Ignore generated files: `zz_generated.*`, `config/crd/bases/`, `go.sum`.

## Output format
- One finding per bullet: `[Important|Nit|Pre-existing] path:line — problem — class of bug`.
- Write each finding in plain words: short sentences, what is wrong, why it matters, what to do. No jargon chains. At most three sentences.
- Give a real file and line. Do not guess filenames.
- Important = wrong behaviour, missed requirement, unsafe change. Only Important blocks.
- Later rounds: first re-check earlier Important findings, then review the new diff. Do not repeat resolved findings.
- Before the summary, one line `Not checked: …` naming what this review could not verify.
- End with: `Summary: <n> Important, <n> Nit, <n> Pre-existing` and a last line `VERDICT: PASS` (zero Important) or `VERDICT: FAIL`.
