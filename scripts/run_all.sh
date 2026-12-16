#!/usr/bin/env bash
# Reproduces every result. Works on macOS arm64 and Linux. Requires: go >= 1.22, python3.
set -euo pipefail
cd "$(dirname "$0")/.."
SEED="${SEED:-42}"; N="${N:-1500}"; ENVKIND="${ENVKIND:-unknown}"   # ENVKIND=native on the M4
TAG="$(uname -m)-$(uname -s | tr A-Z a-z)-$ENVKIND"   # evidence files are per platform, so M4 and Linux certificates coexist

sum256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

echo "== toolchain";  go version; python3 --version
echo "== vet + unit tests"; go vet ./...; go test ./...
mkdir -p bin results; go build -o bin/tcore ./cmd/tcore
T=bin/tcore

echo "== generate cases (seed=$SEED n=$N)"
$T gen -seed "$SEED" -n "$N" -out results/cases.jsonl
echo "== evaluate"
$T eval -engine spec    -in results/cases.jsonl -out results/spec.jsonl
$T eval -engine machine -in results/cases.jsonl -out results/machine.jsonl
python3 oracle/oracle.py results/cases.jsonl > results/oracle.jsonl
echo "== differential comparison (exit 1 on any divergence)"
$T diff -cases results/cases.jsonl -left results/spec.jsonl -right results/machine.jsonl   -ln spec -rn machine
$T diff -cases results/cases.jsonl -left results/spec.jsonl -right results/oracle.jsonl    -ln spec -rn oracle_py
cmp results/spec.jsonl results/machine.jsonl && cmp results/spec.jsonl results/oracle.jsonl && echo "result files are byte-identical"

echo "== mutation detection matrix"
$T mutate -cases results/cases.jsonl -out results/mutation-matrix.json

echo "== candidate counterexample corpus (regenerated from this run's cases into results/candidates/)"
echo "   The COMMITTED regression/ corpus is authoritative and append-only: it is validated, never overwritten."
mkdir -p regression results/candidates
$T killers -cases results/cases.jsonl -per 5 -out results/candidates/mutation-killers
bash scripts/check_corpus.sh

echo "== reproducible counterexamples (demonstration: mutant M06 vs spec)"
$T eval -engine M06 -in results/cases.jsonl -out results/mutant-M06.jsonl
$T diff -cases results/cases.jsonl -left results/spec.jsonl -right results/mutant-M06.jsonl -ln spec -rn M06 -out results/counterexamples-M06.jsonl || true
rm -f results/mutant-M06.jsonl

echo "== evidence certificate + verification"
$T evidence -root . -cases results/cases.jsonl -spec results/spec.jsonl -machine results/machine.jsonl \
  -oracle results/oracle.jsonl -seed "$SEED" -n "$N" -env-kind "$ENVKIND" -out results/evidence-$TAG.json
$T verify-cert -root . results/evidence-$TAG.json > results/verdict-$TAG.json
cat results/verdict-$TAG.json

echo "== axc/1: reference vectors (Go) + independent Python + differential fuzz"
go test ./cert/ -run 'AXC1' -count=1
python3 - <<'PY'
import json, sys
sys.path.insert(0, "oracle"); import axc1
v = json.load(open("spec/axc1-vectors.json")); bad = 0
for x in v["vectors"]:
    b = bytes.fromhex(x["input_hex"])
    try: out = axc1.canonical(axc1.parse_strict(b)); ok = x["result"] == "ok" and out.hex() == x["canonical_hex"] and axc1.H("cert", out) == x["hash_cert"]
    except axc1.Reject: ok = x["result"] == "reject"
    bad += not ok
bad += sum(axc1.H(h["domain"], bytes.fromhex(h["data_hex"])) != h["hash"] for h in v["hash_vectors"])
print(f"python axc/1 against {len(v['vectors'])} vectors: {'OK' if not bad else str(bad)+' FAILURES'}"); sys.exit(1 if bad else 0)
PY
python3 spec/diff_fuzz.py $T 30000 1

echo "== checksums (compare these across machines: cases/spec/machine/oracle must match exactly)"
( cd results && sum256 cases.jsonl spec.jsonl machine.jsonl oracle.jsonl | tee SHA256SUMS; cd ../regression && sum256 mutation-killers.cases.jsonl mutation-killers.expected.jsonl | tee SHA256SUMS )
