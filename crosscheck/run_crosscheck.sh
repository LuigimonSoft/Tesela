#!/usr/bin/env bash
# Reproduce the Tesela<->AXIOM cross-check against a local AXIOM checkout, with YOUR toolchain.
#   usage: ENVKIND=native crosscheck/run_crosscheck.sh /path/to/axiom
# Needs: go >= 1.22, cargo (Rust), python3. Writes only under crosscheck/run-<tag>/ (never overwrites committed evidence).
set -euo pipefail
cd "$(dirname "$0")/.."
AX="${1:?usage: run_crosscheck.sh /path/to/axiom}"; ENVKIND="${ENVKIND:-unknown}"
TAG="$(uname -m)-$(uname -s | tr A-Z a-z)-$ENVKIND"; RUN="crosscheck/run-$TAG"; mkdir -p "$RUN" bin
sum256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

COMMIT="$(git -C "$AX" rev-parse HEAD)"; DIRTY="$(git -C "$AX" status --porcelain | wc -l | tr -d ' ')"
echo "== AXIOM commit $COMMIT (uncommitted changes: $DIRTY)"; [ "$DIRTY" = 0 ] || echo "WARNING: AXIOM tree is dirty; evidence will not match the commit"
go build -o bin/tcore ./cmd/tcore
( cd "$AX" && cargo build --release --locked && cargo --version && rustc --version ) | tee "$RUN/toolchain.txt"
AXBIN="$AX/target/release/axiom"
[ -f results/cases.jsonl ] || ./scripts/run_all.sh >/dev/null   # makes cases/spec/killers if missing

cmp_run() { # cases reference out
  python3 "$AX/interoperability/compare.py" "$1" "$2" --binary "$AXBIN" --output "$3"
}
echo "== AXIOM Rust binary on TESELA cases";  cmp_run results/cases.jsonl results/spec.jsonl "$RUN/axiom_on_tesela.jsonl"
echo "== AXIOM Rust binary on AXIOM cases";   cp "$AX/interoperability/axiom-cases.jsonl" "$RUN/axiom-cases.jsonl"
bin/tcore eval -engine spec -in "$RUN/axiom-cases.jsonl" -out "$RUN/tesela_on_axiom.jsonl"
cmp_run "$RUN/axiom-cases.jsonl" "$RUN/tesela_on_axiom.jsonl" "$RUN/axiom_on_axiom.jsonl"
echo "== AXIOM Rust binary on the permanent corpus"; cmp_run regression/mutation-killers.cases.jsonl regression/mutation-killers.expected.jsonl "$RUN/axiom_on_corpus.jsonl"
echo "== AXS adversarial probes";  python3 crosscheck/axs_probe.py "$AXBIN" bin/tcore > "$RUN/axs-probe-report.json"; python3 -c "import json;r=json.load(open('$RUN/axs-probe-report.json'));print(r['summary'],r['differential_axs_vs_spec'])"
cp "$AX/Cargo.lock" "$RUN/axiom-Cargo.lock"

python3 - "$RUN" "$COMMIT" "$ENVKIND" "$(sum256 "$AXBIN" | cut -d' ' -f1)" <<'PY'
import json, sys
run, commit, kind, binsha = sys.argv[1:5]
c = json.load(open("crosscheck/cross-config-run.json"))
c["cases"]["cases_axiom"] = f"{run}/axiom-cases.jsonl"
for k, f in {"axiom_on_tesela": "axiom_on_tesela", "tesela_on_axiom": "tesela_on_axiom", "axiom_on_axiom": "axiom_on_axiom", "axiom_on_corpus": "axiom_on_corpus"}.items():
    c["results"][k] = f"{run}/{f}.jsonl"
c["implementer"].update({"commit": commit, "cargo_lock": f"{run}/axiom-Cargo.lock", "binary_sha256_as_built_here": "sha256:" + binsha,
                         "toolchain": open(f"{run}/toolchain.txt").read().strip().splitlines()[-1], "built_by": f"the operator, env kind declared: {kind}"})
json.dump(c, open(f"{run}/config.json", "w"), indent=1)
PY
bin/tcore cross-evidence -root . -config "$RUN/config.json" -env-kind "$ENVKIND" -out "$RUN/cross-evidence.json"
bin/tcore verify-cert -root . "$RUN/cross-evidence.json" | tee "$RUN/cross-verdict.json" | python3 -c "
import json,sys; v=json.load(sys.stdin); print('all_current:',v['all_current']); [print(' ',i['id'],i['state'],i['property']) for i in v['items']]"
echo "== hashes (must equal the committed reference run if results are platform-independent)"
( cd "$RUN" && sum256 axiom_on_tesela.jsonl axiom_on_axiom.jsonl axiom_on_corpus.jsonl )
