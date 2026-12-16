#!/usr/bin/env bash
# Validates the COMMITTED permanent counterexample corpus (regression/) without regenerating or modifying it.
# Run after the pipeline: needs bin/tcore, python3 and results/candidates/ (written by scripts/run_all.sh).
set -euo pipefail; cd "$(dirname "$0")/.."
T=bin/tcore; C=regression/mutation-killers.cases.jsonl; E=regression/mutation-killers.expected.jsonl
I=regression/mutation-killers.index.json; CAND=results/candidates/mutation-killers.cases.jsonl
[ -x "$T" ] && [ -f "$CAND" ] || { echo "run scripts/run_all.sh first (needs $T and $CAND)"; exit 2; }
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
fail() { echo "CORPUS CHECK FAILED: $*" >&2; exit 1; }

$T eval -engine spec    -in "$C" -out "$tmp/spec.jsonl";    cmp -s "$tmp/spec.jsonl" "$E" || fail "expected results differ from the Tesela spec engine"
$T eval -engine machine -in "$C" -out "$tmp/machine.jsonl"; cmp -s "$tmp/machine.jsonl" "$E" || fail "machine engine disagrees with the expected results"
python3 oracle/oracle.py "$C" > "$tmp/py.jsonl";             cmp -s "$tmp/py.jsonl" "$E" || fail "Python oracle disagrees with the expected results"
$T mutate -cases "$C" > "$tmp/mutate.txt" || { cat "$tmp/mutate.txt" >&2; fail "at least one mutant SURVIVES the committed corpus (it must kill all 13 by itself)"; }

python3 - "$C" "$E" "$CAND" "$I" "$T" "$tmp" <<'PY'
import json, subprocess, sys
C, E, CAND, I, T, tmp = sys.argv[1:7]
rows = [json.loads(l) for l in open(C, encoding="utf-8")]
ids = [r["id"] for r in rows]
assert len(set(ids)) == len(ids), "duplicate ids in the corpus"
key = lambda r: (r["op"], r["a"], r.get("b", ""))
have = {key(r) for r in rows}
missing = [key(r) for r in map(json.loads, open(CAND, encoding="utf-8")) if key(r) not in have]
assert not missing, f"{len(missing)} candidate killer cases of this run are absent from the committed corpus, e.g. {missing[:2]}"
expected = open(E, encoding="utf-8").read().splitlines()
killed = {}
for n in range(1, 14):
    m = f"M{n:02d}"
    out = subprocess.run([T, "eval", "-engine", m, "-in", C], capture_output=True, text=True, check=True).stdout.splitlines()
    killed[m] = {rows[i]["id"] for i in range(len(rows)) if out[i] != expected[i]}
index = json.load(open(I, encoding="utf-8"))
listed = {}
for ent in index:
    assert ent["id"] in set(ids), f"index mentions unknown case id {ent['id']}"
    for m in ent["kills"]:
        assert ent["id"] in killed[m], f"index says case {ent['id']} kills {m}, but it does not"
        listed.setdefault(m, set()).add(ent["id"])
assert set(listed) == set(killed), f"index has no entry for mutants {sorted(set(killed) - set(listed))}"
print(f"corpus OK: {len(rows)} cases, all 13 mutants killed, candidates subset of corpus, index consistent")
PY
