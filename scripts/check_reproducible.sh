#!/usr/bin/env bash
# After scripts/run_all.sh: every committed reference artefact must (1) still be TRACKED and (2) be byte-identical to
# what the pipeline regenerated. (git diff alone misses a deleted file that the pipeline recreates untracked.)
set -euo pipefail; cd "$(dirname "$0")/.."
FILES="results/cases.jsonl results/spec.jsonl results/machine.jsonl results/oracle.jsonl results/SHA256SUMS
results/mutation-matrix.json results/counterexamples-M06.jsonl
regression/mutation-killers.cases.jsonl regression/mutation-killers.expected.jsonl regression/mutation-killers.index.json regression/SHA256SUMS"
bad=0
for f in $FILES; do
  if ! git ls-files --error-unmatch -- "$f" >/dev/null 2>&1; then echo "ERROR: $f is not tracked (deleted in this change?)" >&2; bad=1; continue; fi
  if ! git diff --quiet -- "$f"; then echo "ERROR: $f differs from what the pipeline regenerates" >&2; git diff --stat -- "$f" >&2; bad=1; fi
done
[ $bad = 0 ] && echo "all reference artefacts are tracked and byte-identical to the regenerated ones"
exit $bad
