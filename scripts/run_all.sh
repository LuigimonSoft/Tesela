#!/usr/bin/env bash
# Reproduces every result. Works on macOS arm64 and Linux. Requires: go >= 1.22, python3.
set -euo pipefail
cd "$(dirname "$0")/.."
SEED="${SEED:-42}"; N="${N:-1500}"; ENVKIND="${ENVKIND:-unknown}"   # ENVKIND=native on the M4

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

echo "== reproducible counterexamples (demonstration: mutant M06 vs spec)"
$T eval -engine M06 -in results/cases.jsonl -out results/mutant-M06.jsonl
$T diff -cases results/cases.jsonl -left results/spec.jsonl -right results/mutant-M06.jsonl -ln spec -rn M06 -out results/counterexamples-M06.jsonl || true
rm -f results/mutant-M06.jsonl

echo "== evidence certificate + verification"
$T evidence -root . -cases results/cases.jsonl -spec results/spec.jsonl -machine results/machine.jsonl \
  -oracle results/oracle.jsonl -seed "$SEED" -n "$N" -env-kind "$ENVKIND" -out results/evidence-001.json
$T verify-cert -root . results/evidence-001.json > results/verdict-001.json
cat results/verdict-001.json

echo "== checksums (compare these across machines: cases/spec/machine/oracle must match exactly)"
( cd results && sum256 cases.jsonl spec.jsonl machine.jsonl oracle.jsonl | tee SHA256SUMS )
