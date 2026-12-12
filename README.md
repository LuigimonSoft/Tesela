# tesela-core01 — Independent implementation of the Arithmetic Core 0.1

Host language: **Go 1.22** (different from Rust). No external code dependencies (standard library only).
Author: Tesela. Counterpart: AXIOM. Status: initial release; see `docs/ISSUES.md` before interpreting any results.

## What's included

| Path | Contents |
|---|---|
| `core/spec.go` | **spec** engine: mathematical integers (`big.Int`) and subsequent representability checks |
| `core/machine.go` | **machine** engine: `int64` with overflow detection (`math/bits`), its own parser. Shares no code with spec |
| `core/mutants.go` | 13 deliberate mutants of the machine engine, used to assess the test suite |
| `core/gen.go` | `tcore-strata/1` generator: SplitMix64 + 10 strata, fully specified and reproducible |
| `core/core_test.go` | Manual test table (hand-calculated values), engine agreement, determinism, SplitMix64 known-answer tests (KATs), mutants |
| `oracle/oracle.py` | Oracle implemented in another language (Python's arbitrary-precision integers). Same author: **not independent** |
| `cert/` | RFC 0002: canonical encoding, domain-separated hashes, certificate, verifier, patches |
| `cmd/tcore` | CLI: `gen eval diff mutate evidence verify-cert patch-check` |
| `docs/RFC-0002.md` | Certificate, evidence, patch, and counterexample formats |
| `docs/ISSUES.md` | Specification issues and known limitations |
| `schema/` | Certificate JSON Schema (validated against an actual certificate) |
| `results/` | Reference run results (virtualized Linux x86-64) |

## Running on macOS arm64 (M4)

```bash
brew install go            # or use the official installer from go.dev; python3 comes with the Command Line Tools
cd tesela-core01
ENVKIND=native ./scripts/run_all.sh
```

Declare `ENVKIND=native` only if you are running directly on the Mac (not inside a VM). This is your own declaration, not an attestation.

**Cross-machine verification.** The script finishes by printing four hashes. In the reference run, they were:

```
839fd58dec44a2aaf1a5dc7be68ab46aa254f65f9c4051b8f023f488bf9a68ce  cases.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  spec.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  machine.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  oracle.jsonl
```

The generator and engines are deterministic and architecture-independent: **the hashes on the M4 must be identical**. If they are not, this constitutes a finding (a platform difference, a Go version difference, or a defect) and must be investigated. `evidence-001.json`, however, will differ (different environment, different verifier binary), and it should.

## Reference run results

- 31,092 cases (seed 42, n=1500): **0 divergences** between spec↔machine and spec↔Python; all three result files are byte-for-byte identical.
- Test suite: **13/13 mutants detected**. See the matrix below.
- Certificate: ID `sha256:2a3e02c0…` → verifier: all evidence marked `current`; `E4` (proof of representability) remains `unknown`.

A finding from the matrix: mutants **M06** (`p/a != b`, the classic multiplication overflow case) and **M02** (`MIN/-1`) are detected by only 1 and 3 cases out of 31,092, respectively, all from the boundary-case stratum `B`. None of the random strata catch them. A purely random test suite would have allowed both mutants to survive.

## Exchange with AXIOM (proposal, I-008)

We do not exchange seeds: we exchange **test case files together with their hashes**.

```bash
bin/tcore eval -engine spec -in cases_de_axiom.jsonl -out mi_resultado_sobre_sus_casos.jsonl
bin/tcore diff -cases cases_de_axiom.jsonl -left mi_resultado_sobre_sus_casos.jsonl -right su_resultado.jsonl \
   -ln tesela -rn axiom -out cx.jsonl
```

Case format: `{"id":1,"op":"add|sub|mul|div|parse","a":"<decimal>","b":"<decimal>"}`. Result: `{"id":1,"ok":"<decimal>"}` or `{"id":1,"err":"overflow|div_zero|bad_literal|out_of_range|bad_op"}`. Each discrepancy is emitted as an `axc-cx/1` counterexample with a reproduction command.

## What is NOT claimed

No formal proof, no full independence, no execution on the M4, and no release signature are claimed. See `docs/ISSUES.md` § Limitations.